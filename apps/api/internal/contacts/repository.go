package contacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) (*Repository, error) {
	if pool == nil {
		return nil, errors.New("contact database pool is required")
	}
	return &Repository{pool: pool}, nil
}

func (repo *Repository) BaseCurrency(ctx context.Context, companyID string) (string, error) {
	var currency string
	if err := repo.pool.QueryRow(ctx, `
		SELECT base_currency FROM companies WHERE id = $1 AND is_active
	`, companyID).Scan(&currency); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("read contacts company currency: %w", err)
	}
	return currency, nil
}

func (repo *Repository) CountContacts(
	ctx context.Context,
	companyID string,
	kind ContactType,
	search, status, scope string,
) (int, error) {
	var count int
	err := repo.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM business_contacts
		WHERE company_id = $1 AND contact_type = $2
		  AND ($3::text = '' OR name ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR phone ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR email ILIKE '%' || $3 || '%' ESCAPE '\')
		  AND ($4::text = 'all' OR is_active = ($4::text = 'active'))
		  AND (NULLIF($5, '')::uuid IS NULL OR created_by = NULLIF($5, '')::uuid)
	`, companyID, string(kind), escapeSearch(search), status, scope).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count business contacts: %w", err)
	}
	return count, nil
}

func (repo *Repository) ListContacts(
	ctx context.Context,
	companyID string,
	kind ContactType,
	cursor *contactCursor,
	search, status, scope string,
	limit int,
) ([]Contact, error) {
	var cursorName, cursorID any
	if cursor != nil {
		cursorName, cursorID = cursor.Name, cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT id::text, contact_type, name, COALESCE(phone, ''), COALESCE(email, ''),
		       COALESCE(address, ''), credit_limit_minor, payment_terms_days,
		       COALESCE(notes, ''), is_active, created_at
		FROM business_contacts
		WHERE company_id = $1 AND contact_type = $2
		  AND ($3::text = '' OR name ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR phone ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR email ILIKE '%' || $3 || '%' ESCAPE '\')
		  AND ($4::text = 'all' OR is_active = ($4::text = 'active'))
		  AND (NULLIF($5, '')::uuid IS NULL OR created_by = NULLIF($5, '')::uuid)
		  AND ($6::text IS NULL OR (lower(name), id::text) > ($6, $7))
		ORDER BY lower(name), id
		LIMIT $8
	`, companyID, string(kind), escapeSearch(search), status, scope,
		cursorName, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list business contacts: %w", err)
	}
	defer rows.Close()
	items := make([]Contact, 0, limit)
	for rows.Next() {
		var contact Contact
		var createdAt time.Time
		if err := rows.Scan(
			&contact.ID, &contact.Type, &contact.Name, &contact.Phone, &contact.Email,
			&contact.Address, &contact.CreditLimitMinor, &contact.PaymentTermsDays,
			&contact.Notes, &contact.IsActive, &createdAt,
		); err != nil {
			return nil, fmt.Errorf("scan business contact: %w", err)
		}
		contact.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
		items = append(items, contact)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read business contacts: %w", err)
	}
	return items, nil
}

func (repo *Repository) GetContact(
	ctx context.Context, companyID string, kind ContactType, contactID, scope string,
) (Contact, error) {
	contact, err := loadContact(ctx, repo.pool, companyID, kind, contactID, scope, false)
	if err != nil {
		return Contact{}, err
	}
	return contact, nil
}

func (repo *Repository) CreateContact(
	ctx context.Context,
	companyID, actorID, key, requestID, requestHash, scope string,
	write contactWrite,
) (Contact, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Contact{}, fmt.Errorf("begin contact creation: %w", err)
	}
	defer rollback(ctx, tx)

	claimed, previous, err := claimWrite(ctx, tx, companyID, key, requestHash, write.Type, "", scope)
	if err != nil {
		return Contact{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return Contact{}, fmt.Errorf("commit idempotent contact read: %w", err)
		}
		return previous, nil
	}

	var contactID string
	err = tx.QueryRow(ctx, `
		INSERT INTO business_contacts (
			company_id, contact_type, name, phone, email, address,
			credit_limit_minor, payment_terms_days, notes, is_active, created_by
		)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''),
		        $7, $8, NULLIF($9, ''), true, $10)
		RETURNING id::text
	`, companyID, string(write.Type), write.Name, write.Phone, write.Email,
		write.Address, write.CreditLimitMinor, write.PaymentTermsDays, write.Notes, actorID,
	).Scan(&contactID)
	if err != nil {
		return Contact{}, mapDatabaseError(err)
	}
	contact, err := loadContact(ctx, tx, companyID, write.Type, contactID, "", false)
	if err != nil {
		return Contact{}, err
	}
	if err := saveWriteResult(ctx, tx, companyID, key, contactID); err != nil {
		return Contact{}, err
	}
	if err := auditContact(ctx, tx, companyID, actorID, requestID,
		"contact.created", contactID, nil, contact); err != nil {
		return Contact{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Contact{}, mapDatabaseError(err)
	}
	contact.Created = true
	return contact, nil
}

func (repo *Repository) UpdateContact(
	ctx context.Context,
	companyID, actorID string,
	kind ContactType,
	contactID, key, requestID, requestHash, scope string,
	write contactWrite,
) (Contact, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Contact{}, fmt.Errorf("begin contact update: %w", err)
	}
	defer rollback(ctx, tx)

	claimed, previous, err := claimWrite(ctx, tx, companyID, key, requestHash, kind, contactID, scope)
	if err != nil {
		return Contact{}, err
	}
	if !claimed {
		if scope != "" && previous.ID != contactID {
			return Contact{}, ErrNotFound
		}
		if err := tx.Commit(ctx); err != nil {
			return Contact{}, fmt.Errorf("commit idempotent contact update read: %w", err)
		}
		return previous, nil
	}
	before, err := loadContact(ctx, tx, companyID, kind, contactID, scope, true)
	if err != nil {
		return Contact{}, err
	}
	if !sameContactValues(before, write) {
		if _, err := tx.Exec(ctx, `
			UPDATE business_contacts
			SET name = $4, phone = NULLIF($5, ''), email = NULLIF($6, ''),
			    address = NULLIF($7, ''), credit_limit_minor = $8,
			    payment_terms_days = $9, notes = NULLIF($10, ''),
			    is_active = $11, updated_at = now()
			WHERE company_id = $1 AND contact_type = $2 AND id = $3
		`, companyID, string(kind), contactID, write.Name, write.Phone, write.Email,
			write.Address, write.CreditLimitMinor, write.PaymentTermsDays,
			write.Notes, write.IsActive); err != nil {
			return Contact{}, mapDatabaseError(err)
		}
	}
	after, err := loadContact(ctx, tx, companyID, kind, contactID, scope, false)
	if err != nil {
		return Contact{}, err
	}
	if err := saveWriteResult(ctx, tx, companyID, key, contactID); err != nil {
		return Contact{}, err
	}
	if !sameContactValues(before, write) {
		action := "contact.updated"
		if before.IsActive && !after.IsActive {
			action = "contact.deactivated"
		} else if !before.IsActive && after.IsActive {
			action = "contact.reactivated"
		}
		if err := auditContact(ctx, tx, companyID, actorID, requestID,
			action, contactID, &before, after); err != nil {
			return Contact{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Contact{}, mapDatabaseError(err)
	}
	return after, nil
}

type contactQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func loadContact(
	ctx context.Context,
	query contactQuerier,
	companyID string,
	kind ContactType,
	contactID, scope string,
	forUpdate bool,
) (Contact, error) {
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE"
	}
	var contact Contact
	var createdAt time.Time
	err := query.QueryRow(ctx, `
		SELECT id::text, contact_type, name, COALESCE(phone, ''), COALESCE(email, ''),
		       COALESCE(address, ''), credit_limit_minor, payment_terms_days,
		       COALESCE(notes, ''), is_active, created_at
		FROM business_contacts
		WHERE company_id = $1 AND contact_type = $2 AND id = $3
		  AND (NULLIF($4, '')::uuid IS NULL OR created_by = NULLIF($4, '')::uuid)
	`+lock, companyID, string(kind), contactID, scope).Scan(
		&contact.ID, &contact.Type, &contact.Name, &contact.Phone, &contact.Email,
		&contact.Address, &contact.CreditLimitMinor, &contact.PaymentTermsDays,
		&contact.Notes, &contact.IsActive, &createdAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	if err != nil {
		return Contact{}, fmt.Errorf("read business contact: %w", err)
	}
	contact.CreatedAt = createdAt.UTC().Format(time.RFC3339Nano)
	return contact, nil
}

func claimWrite(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, requestHash string,
	kind ContactType,
	contactID string,
	scope string,
) (bool, Contact, error) {
	var claimed bool
	if err := tx.QueryRow(ctx, `
		INSERT INTO business_contact_write_idempotency (
			company_id, idempotency_key, request_hash
		)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING true
	`, companyID, key, requestHash).Scan(&claimed); err == nil {
		return true, Contact{}, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return false, Contact{}, fmt.Errorf("claim contact idempotency key: %w", err)
	}

	var existingHash, existingID string
	if err := tx.QueryRow(ctx, `
		SELECT request_hash, COALESCE(contact_id::text, '')
		FROM business_contact_write_idempotency
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key).Scan(&existingHash, &existingID); err != nil {
		return false, Contact{}, fmt.Errorf("read contact idempotency key: %w", err)
	}
	if existingHash != requestHash || existingID == "" ||
		contactID != "" && existingID != contactID {
		return false, Contact{}, ErrIdempotencyConflict
	}
	previous, err := loadContact(ctx, tx, companyID, kind, existingID, scope, false)
	if err != nil {
		return false, Contact{}, err
	}
	return false, previous, nil
}

func saveWriteResult(ctx context.Context, tx pgx.Tx, companyID, key, contactID string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE business_contact_write_idempotency
		SET contact_id = $3
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key, contactID); err != nil {
		return fmt.Errorf("save contact idempotency result: %w", err)
	}
	return nil
}

func auditContact(
	ctx context.Context,
	tx pgx.Tx,
	companyID, actorID, requestID, action, contactID string,
	before *Contact,
	after Contact,
) error {
	var beforeJSON any
	if before != nil {
		encoded, err := json.Marshal(before)
		if err != nil {
			return fmt.Errorf("encode contact audit before values: %w", err)
		}
		beforeJSON = string(encoded)
	}
	afterJSON, err := json.Marshal(after)
	if err != nil {
		return fmt.Errorf("encode contact audit after values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, entity_id, request_id,
			before_values, after_values
		)
		VALUES ($1, $2, $3, 'business_contact', $4, NULLIF($5, ''),
		        $6::jsonb, $7::jsonb)
	`, companyID, actorID, action, contactID, requestID, beforeJSON, string(afterJSON)); err != nil {
		return fmt.Errorf("audit business contact mutation: %w", err)
	}
	return nil
}

func sameContactValues(contact Contact, write contactWrite) bool {
	return contact.Name == write.Name && contact.Phone == write.Phone &&
		contact.Email == write.Email && contact.Address == write.Address &&
		contact.CreditLimitMinor == write.CreditLimitMinor &&
		contact.PaymentTermsDays == write.PaymentTermsDays &&
		contact.Notes == write.Notes && contact.IsActive == write.IsActive
}

func mapDatabaseError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return fmt.Errorf("write business contact: %w", err)
	}
	switch pgErr.Code {
	case "23505":
		return ErrIdempotencyConflict
	case "23503", "23514", "22P02":
		return ErrInvalidRequest
	default:
		return fmt.Errorf("write business contact: %w", err)
	}
}

func escapeSearch(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func rollback(ctx context.Context, tx pgx.Tx) {
	_ = tx.Rollback(ctx)
}
