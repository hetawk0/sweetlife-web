package inventory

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
		return nil, errors.New("inventory database pool is required")
	}
	return &Repository{pool: pool}, nil
}

func (repo *Repository) CountLocations(ctx context.Context, companyID, search, status string) (int, error) {
	var count int
	err := repo.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM inventory_locations
		WHERE company_id = $1
		  AND ($2::text = '' OR name ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND ($3::text = 'all' OR is_active = ($3::text = 'active'))
	`, companyID, escapeSearch(search), status).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count inventory locations: %w", err)
	}
	return count, nil
}

func (repo *Repository) ListLocations(
	ctx context.Context,
	companyID string,
	cursor *locationCursor,
	search, status string,
	limit int,
) ([]Location, error) {
	var cursorName, cursorID any
	if cursor != nil {
		cursorName, cursorID = cursor.Name, cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT id::text, name, is_active
		FROM inventory_locations
		WHERE company_id = $1
		  AND ($2::text = '' OR name ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND ($3::text = 'all' OR is_active = ($3::text = 'active'))
		  AND ($4::text IS NULL OR (name, id::text) > ($4, $5))
		ORDER BY name, id
		LIMIT $6
	`, companyID, escapeSearch(search), status, cursorName, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list inventory locations: %w", err)
	}
	defer rows.Close()
	items := make([]Location, 0, limit)
	for rows.Next() {
		var item Location
		if err := rows.Scan(&item.ID, &item.Name, &item.IsActive); err != nil {
			return nil, fmt.Errorf("scan inventory location: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read inventory locations: %w", err)
	}
	return items, nil
}

func (repo *Repository) CreateLocation(
	ctx context.Context,
	companyID, actorID, key, requestID, requestHash, name string,
) (Location, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Location{}, fmt.Errorf("begin location creation: %w", err)
	}
	defer rollback(ctx, tx)
	claimed, previous, err := claimLocationWrite(ctx, tx, companyID, key, requestHash)
	if err != nil {
		return Location{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return Location{}, fmt.Errorf("commit idempotent location read: %w", err)
		}
		return previous, nil
	}
	var location Location
	if err := tx.QueryRow(ctx, `
		INSERT INTO inventory_locations (company_id, name, created_by)
		VALUES ($1, $2, $3)
		RETURNING id::text, name, is_active
	`, companyID, name, actorID).Scan(&location.ID, &location.Name, &location.IsActive); err != nil {
		return Location{}, mapDatabaseError(err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE inventory_location_idempotency SET location_id = $3
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key, location.ID); err != nil {
		return Location{}, fmt.Errorf("save location idempotency result: %w", err)
	}
	if err := auditInventory(ctx, tx, companyID, actorID, requestID,
		"inventory.location_created", "inventory_location", location.ID, nil, location); err != nil {
		return Location{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Location{}, mapDatabaseError(err)
	}
	location.Created = true
	return location, nil
}

func (repo *Repository) CountBalances(
	ctx context.Context,
	companyID, locationID, search, status string,
) (int, error) {
	var count int
	var locationExists bool
	err := repo.pool.QueryRow(ctx, `
		SELECT count(p.id),
		       EXISTS (SELECT 1 FROM inventory_locations WHERE company_id = $1 AND id = $2)
		FROM products p
		WHERE p.company_id = $1
		  AND ($3::text = '' OR p.sku ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR p.name ILIKE '%' || $3 || '%' ESCAPE '\')
		  AND ($4::text = 'all' OR p.is_active = ($4::text = 'active'))
	`, companyID, locationID, escapeSearch(search), status).Scan(&count, &locationExists)
	if err != nil {
		return 0, fmt.Errorf("count inventory balances: %w", err)
	}
	if !locationExists {
		return 0, ErrNotFound
	}
	return count, nil
}

func (repo *Repository) ListBalances(
	ctx context.Context,
	companyID, locationID string,
	cursor *balanceCursor,
	search, status string,
	limit int,
) ([]Balance, error) {
	var cursorSKU, cursorID any
	if cursor != nil {
		cursorSKU, cursorID = cursor.SKU, cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT p.id::text, p.sku, p.name, p.unit,
		       COALESCE(sum(m.quantity_delta), 0)::bigint
		FROM products p
		LEFT JOIN inventory_movements m
		  ON m.company_id = p.company_id AND m.product_id = p.id AND m.location_id = $2
		WHERE p.company_id = $1
		  AND ($3::text = '' OR p.sku ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR p.name ILIKE '%' || $3 || '%' ESCAPE '\')
		  AND ($4::text = 'all' OR p.is_active = ($4::text = 'active'))
		  AND ($5::text IS NULL OR (p.sku, p.id::text) > ($5, $6))
		GROUP BY p.id
		ORDER BY p.sku, p.id
		LIMIT $7
	`, companyID, locationID, escapeSearch(search), status, cursorSKU, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list inventory balances: %w", err)
	}
	defer rows.Close()
	items := make([]Balance, 0, limit)
	for rows.Next() {
		var item Balance
		if err := rows.Scan(
			&item.ProductID, &item.SKU, &item.ProductName, &item.Unit, &item.QuantityOnHand,
		); err != nil {
			return nil, fmt.Errorf("scan inventory balance: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read inventory balances: %w", err)
	}
	return items, nil
}

func (repo *Repository) CountProductionRuns(
	ctx context.Context,
	companyID, locationID, search, status string,
) (int, error) {
	var count int
	err := repo.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM production_runs r
		JOIN products p ON p.company_id = r.company_id AND p.id = r.product_id
		JOIN inventory_locations l ON l.company_id = r.company_id AND l.id = r.location_id
		WHERE r.company_id = $1
		  AND ($2::uuid IS NULL OR r.location_id = $2)
		  AND ($3::text = '' OR p.sku ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR p.name ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR COALESCE(r.batch_reference, '') ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR r.responsible_person ILIKE '%' || $3 || '%' ESCAPE '\')
		  AND ($4::text = 'all' OR r.status = $4)
	`, companyID, nullableUUID(locationID), escapeSearch(search), status).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count production runs: %w", err)
	}
	return count, nil
}

func (repo *Repository) ListProductionRuns(
	ctx context.Context,
	companyID string,
	cursor *productionCursor,
	locationID, search, status string,
	limit int,
) ([]ProductionRun, error) {
	var cursorDate, cursorID any
	if cursor != nil {
		cursorDate, cursorID = cursor.Date, cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT r.id::text, r.product_id::text, p.sku, p.name,
		       r.location_id::text, l.name, r.production_date,
		       r.quantity_produced, r.quantity_wasted, r.waste_reason,
		       r.batch_reference, r.responsible_person, r.notes, r.status,
		       r.created_by::text, r.approved_by::text, r.approved_at, r.created_at
		FROM production_runs r
		JOIN products p ON p.company_id = r.company_id AND p.id = r.product_id
		JOIN inventory_locations l ON l.company_id = r.company_id AND l.id = r.location_id
		WHERE r.company_id = $1
		  AND ($2::uuid IS NULL OR r.location_id = $2)
		  AND ($3::text = '' OR p.sku ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR p.name ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR COALESCE(r.batch_reference, '') ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR r.responsible_person ILIKE '%' || $3 || '%' ESCAPE '\')
		  AND ($4::text = 'all' OR r.status = $4)
		  AND ($5::date IS NULL OR (r.production_date, r.id::text) < ($5, $6))
		ORDER BY r.production_date DESC, r.id DESC
		LIMIT $7
	`, companyID, nullableUUID(locationID), escapeSearch(search), status, cursorDate, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list production runs: %w", err)
	}
	defer rows.Close()
	items := make([]ProductionRun, 0, limit)
	for rows.Next() {
		item, err := scanProductionRun(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read production runs: %w", err)
	}
	return items, nil
}

func (repo *Repository) CountStockAdjustments(
	ctx context.Context,
	companyID, locationID, productID, search, status string,
) (int, error) {
	var count int
	err := repo.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM stock_adjustments a
		JOIN products p ON p.company_id = a.company_id AND p.id = a.product_id
		JOIN inventory_locations l ON l.company_id = a.company_id AND l.id = a.location_id
		WHERE a.company_id = $1
		  AND ($2::uuid IS NULL OR a.location_id = $2)
		  AND ($3::uuid IS NULL OR a.product_id = $3)
		  AND ($4::text = '' OR p.sku ILIKE '%' || $4 || '%' ESCAPE '\'
		       OR p.name ILIKE '%' || $4 || '%' ESCAPE '\'
		       OR l.name ILIKE '%' || $4 || '%' ESCAPE '\'
		       OR a.reason ILIKE '%' || $4 || '%' ESCAPE '\')
		  AND ($5::text = 'all' OR a.status = $5)
	`, companyID, nullableUUID(locationID), nullableUUID(productID), escapeSearch(search), status).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count stock adjustments: %w", err)
	}
	return count, nil
}

func (repo *Repository) ListStockAdjustments(
	ctx context.Context,
	companyID string,
	cursor *stockAdjustmentCursor,
	locationID, productID, search, status string,
	limit int,
) ([]StockAdjustment, error) {
	var cursorDate, cursorID any
	if cursor != nil {
		cursorDate, cursorID = cursor.Date, cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT a.id::text, a.product_id::text, p.sku, p.name,
		       a.location_id::text, l.name, a.adjustment_date, a.quantity_delta,
		       a.reason, a.status, a.created_by::text, a.approved_by::text,
		       a.approved_at, a.created_at
		FROM stock_adjustments a
		JOIN products p ON p.company_id = a.company_id AND p.id = a.product_id
		JOIN inventory_locations l ON l.company_id = a.company_id AND l.id = a.location_id
		WHERE a.company_id = $1
		  AND ($2::uuid IS NULL OR a.location_id = $2)
		  AND ($3::uuid IS NULL OR a.product_id = $3)
		  AND ($4::text = '' OR p.sku ILIKE '%' || $4 || '%' ESCAPE '\'
		       OR p.name ILIKE '%' || $4 || '%' ESCAPE '\'
		       OR l.name ILIKE '%' || $4 || '%' ESCAPE '\'
		       OR a.reason ILIKE '%' || $4 || '%' ESCAPE '\')
		  AND ($5::text = 'all' OR a.status = $5)
		  AND ($6::date IS NULL OR (a.adjustment_date, a.id::text) < ($6, $7))
		ORDER BY a.adjustment_date DESC, a.id DESC
		LIMIT $8
	`, companyID, nullableUUID(locationID), nullableUUID(productID),
		escapeSearch(search), status, cursorDate, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list stock adjustments: %w", err)
	}
	defer rows.Close()
	items := make([]StockAdjustment, 0, limit)
	for rows.Next() {
		item, err := scanStockAdjustment(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read stock adjustments: %w", err)
	}
	return items, nil
}

func (repo *Repository) GetStockAdjustment(
	ctx context.Context,
	companyID, adjustmentID string,
) (StockAdjustment, error) {
	return loadStockAdjustment(ctx, repo.pool, companyID, adjustmentID, false)
}

func (repo *Repository) CreateStockAdjustment(
	ctx context.Context,
	companyID, actorID, key, requestID, requestHash string,
	write stockAdjustmentWrite,
) (StockAdjustment, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return StockAdjustment{}, fmt.Errorf("begin stock adjustment: %w", err)
	}
	defer rollback(ctx, tx)
	claimed, previous, err := claimStockAdjustmentWrite(ctx, tx, companyID, key, requestHash)
	if err != nil {
		return StockAdjustment{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return StockAdjustment{}, fmt.Errorf("commit idempotent stock adjustment read: %w", err)
		}
		return previous, nil
	}
	var valid bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM products p
			JOIN inventory_locations l ON l.company_id = p.company_id
			WHERE p.company_id = $1 AND p.id = $2 AND p.is_active
			  AND l.id = $3 AND l.is_active
		)
	`, companyID, write.ProductID, write.LocationID).Scan(&valid); err != nil {
		return StockAdjustment{}, fmt.Errorf("validate stock adjustment product and location: %w", err)
	}
	if !valid {
		return StockAdjustment{}, ErrNotFound
	}
	adjustment, err := insertStockAdjustment(ctx, tx, companyID, actorID, write)
	if err != nil {
		return StockAdjustment{}, mapDatabaseError(err)
	}
	if err := saveStockAdjustmentWriteResult(ctx, tx, companyID, key, adjustment.ID); err != nil {
		return StockAdjustment{}, err
	}
	if err := auditInventory(ctx, tx, companyID, actorID, requestID,
		"stock_adjustment.created", "stock_adjustment", adjustment.ID, nil, adjustment); err != nil {
		return StockAdjustment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return StockAdjustment{}, mapDatabaseError(err)
	}
	adjustment.Created = true
	return adjustment, nil
}

func (repo *Repository) ApproveStockAdjustment(
	ctx context.Context,
	companyID, actorID, adjustmentID, key, requestID, requestHash string,
) (StockAdjustment, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return StockAdjustment{}, fmt.Errorf("begin stock adjustment approval: %w", err)
	}
	defer rollback(ctx, tx)
	claimed, previous, err := claimStockAdjustmentWrite(ctx, tx, companyID, key, requestHash)
	if err != nil {
		return StockAdjustment{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return StockAdjustment{}, fmt.Errorf("commit idempotent stock adjustment approval: %w", err)
		}
		return previous, nil
	}
	before, err := loadStockAdjustment(ctx, tx, companyID, adjustmentID, true)
	if err != nil {
		return StockAdjustment{}, err
	}
	if before.Status != "draft" {
		return StockAdjustment{}, ErrConflict
	}
	locationActive, err := lockInventoryLocation(ctx, tx, companyID, before.LocationID)
	if err != nil {
		return StockAdjustment{}, err
	}
	if !locationActive {
		return StockAdjustment{}, ErrConflict
	}
	var productActive bool
	if err := tx.QueryRow(ctx, `
		SELECT is_active FROM products
		WHERE company_id = $1 AND id = $2
		FOR SHARE
	`, companyID, before.ProductID).Scan(&productActive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StockAdjustment{}, ErrNotFound
		}
		return StockAdjustment{}, fmt.Errorf("verify stock adjustment product: %w", err)
	}
	if !productActive {
		return StockAdjustment{}, ErrConflict
	}
	var quantityOnHand int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(sum(quantity_delta), 0)::bigint
		FROM inventory_movements
		WHERE company_id = $1 AND location_id = $2 AND product_id = $3
	`, companyID, before.LocationID, before.ProductID).Scan(&quantityOnHand); err != nil {
		return StockAdjustment{}, fmt.Errorf("read stock before adjustment: %w", err)
	}
	if before.QuantityDelta < 0 && quantityOnHand < -before.QuantityDelta ||
		before.QuantityDelta > 0 && quantityOnHand > int64(1<<63-1)-before.QuantityDelta {
		return StockAdjustment{}, ErrInsufficientStock
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO inventory_movements (
			company_id, location_id, product_id, source_type, source_id,
			movement_type, quantity_delta, occurred_on, created_by
		)
		VALUES ($1, $2, $3, 'adjustment', $4, 'adjustment', $5, $6, $7)
	`, companyID, before.LocationID, before.ProductID, before.ID,
		before.QuantityDelta, before.AdjustmentDate, actorID); err != nil {
		return StockAdjustment{}, fmt.Errorf("record stock adjustment movement: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE stock_adjustments
		SET status = 'approved', approved_by = $3, approved_at = now()
		WHERE company_id = $1 AND id = $2
	`, companyID, adjustmentID, actorID); err != nil {
		return StockAdjustment{}, fmt.Errorf("approve stock adjustment: %w", err)
	}
	after, err := loadStockAdjustment(ctx, tx, companyID, adjustmentID, false)
	if err != nil {
		return StockAdjustment{}, err
	}
	if err := saveStockAdjustmentWriteResult(ctx, tx, companyID, key, adjustmentID); err != nil {
		return StockAdjustment{}, err
	}
	if err := auditInventory(ctx, tx, companyID, actorID, requestID,
		"stock_adjustment.approved", "stock_adjustment", adjustmentID, &before, after); err != nil {
		return StockAdjustment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return StockAdjustment{}, mapDatabaseError(err)
	}
	return after, nil
}

func (repo *Repository) CreateProductionRun(
	ctx context.Context,
	companyID, actorID, key, requestID, requestHash string,
	write productionWrite,
) (ProductionRun, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return ProductionRun{}, fmt.Errorf("begin production record: %w", err)
	}
	defer rollback(ctx, tx)
	claimed, previous, err := claimProductionWrite(ctx, tx, companyID, key, requestHash)
	if err != nil {
		return ProductionRun{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return ProductionRun{}, fmt.Errorf("commit idempotent production read: %w", err)
		}
		return previous, nil
	}
	var valid bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM products p
			JOIN inventory_locations l ON l.company_id = p.company_id
			WHERE p.company_id = $1 AND p.id = $2 AND p.is_active
			  AND l.id = $3 AND l.is_active
		)
	`, companyID, write.ProductID, write.LocationID).Scan(&valid); err != nil {
		return ProductionRun{}, fmt.Errorf("validate production product and location: %w", err)
	}
	if !valid {
		return ProductionRun{}, ErrNotFound
	}
	run, err := insertProductionRun(ctx, tx, companyID, actorID, write)
	if err != nil {
		return ProductionRun{}, mapDatabaseError(err)
	}
	if err := saveProductionWriteResult(ctx, tx, companyID, key, run.ID); err != nil {
		return ProductionRun{}, err
	}
	if err := auditInventory(ctx, tx, companyID, actorID, requestID,
		"production.created", "production_run", run.ID, nil, run); err != nil {
		return ProductionRun{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ProductionRun{}, mapDatabaseError(err)
	}
	run.Created = true
	return run, nil
}

func (repo *Repository) ApproveProductionRun(
	ctx context.Context,
	companyID, actorID, runID, key, requestID, requestHash string,
) (ProductionRun, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return ProductionRun{}, fmt.Errorf("begin production approval: %w", err)
	}
	defer rollback(ctx, tx)
	claimed, previous, err := claimProductionWrite(ctx, tx, companyID, key, requestHash)
	if err != nil {
		return ProductionRun{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return ProductionRun{}, fmt.Errorf("commit idempotent production approval: %w", err)
		}
		return previous, nil
	}
	before, err := loadProductionRun(ctx, tx, companyID, runID, true)
	if err != nil {
		return ProductionRun{}, err
	}
	if before.Status != "draft" {
		return ProductionRun{}, ErrConflict
	}
	locationActive, err := lockInventoryLocation(ctx, tx, companyID, before.LocationID)
	if err != nil {
		return ProductionRun{}, err
	}
	if !locationActive {
		return ProductionRun{}, ErrConflict
	}
	var active bool
	if err := tx.QueryRow(ctx, `
		SELECT is_active FROM products WHERE company_id = $1 AND id = $2 FOR SHARE
	`, companyID, before.ProductID).Scan(&active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProductionRun{}, ErrNotFound
		}
		return ProductionRun{}, fmt.Errorf("verify production product: %w", err)
	}
	if !active {
		return ProductionRun{}, ErrConflict
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO inventory_movements (
			company_id, location_id, product_id, source_type, source_id,
			movement_type, quantity_delta, occurred_on, created_by
		)
		VALUES ($1, $2, $3, 'production', $4, 'production_in', $5, $6, $7)
	`, companyID, before.LocationID, before.ProductID, before.ID,
		before.QuantityProduced, before.ProductionDate, actorID); err != nil {
		return ProductionRun{}, fmt.Errorf("record production stock movement: %w", err)
	}
	if before.QuantityWasted > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_movements (
				company_id, location_id, product_id, source_type, source_id,
				movement_type, quantity_delta, occurred_on, created_by
			)
			VALUES ($1, $2, $3, 'production', $4, 'production_waste', $5, $6, $7)
		`, companyID, before.LocationID, before.ProductID, before.ID,
			-before.QuantityWasted, before.ProductionDate, actorID); err != nil {
			return ProductionRun{}, fmt.Errorf("record production wastage movement: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE production_runs
		SET status = 'approved', approved_by = $3, approved_at = now()
		WHERE company_id = $1 AND id = $2
	`, companyID, runID, actorID); err != nil {
		return ProductionRun{}, fmt.Errorf("approve production record: %w", err)
	}
	after, err := loadProductionRun(ctx, tx, companyID, runID, false)
	if err != nil {
		return ProductionRun{}, err
	}
	if err := saveProductionWriteResult(ctx, tx, companyID, key, runID); err != nil {
		return ProductionRun{}, err
	}
	if err := auditInventory(ctx, tx, companyID, actorID, requestID,
		"production.approved", "production_run", runID, &before, after); err != nil {
		return ProductionRun{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ProductionRun{}, mapDatabaseError(err)
	}
	return after, nil
}

type rowScanner interface {
	Scan(...any) error
}

func insertProductionRun(
	ctx context.Context,
	tx pgx.Tx,
	companyID, actorID string,
	write productionWrite,
) (ProductionRun, error) {
	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO production_runs (
			company_id, product_id, location_id, production_date, quantity_produced,
			quantity_wasted, waste_reason, batch_reference, responsible_person,
			notes, created_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id::text
	`, companyID, write.ProductID, write.LocationID, write.ProductionDate,
		write.QuantityProduced, write.QuantityWasted, write.WasteReason,
		write.BatchReference, write.ResponsiblePerson, write.Notes, actorID).Scan(&id); err != nil {
		return ProductionRun{}, err
	}
	return loadProductionRun(ctx, tx, companyID, id, false)
}

func scanProductionRun(row rowScanner) (ProductionRun, error) {
	var run ProductionRun
	var date timeDate
	var waste, batch, notes, approvedBy pgtype.Text
	var approvedAt pgtype.Timestamptz
	if err := row.Scan(
		&run.ID, &run.ProductID, &run.ProductSKU, &run.ProductName,
		&run.LocationID, &run.LocationName, &date, &run.QuantityProduced,
		&run.QuantityWasted, &waste, &batch, &run.ResponsiblePerson,
		&notes, &run.Status, &run.CreatedBy, &approvedBy, &approvedAt, &run.CreatedAt,
	); err != nil {
		return ProductionRun{}, fmt.Errorf("scan production record: %w", err)
	}
	run.ProductionDate = date.Time.Format("2006-01-02")
	run.WasteReason = nullableText(waste)
	run.BatchReference = nullableText(batch)
	run.Notes = nullableText(notes)
	run.ApprovedBy = nullableText(approvedBy)
	if approvedAt.Valid {
		run.ApprovedAt = &approvedAt.Time
	}
	return run, nil
}

func insertStockAdjustment(
	ctx context.Context,
	tx pgx.Tx,
	companyID, actorID string,
	write stockAdjustmentWrite,
) (StockAdjustment, error) {
	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO stock_adjustments (
			company_id, product_id, location_id, adjustment_date,
			quantity_delta, reason, created_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id::text
	`, companyID, write.ProductID, write.LocationID, write.AdjustmentDate,
		write.QuantityDelta, write.Reason, actorID).Scan(&id); err != nil {
		return StockAdjustment{}, err
	}
	return loadStockAdjustment(ctx, tx, companyID, id, false)
}

func scanStockAdjustment(row rowScanner) (StockAdjustment, error) {
	var adjustment StockAdjustment
	var date pgtype.Date
	var approvedBy pgtype.Text
	var approvedAt pgtype.Timestamptz
	if err := row.Scan(
		&adjustment.ID, &adjustment.ProductID, &adjustment.ProductSKU, &adjustment.ProductName,
		&adjustment.LocationID, &adjustment.LocationName, &date, &adjustment.QuantityDelta,
		&adjustment.Reason, &adjustment.Status, &adjustment.CreatedBy, &approvedBy,
		&approvedAt, &adjustment.CreatedAt,
	); err != nil {
		return StockAdjustment{}, fmt.Errorf("scan stock adjustment: %w", err)
	}
	adjustment.AdjustmentDate = date.Time.Format("2006-01-02")
	adjustment.ApprovedBy = nullableText(approvedBy)
	if approvedAt.Valid {
		adjustment.ApprovedAt = &approvedAt.Time
	}
	return adjustment, nil
}

func loadStockAdjustment(
	ctx context.Context,
	queryer interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	},
	companyID, adjustmentID string,
	forUpdate bool,
) (StockAdjustment, error) {
	query := `
		SELECT a.id::text, a.product_id::text, p.sku, p.name,
		       a.location_id::text, l.name, a.adjustment_date, a.quantity_delta,
		       a.reason, a.status, a.created_by::text, a.approved_by::text,
		       a.approved_at, a.created_at
		FROM stock_adjustments a
		JOIN products p ON p.company_id = a.company_id AND p.id = a.product_id
		JOIN inventory_locations l ON l.company_id = a.company_id AND l.id = a.location_id
		WHERE a.company_id = $1 AND a.id = $2
	`
	if forUpdate {
		query += " FOR UPDATE OF a"
	}
	adjustment, err := scanStockAdjustment(queryer.QueryRow(ctx, query, companyID, adjustmentID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StockAdjustment{}, ErrNotFound
		}
		return StockAdjustment{}, err
	}
	return adjustment, nil
}

func lockInventoryLocation(
	ctx context.Context,
	tx pgx.Tx,
	companyID, locationID string,
) (bool, error) {
	var active bool
	if err := tx.QueryRow(ctx, `
		SELECT is_active FROM inventory_locations
		WHERE company_id = $1 AND id = $2
		FOR UPDATE
	`, companyID, locationID).Scan(&active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, fmt.Errorf("lock inventory location: %w", err)
	}
	return active, nil
}

type timeDate = pgtype.Date

func loadProductionRun(
	ctx context.Context,
	queryer interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	},
	companyID, runID string,
	forUpdate bool,
) (ProductionRun, error) {
	query := `
		SELECT r.id::text, r.product_id::text, p.sku, p.name,
		       r.location_id::text, l.name, r.production_date,
		       r.quantity_produced, r.quantity_wasted, r.waste_reason,
		       r.batch_reference, r.responsible_person, r.notes, r.status,
		       r.created_by::text, r.approved_by::text, r.approved_at, r.created_at
		FROM production_runs r
		JOIN products p ON p.company_id = r.company_id AND p.id = r.product_id
		JOIN inventory_locations l ON l.company_id = r.company_id AND l.id = r.location_id
		WHERE r.company_id = $1 AND r.id = $2
	`
	if forUpdate {
		query += " FOR UPDATE OF r"
	}
	run, err := scanProductionRun(queryer.QueryRow(ctx, query, companyID, runID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProductionRun{}, ErrNotFound
		}
		return ProductionRun{}, err
	}
	return run, nil
}

func claimLocationWrite(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, requestHash string,
) (bool, Location, error) {
	var claimed int
	err := tx.QueryRow(ctx, `
		INSERT INTO inventory_location_idempotency (company_id, idempotency_key, request_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING 1
	`, companyID, key, requestHash).Scan(&claimed)
	if err == nil {
		return true, Location{}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, Location{}, fmt.Errorf("claim location idempotency key: %w", err)
	}
	var existingHash, locationID string
	if err := tx.QueryRow(ctx, `
		SELECT request_hash, COALESCE(location_id::text, '')
		FROM inventory_location_idempotency
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key).Scan(&existingHash, &locationID); err != nil {
		return false, Location{}, fmt.Errorf("read location idempotency key: %w", err)
	}
	if existingHash != requestHash || locationID == "" {
		return false, Location{}, ErrIdempotency
	}
	var location Location
	if err := tx.QueryRow(ctx, `
		SELECT id::text, name, is_active FROM inventory_locations WHERE company_id = $1 AND id = $2
	`, companyID, locationID).Scan(&location.ID, &location.Name, &location.IsActive); err != nil {
		return false, Location{}, fmt.Errorf("read idempotent location: %w", err)
	}
	return false, location, nil
}

func claimProductionWrite(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, requestHash string,
) (bool, ProductionRun, error) {
	var claimed int
	err := tx.QueryRow(ctx, `
		INSERT INTO production_write_idempotency (company_id, idempotency_key, request_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING 1
	`, companyID, key, requestHash).Scan(&claimed)
	if err == nil {
		return true, ProductionRun{}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, ProductionRun{}, fmt.Errorf("claim production idempotency key: %w", err)
	}
	var existingHash, runID string
	if err := tx.QueryRow(ctx, `
		SELECT request_hash, COALESCE(production_run_id::text, '')
		FROM production_write_idempotency
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key).Scan(&existingHash, &runID); err != nil {
		return false, ProductionRun{}, fmt.Errorf("read production idempotency key: %w", err)
	}
	if existingHash != requestHash || runID == "" {
		return false, ProductionRun{}, ErrIdempotency
	}
	run, err := loadProductionRun(ctx, tx, companyID, runID, false)
	return false, run, err
}

func claimStockAdjustmentWrite(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, requestHash string,
) (bool, StockAdjustment, error) {
	var claimed int
	err := tx.QueryRow(ctx, `
		INSERT INTO stock_adjustment_write_idempotency (
			company_id, idempotency_key, request_hash
		)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING 1
	`, companyID, key, requestHash).Scan(&claimed)
	if err == nil {
		return true, StockAdjustment{}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, StockAdjustment{}, fmt.Errorf("claim stock adjustment idempotency key: %w", err)
	}
	var existingHash, adjustmentID string
	if err := tx.QueryRow(ctx, `
		SELECT request_hash, COALESCE(adjustment_id::text, '')
		FROM stock_adjustment_write_idempotency
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key).Scan(&existingHash, &adjustmentID); err != nil {
		return false, StockAdjustment{}, fmt.Errorf("read stock adjustment idempotency key: %w", err)
	}
	if existingHash != requestHash || adjustmentID == "" {
		return false, StockAdjustment{}, ErrIdempotency
	}
	adjustment, err := loadStockAdjustment(ctx, tx, companyID, adjustmentID, false)
	return false, adjustment, err
}

func saveStockAdjustmentWriteResult(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, adjustmentID string,
) error {
	if _, err := tx.Exec(ctx, `
		UPDATE stock_adjustment_write_idempotency SET adjustment_id = $3
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key, adjustmentID); err != nil {
		return fmt.Errorf("save stock adjustment idempotency result: %w", err)
	}
	return nil
}

func saveProductionWriteResult(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, runID string,
) error {
	if _, err := tx.Exec(ctx, `
		UPDATE production_write_idempotency SET production_run_id = $3
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key, runID); err != nil {
		return fmt.Errorf("save production idempotency result: %w", err)
	}
	return nil
}

func auditInventory(
	ctx context.Context,
	tx pgx.Tx,
	companyID, actorID, requestID, action, entityType, entityID string,
	before, after any,
) error {
	var beforeJSON, afterJSON any
	if before != nil {
		data, err := json.Marshal(before)
		if err != nil {
			return fmt.Errorf("encode previous inventory values: %w", err)
		}
		beforeJSON = string(data)
	}
	data, err := json.Marshal(after)
	if err != nil {
		return fmt.Errorf("encode inventory values: %w", err)
	}
	afterJSON = string(data)
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, entity_id, request_id,
			before_values, after_values
		)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7::jsonb, $8::jsonb)
	`, companyID, actorID, action, entityType, entityID, requestID, beforeJSON, afterJSON); err != nil {
		return fmt.Errorf("audit inventory mutation: %w", err)
	}
	return nil
}

func nullableText(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func nullableUUID(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func escapeSearch(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func mapDatabaseError(err error) error {
	var databaseError *pgconn.PgError
	if errors.As(err, &databaseError) {
		if databaseError.Code == "23505" && databaseError.ConstraintName == "inventory_locations_company_name_unique" {
			return ErrLocationConflict
		}
	}
	return fmt.Errorf("write inventory record: %w", err)
}

func rollback(ctx context.Context, tx pgx.Tx) {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		slog.Warn("inventory transaction rollback failed", "error", err)
	}
}
