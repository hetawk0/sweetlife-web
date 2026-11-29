package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/email"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultBatchSize = 1
	maxRetryAttempts = 20
	maxSealedPayload = 64 * 1024
)

type Event struct {
	UserID         string
	CompanyID      string
	RecipientEmail string
	Category       string
	TemplateKey    string
	IdempotencyKey string
	Data           email.TemplateData
	Mandatory      bool
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) (*Repository, error) {
	if pool == nil {
		return nil, errors.New("notification database is required")
	}
	return &Repository{pool: pool}, nil
}

func (repo *Repository) Enqueue(ctx context.Context, event Event) (bool, error) {
	if strings.TrimSpace(event.RecipientEmail) != event.RecipientEmail ||
		strings.TrimSpace(event.Category) == "" || strings.TrimSpace(event.IdempotencyKey) != event.IdempotencyKey ||
		len(event.IdempotencyKey) > 200 ||
		event.Data.ActionURL != "" || (event.TemplateKey != "business_activity" && event.TemplateKey != "security_notice") {
		return false, errors.New("notification event is invalid")
	}
	if _, err := email.RenderTemplate(event.TemplateKey, event.RecipientEmail, event.Data); err != nil {
		return false, err
	}
	if _, err := uuid.Parse(event.UserID); err != nil {
		return false, errors.New("notification user ID is invalid")
	}
	if event.CompanyID != "" {
		if _, err := uuid.Parse(event.CompanyID); err != nil {
			return false, errors.New("notification company ID is invalid")
		}
	}
	if !event.Mandatory && event.UserID != "" {
		var enabled bool
		err := repo.pool.QueryRow(ctx, `
			SELECT COALESCE((
				SELECT email_enabled
				FROM notification_preferences
				WHERE user_id = $1 AND category = $2
				  AND (company_id = NULLIF($3, '')::uuid OR company_id IS NULL)
				ORDER BY (company_id IS NULL), company_id
				LIMIT 1
			), true)
		`, event.UserID, event.Category, event.CompanyID).Scan(&enabled)
		if err != nil {
			return false, fmt.Errorf("read notification preference: %w", err)
		}
		if !enabled {
			return false, nil
		}
	}

	payload, err := json.Marshal(event.Data)
	if err != nil {
		return false, fmt.Errorf("encode notification payload: %w", err)
	}
	tag, err := repo.pool.Exec(ctx, `
		INSERT INTO email_outbox (
			category, template_key, recipient_email, payload, idempotency_key
		)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (idempotency_key) DO NOTHING
	`, event.Category, event.TemplateKey, event.RecipientEmail, payload, event.IdempotencyKey)
	if err != nil {
		return false, fmt.Errorf("enqueue email notification: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (repo *Repository) EnqueueAction(
	ctx context.Context,
	templateKey, recipientEmail, idempotencyKey string,
	sealedPayload []byte,
) error {
	if templateKey != "user_invitation" && templateKey != "password_reset" ||
		strings.TrimSpace(recipientEmail) != recipientEmail ||
		strings.TrimSpace(idempotencyKey) != idempotencyKey ||
		len(idempotencyKey) < 1 || len(idempotencyKey) > 200 ||
		len(sealedPayload) == 0 || len(sealedPayload) > maxSealedPayload {
		return errors.New("action email event is invalid")
	}
	if _, err := email.RenderTemplate(templateKey, recipientEmail, email.TemplateData{}); err != nil {
		return err
	}
	category := "user_management"
	if templateKey == "password_reset" {
		category = "account_security"
	}
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO email_outbox (
			category, template_key, recipient_email, payload_enc, idempotency_key
		)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (idempotency_key) DO NOTHING
	`, category, templateKey, recipientEmail, sealedPayload, idempotencyKey); err != nil {
		return fmt.Errorf("enqueue encrypted action email: %w", err)
	}
	return nil
}

type queuedEmail struct {
	ID             string
	Category       string
	TemplateKey    string
	RecipientEmail string
	IdempotencyKey string
	Payload        []byte
	PayloadEnc     []byte
	Attempts       int
}

func (repo *Repository) claim(ctx context.Context, limit int) ([]queuedEmail, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin email claim: %w", err)
	}
	defer rollback(ctx, tx)

	if _, err := tx.Exec(ctx, `
		UPDATE email_outbox
		SET status = 'failed', locked_at = NULL,
		    last_error = 'password reset expired before email delivery'
		WHERE template_key = 'password_reset' AND status = 'pending'
		  AND created_at <= now() - interval '30 minutes'
	`); err != nil {
		return nil, fmt.Errorf("expire stale password reset emails: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE email_outbox e
		SET status = 'failed', locked_at = NULL,
		    last_error = 'MFA email code expired before email delivery'
		WHERE e.template_key = 'mfa_login_code'
		  AND (
		      e.status IN ('pending', 'failed')
		      OR (e.status = 'processing' AND e.locked_at < now() - interval '5 minutes')
		  )
		  AND NOT EXISTS (
		      SELECT 1
		      FROM auth_challenges c
		      WHERE e.idempotency_key = 'mfa-login-email:' || encode(c.token_hash, 'hex')
		        AND c.purpose = 'mfa_login' AND c.consumed_at IS NULL
		        AND c.expires_at > now() AND c.attempts < 10
		        AND c.mfa_email_code_requested_at > now() - interval '10 minutes'
		  )
	`); err != nil {
		return nil, fmt.Errorf("expire stale MFA email codes: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE email_outbox e
		SET status = 'failed', locked_at = NULL,
		    last_error = 'email verification expired before email delivery'
		WHERE e.template_key = 'email_verification'
		  AND (
		      e.status IN ('pending', 'failed')
		      OR (e.status = 'processing' AND e.locked_at < now() - interval '5 minutes')
		  )
		  AND NOT EXISTS (
		      SELECT 1
		      FROM email_verification_challenges c
		      JOIN users u ON u.id = c.user_id
		      WHERE e.idempotency_key = 'email-verification:' || encode(c.token_hash, 'hex')
		        AND c.consumed_at IS NULL AND c.expires_at > now() AND c.attempts < 5
		        AND c.email = u.email AND u.is_active AND u.email_verified_at IS NULL
		  )
	`); err != nil {
		return nil, fmt.Errorf("expire stale email verification messages: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE email_outbox e
		SET status = 'failed', attempts = 20, locked_at = NULL,
		    last_error = 'invitation is no longer active'
		WHERE e.template_key = 'user_invitation'
		  AND e.status IN ('pending', 'failed')
		  AND NOT EXISTS (
		      SELECT 1
		      FROM user_invitations i
		      WHERE e.idempotency_key = 'invitation:' || encode(i.token_hash, 'hex')
		        AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
		  )
	`); err != nil {
		return nil, fmt.Errorf("expire inactive invitation emails: %w", err)
	}

	rows, err := tx.Query(ctx, `
		WITH candidates AS (
			SELECT id
			FROM email_outbox
			WHERE attempts < $1 AND (
				(status IN ('pending', 'failed') AND available_at <= now())
				OR (status = 'processing' AND locked_at < now() - interval '5 minutes')
			)
			  AND (template_key <> 'password_reset' OR created_at > now() - interval '30 minutes')
			AND (
			    template_key <> 'mfa_login_code'
			    OR EXISTS (
			        SELECT 1
			        FROM auth_challenges c
			        WHERE email_outbox.idempotency_key = 'mfa-login-email:' || encode(c.token_hash, 'hex')
			          AND c.purpose = 'mfa_login' AND c.consumed_at IS NULL
			          AND c.expires_at > now() AND c.attempts < 10
			          AND c.mfa_email_code_requested_at > now() - interval '10 minutes'
			    )
			)
			AND (
			    template_key <> 'email_verification'
			    OR EXISTS (
			        SELECT 1
			        FROM email_verification_challenges c
			        JOIN users u ON u.id = c.user_id
			        WHERE email_outbox.idempotency_key = 'email-verification:' || encode(c.token_hash, 'hex')
			          AND c.consumed_at IS NULL AND c.expires_at > now() AND c.attempts < 5
			          AND c.email = u.email AND u.is_active AND u.email_verified_at IS NULL
			    )
			)
			AND (
			    template_key <> 'user_invitation'
			    OR EXISTS (
			        SELECT 1
			        FROM user_invitations i
			        WHERE email_outbox.idempotency_key = 'invitation:' || encode(i.token_hash, 'hex')
			          AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
			    )
			)
			ORDER BY
				CASE WHEN template_key = 'mfa_login_code' THEN 0
				     WHEN template_key = 'email_verification' THEN 1
				     WHEN template_key = 'password_reset' THEN 2
				     WHEN template_key = 'user_invitation' THEN 3 ELSE 4 END,
				CASE WHEN template_key = 'password_reset' THEN created_at END DESC,
				available_at, created_at, id
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE email_outbox e
		SET status = 'processing', locked_at = now(), attempts = e.attempts + 1
		FROM candidates c
		WHERE e.id = c.id
		RETURNING e.id::text, e.category, e.template_key, e.recipient_email,
		          e.idempotency_key, e.payload, e.payload_enc, e.attempts
	`, maxRetryAttempts, limit)
	if err != nil {
		return nil, fmt.Errorf("claim queued email notifications: %w", err)
	}
	defer rows.Close()

	messages := make([]queuedEmail, 0)
	for rows.Next() {
		var message queuedEmail
		if err := rows.Scan(
			&message.ID, &message.Category, &message.TemplateKey, &message.RecipientEmail,
			&message.IdempotencyKey, &message.Payload, &message.PayloadEnc, &message.Attempts,
		); err != nil {
			return nil, fmt.Errorf("read queued email notification: %w", err)
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate queued email notifications: %w", err)
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit email claim: %w", err)
	}
	return messages, nil
}

func (repo *Repository) markSent(ctx context.Context, id string) error {
	if _, err := repo.pool.Exec(ctx, `
		UPDATE email_outbox SET status = 'sent', sent_at = now(),
		    locked_at = NULL, last_error = NULL
		WHERE id = $1
	`, id); err != nil {
		return fmt.Errorf("mark notification email sent: %w", err)
	}
	return nil
}

func (repo *Repository) markFailed(ctx context.Context, message queuedEmail) error {
	delay := retryDelay(message.Attempts)
	if message.Attempts >= maxRetryAttempts {
		delay = 24 * time.Hour
	}
	if _, err := repo.pool.Exec(ctx, `
		UPDATE email_outbox SET status = 'failed', locked_at = NULL,
		    available_at = now() + $2 * interval '1 second',
		    last_error = 'email delivery failed'
		WHERE id = $1
	`, message.ID, int64(delay.Seconds())); err != nil {
		return fmt.Errorf("schedule email retry: %w", err)
	}
	return nil
}

type Sender interface {
	Send(context.Context, email.Message) (email.Receipt, error)
}

type dispatcherRepository interface {
	claim(context.Context, int) ([]queuedEmail, error)
	markSent(context.Context, string) error
	markFailed(context.Context, queuedEmail) error
}

type Dispatcher struct {
	repository dispatcherRepository
	sender     Sender
	cipher     *PayloadCipher
	batchSize  int
}

func NewDispatcher(repository *Repository, sender Sender, payloadCipher ...*PayloadCipher) (*Dispatcher, error) {
	if repository == nil {
		return nil, errors.New("notification repository and email sender are required")
	}
	return newDispatcher(repository, sender, payloadCipher...)
}

func newDispatcher(repository dispatcherRepository, sender Sender, payloadCipher ...*PayloadCipher) (*Dispatcher, error) {
	if repository == nil || sender == nil {
		return nil, errors.New("notification repository and email sender are required")
	}
	dispatcher := &Dispatcher{repository: repository, sender: sender, batchSize: defaultBatchSize}
	if len(payloadCipher) > 0 {
		dispatcher.cipher = payloadCipher[0]
	}
	return dispatcher, nil
}

func (dispatcher *Dispatcher) DispatchPending(ctx context.Context) error {
	return dispatcher.processBatch(ctx)
}

func (dispatcher *Dispatcher) processBatch(ctx context.Context) error {
	messages, err := dispatcher.repository.claim(ctx, dispatcher.batchSize)
	if err != nil {
		return err
	}
	for _, queued := range messages {
		if err := ctx.Err(); err != nil {
			return err
		}
		payload := queued.Payload
		if len(queued.PayloadEnc) > 0 {
			if dispatcher.cipher == nil {
				err := errors.New("encrypted action email cannot be delivered without its key")
				if markErr := dispatcher.repository.markFailed(ctx, queued); markErr != nil {
					return errors.Join(err, markErr)
				}
				continue
			}
			payload, err = dispatcher.cipher.Open(queued.PayloadEnc, PayloadContext{
				Category: queued.Category, TemplateKey: queued.TemplateKey,
				RecipientEmail: queued.RecipientEmail, IdempotencyKey: queued.IdempotencyKey,
			})
			if err != nil {
				slog.Error("notification action payload could not be decrypted", "notification_id", queued.ID, "error", err)
				if markErr := dispatcher.repository.markFailed(ctx, queued); markErr != nil {
					return errors.Join(err, markErr)
				}
				continue
			}
		}
		var data email.TemplateData
		if err := json.Unmarshal(payload, &data); err != nil {
			if markErr := dispatcher.repository.markFailed(ctx, queued); markErr != nil {
				return errors.Join(err, markErr)
			}
			continue
		}
		message, err := email.RenderTemplate(queued.TemplateKey, queued.RecipientEmail, data)
		if err == nil {
			message.IdempotencyKey = queued.IdempotencyKey
			_, err = dispatcher.sender.Send(ctx, message)
		}
		if err != nil {
			slog.Warn("notification email delivery failed", "notification_id", queued.ID, "error", err)
			if markErr := dispatcher.repository.markFailed(ctx, queued); markErr != nil {
				return errors.Join(err, markErr)
			}
			continue
		}
		if err := dispatcher.repository.markSent(ctx, queued.ID); err != nil {
			return err
		}
	}
	return nil
}

func retryDelay(attempt int) time.Duration {
	delay := time.Minute
	for range max(attempt-1, 0) {
		delay *= 2
		if delay >= time.Hour {
			return time.Hour
		}
	}
	return delay
}

func rollback(ctx context.Context, tx pgx.Tx) {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		slog.Warn("notification transaction rollback failed", "error", err)
	}
}
