package products

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) (*Repository, error) {
	if pool == nil {
		return nil, errors.New("product database pool is required")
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
		return "", fmt.Errorf("read product company currency: %w", err)
	}
	return currency, nil
}

func (repo *Repository) CountProducts(
	ctx context.Context,
	companyID, search, status string,
) (int, error) {
	var count int
	if err := repo.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM products
		WHERE company_id = $1
		  AND ($2::text = '' OR sku ILIKE '%' || $2 || '%' ESCAPE '\'
		       OR name ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND ($3::text = 'all' OR is_active = ($3::text = 'active'))
	`, companyID, escapeSearch(search), status).Scan(&count); err != nil {
		return 0, fmt.Errorf("count products: %w", err)
	}
	return count, nil
}

func (repo *Repository) ListProducts(
	ctx context.Context,
	companyID string,
	cursor *cursor,
	search, status string,
	limit int,
) ([]Product, error) {
	var cursorSKU, cursorID any
	if cursor != nil {
		cursorSKU, cursorID = cursor.SKU, cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT id::text, sku, name, package_size, unit,
		       price_usd_minor, price_lrd_minor, unit_cost_minor, is_active
		FROM products
		WHERE company_id = $1
		  AND ($2::text = '' OR sku ILIKE '%' || $2 || '%' ESCAPE '\'
		       OR name ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND ($3::text = 'all' OR is_active = ($3::text = 'active'))
		  AND ($4::text IS NULL OR (sku, id::text) > ($4, $5))
		ORDER BY sku, id
		LIMIT $6
	`, companyID, escapeSearch(search), status, cursorSKU, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	items := make([]Product, 0, limit)
	for rows.Next() {
		product, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, product)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read products: %w", err)
	}
	return items, nil
}

func (repo *Repository) CreateProduct(
	ctx context.Context,
	companyID, actorID, key, requestID, requestHash string,
	write ProductWrite,
) (Product, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin product creation: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockProductWrites(ctx, tx, companyID); err != nil {
		return Product{}, err
	}
	claimed, previous, err := claimProductWrite(ctx, tx, companyID, key, requestHash)
	if err != nil {
		return Product{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return Product{}, fmt.Errorf("commit idempotent product read: %w", err)
		}
		return previous, nil
	}

	var productID string
	err = tx.QueryRow(ctx, `
		INSERT INTO products (
			company_id, sku, name, package_size, unit,
			price_usd_minor, price_lrd_minor, unit_cost_minor, is_active, created_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true, $9)
		RETURNING id::text
	`, companyID, write.SKU, write.Name, write.PackageSize, write.Unit,
		write.PriceUSDMinor, write.PriceLRDMinor, write.UnitCostMinor, actorID).Scan(&productID)
	if err != nil {
		return Product{}, mapDatabaseError(err)
	}
	product, err := loadProduct(ctx, tx, companyID, productID, false)
	if err != nil {
		return Product{}, err
	}
	if err := saveProductWriteResult(ctx, tx, companyID, key, productID); err != nil {
		return Product{}, err
	}
	if err := auditProduct(ctx, tx, companyID, actorID, requestID, "product.created", productID, nil, product); err != nil {
		return Product{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, mapDatabaseError(err)
	}
	product.Created = true
	return product, nil
}

func (repo *Repository) UpdateProduct(
	ctx context.Context,
	companyID, actorID, productID, key, requestID, requestHash string,
	write ProductWrite,
) (Product, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin product update: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockProductWrites(ctx, tx, companyID); err != nil {
		return Product{}, err
	}
	claimed, previous, err := claimProductWrite(ctx, tx, companyID, key, requestHash)
	if err != nil {
		return Product{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return Product{}, fmt.Errorf("commit idempotent product read: %w", err)
		}
		return previous, nil
	}
	before, err := loadProduct(ctx, tx, companyID, productID, true)
	if err != nil {
		return Product{}, err
	}
	if before.SKU != write.SKU || before.Name != write.Name ||
		before.PackageSize != write.PackageSize || before.Unit != write.Unit ||
		!equalMinor(before.PriceUSDMinor, write.PriceUSDMinor) ||
		!equalMinor(before.PriceLRDMinor, write.PriceLRDMinor) ||
		!equalMinor(before.UnitCostMinor, write.UnitCostMinor) ||
		before.IsActive != write.IsActive {
		if _, err := tx.Exec(ctx, `
			UPDATE products
			SET sku = $3, name = $4, package_size = $5, unit = $6,
			    price_usd_minor = $7, price_lrd_minor = $8, unit_cost_minor = $9,
			    is_active = $10, updated_at = now()
			WHERE company_id = $1 AND id = $2
		`, companyID, productID, write.SKU, write.Name, write.PackageSize, write.Unit,
			write.PriceUSDMinor, write.PriceLRDMinor, write.UnitCostMinor, write.IsActive); err != nil {
			return Product{}, mapDatabaseError(err)
		}
	}
	product, err := loadProduct(ctx, tx, companyID, productID, false)
	if err != nil {
		return Product{}, err
	}
	if err := saveProductWriteResult(ctx, tx, companyID, key, productID); err != nil {
		return Product{}, err
	}
	if !equalProduct(before, product) {
		action := "product.updated"
		if before.IsActive && !product.IsActive {
			action = "product.deactivated"
		} else if !before.IsActive && product.IsActive {
			action = "product.reactivated"
		}
		if err := auditProduct(ctx, tx, companyID, actorID, requestID, action, productID, &before, product); err != nil {
			return Product{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, mapDatabaseError(err)
	}
	return product, nil
}

type productRow interface {
	Scan(...any) error
}

func scanProduct(row productRow) (Product, error) {
	var product Product
	var usd, lrd, cost pgtype.Int8
	if err := row.Scan(
		&product.ID, &product.SKU, &product.Name, &product.PackageSize, &product.Unit,
		&usd, &lrd, &cost, &product.IsActive,
	); err != nil {
		return Product{}, fmt.Errorf("scan product: %w", err)
	}
	product.PriceUSDMinor = nullableInt64(usd)
	product.PriceLRDMinor = nullableInt64(lrd)
	product.UnitCostMinor = nullableInt64(cost)
	return product, nil
}

func loadProduct(
	ctx context.Context,
	queryer interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	},
	companyID, productID string,
	forUpdate bool,
) (Product, error) {
	query := `
		SELECT id::text, sku, name, package_size, unit,
		       price_usd_minor, price_lrd_minor, unit_cost_minor, is_active
		FROM products
		WHERE company_id = $1 AND id = $2
	`
	if forUpdate {
		query += " FOR UPDATE"
	}
	product, err := scanProduct(queryer.QueryRow(ctx, query, companyID, productID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Product{}, ErrNotFound
		}
		return Product{}, err
	}
	return product, nil
}

func lockProductWrites(ctx context.Context, tx pgx.Tx, companyID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), 13001)`, companyID); err != nil {
		return fmt.Errorf("lock company product writes: %w", err)
	}
	return nil
}

func claimProductWrite(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, requestHash string,
) (bool, Product, error) {
	var claimed int
	err := tx.QueryRow(ctx, `
		INSERT INTO product_write_idempotency (company_id, idempotency_key, request_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING 1
	`, companyID, key, requestHash).Scan(&claimed)
	if err == nil {
		return true, Product{}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, Product{}, fmt.Errorf("claim product idempotency key: %w", err)
	}
	var existingHash, productID string
	if err := tx.QueryRow(ctx, `
		SELECT request_hash, COALESCE(product_id::text, '')
		FROM product_write_idempotency
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key).Scan(&existingHash, &productID); err != nil {
		return false, Product{}, fmt.Errorf("read product idempotency key: %w", err)
	}
	if existingHash != requestHash || productID == "" {
		return false, Product{}, ErrIdempotencyConflict
	}
	product, err := loadProduct(ctx, tx, companyID, productID, false)
	if err != nil {
		return false, Product{}, err
	}
	return false, product, nil
}

func saveProductWriteResult(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, productID string,
) error {
	if _, err := tx.Exec(ctx, `
		UPDATE product_write_idempotency SET product_id = $3
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key, productID); err != nil {
		return fmt.Errorf("save product idempotency result: %w", err)
	}
	return nil
}

func auditProduct(
	ctx context.Context,
	tx pgx.Tx,
	companyID, actorID, requestID, action, productID string,
	before *Product,
	after Product,
) error {
	var beforeJSON any
	if before != nil {
		data, err := json.Marshal(before)
		if err != nil {
			return fmt.Errorf("encode previous product values: %w", err)
		}
		beforeJSON = string(data)
	}
	afterData, err := json.Marshal(after)
	if err != nil {
		return fmt.Errorf("encode product values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, entity_id, request_id,
			before_values, after_values
		)
		VALUES ($1, $2, $3, 'product', $4, NULLIF($5, ''),
		        $6::jsonb, $7::jsonb)
	`, companyID, actorID, action, productID, requestID, beforeJSON, string(afterData)); err != nil {
		return fmt.Errorf("audit product mutation: %w", err)
	}
	return nil
}

func equalProduct(first, second Product) bool {
	return first.SKU == second.SKU && first.Name == second.Name &&
		first.PackageSize == second.PackageSize && first.Unit == second.Unit &&
		equalMinor(first.PriceUSDMinor, second.PriceUSDMinor) &&
		equalMinor(first.PriceLRDMinor, second.PriceLRDMinor) &&
		equalMinor(first.UnitCostMinor, second.UnitCostMinor) &&
		first.IsActive == second.IsActive
}

func equalMinor(first, second *int64) bool {
	return first == nil && second == nil ||
		first != nil && second != nil && *first == *second
}

func nullableInt64(value pgtype.Int8) *int64 {
	if !value.Valid {
		return nil
	}
	amount := value.Int64
	return &amount
}

func escapeSearch(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func mapDatabaseError(err error) error {
	var databaseError *pgconn.PgError
	if errors.As(err, &databaseError) {
		if databaseError.Code == "23505" && databaseError.ConstraintName == "products_company_sku_unique" {
			return ErrProductConflict
		}
	}
	return fmt.Errorf("write product: %w", err)
}

func rollback(ctx context.Context, tx pgx.Tx) {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		slog.Warn("product transaction rollback failed", "error", err)
	}
}
