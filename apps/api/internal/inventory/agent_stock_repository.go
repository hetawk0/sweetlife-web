package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (repo *Repository) CountActiveAgentMembers(
	ctx context.Context,
	companyID, search string,
) (int, error) {
	var count int
	err := repo.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.company_id = $1 AND m.role = 'agent' AND m.status = 'active'
		  AND u.is_active
		  AND ($2::text = '' OR u.full_name ILIKE '%' || $2 || '%' ESCAPE '\')
	`, companyID, escapeSearch(search)).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count active agent members: %w", err)
	}
	return count, nil
}

func (repo *Repository) ListActiveAgentMembers(
	ctx context.Context,
	companyID string,
	cursor *agentStockAgentCursor,
	search string,
	limit int,
) ([]AgentStockAgent, error) {
	var cursorName, cursorID any
	if cursor != nil {
		cursorName, cursorID = cursor.FullName, cursor.UserID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT m.user_id::text, u.full_name
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.company_id = $1 AND m.role = 'agent' AND m.status = 'active'
		  AND u.is_active
		  AND ($2::text = '' OR u.full_name ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND ($3::text IS NULL OR (u.full_name, m.user_id::text) > ($3, $4))
		ORDER BY u.full_name, m.user_id::text
		LIMIT $5
	`, companyID, escapeSearch(search), cursorName, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list active agent members: %w", err)
	}
	defer rows.Close()
	items := make([]AgentStockAgent, 0, limit)
	for rows.Next() {
		var item AgentStockAgent
		if err := rows.Scan(&item.UserID, &item.FullName); err != nil {
			return nil, fmt.Errorf("scan active agent member: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read active agent members: %w", err)
	}
	return items, nil
}

func (repo *Repository) CountAgentStockIssues(
	ctx context.Context,
	companyID, agentUserID, locationID, search, status string,
) (int, error) {
	var count int
	err := repo.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM agent_stock_issues i
		JOIN users u ON u.id = i.agent_user_id
		WHERE i.company_id = $1
		  AND ($2::uuid IS NULL OR i.agent_user_id = $2)
		  AND ($3::uuid IS NULL OR i.location_id = $3)
		  AND ($4::text = '' OR u.full_name ILIKE '%' || $4 || '%' ESCAPE '\'
		       OR EXISTS (
		           SELECT 1
		           FROM agent_stock_issue_lines il
		           JOIN products p ON p.company_id = il.company_id AND p.id = il.product_id
		           WHERE il.company_id = i.company_id AND il.issue_id = i.id
		             AND (p.sku ILIKE '%' || $4 || '%' ESCAPE '\'
		                  OR p.name ILIKE '%' || $4 || '%' ESCAPE '\')
		       ))
		  AND ($5::text = 'all' OR i.status = $5)
	`, companyID, nullableUUID(agentUserID), nullableUUID(locationID), escapeSearch(search), status).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count agent stock issues: %w", err)
	}
	return count, nil
}

func (repo *Repository) ListAgentStockIssues(
	ctx context.Context,
	companyID string,
	cursor *agentStockIssueCursor,
	agentUserID, locationID, search, status string,
	limit int,
) ([]AgentStockIssue, error) {
	var cursorDate, cursorID any
	if cursor != nil {
		cursorDate, cursorID = cursor.Date, cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT i.id::text, i.agent_user_id::text, u.full_name,
		       i.location_id::text, l.name, i.issue_date, i.status,
		       count(il.product_id)::int,
		       COALESCE(sum(il.issued_quantity), 0)::bigint,
		       COALESCE(sum(COALESCE(il.received_quantity, 0)), 0)::bigint,
		       i.issued_by::text, i.received_by::text, i.received_at,
		       i.receipt_variance_reason, i.created_at
		FROM agent_stock_issues i
		JOIN users u ON u.id = i.agent_user_id
		JOIN inventory_locations l ON l.company_id = i.company_id AND l.id = i.location_id
		LEFT JOIN agent_stock_issue_lines il
		  ON il.company_id = i.company_id AND il.issue_id = i.id
		WHERE i.company_id = $1
		  AND ($2::uuid IS NULL OR i.agent_user_id = $2)
		  AND ($3::uuid IS NULL OR i.location_id = $3)
		  AND ($4::text = '' OR u.full_name ILIKE '%' || $4 || '%' ESCAPE '\'
		       OR EXISTS (
		           SELECT 1
		           FROM agent_stock_issue_lines search_line
		           JOIN products p
		             ON p.company_id = search_line.company_id AND p.id = search_line.product_id
		           WHERE search_line.company_id = i.company_id AND search_line.issue_id = i.id
		             AND (p.sku ILIKE '%' || $4 || '%' ESCAPE '\'
		                  OR p.name ILIKE '%' || $4 || '%' ESCAPE '\')
		       ))
		  AND ($5::text = 'all' OR i.status = $5)
		  AND ($6::date IS NULL OR (i.issue_date, i.id::text) < ($6, $7))
		GROUP BY i.id, u.full_name, l.name
		ORDER BY i.issue_date DESC, i.id DESC
		LIMIT $8
	`, companyID, nullableUUID(agentUserID), nullableUUID(locationID),
		escapeSearch(search), status, cursorDate, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list agent stock issues: %w", err)
	}
	defer rows.Close()
	items := make([]AgentStockIssue, 0, limit)
	for rows.Next() {
		item, err := scanAgentStockIssue(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read agent stock issues: %w", err)
	}
	return items, nil
}

func (repo *Repository) GetAgentStockIssue(
	ctx context.Context,
	companyID, issueID string,
) (AgentStockIssue, error) {
	return loadAgentStockIssue(ctx, repo.pool, companyID, issueID, true)
}

func (repo *Repository) CreateAgentStockIssue(
	ctx context.Context,
	companyID, actorID, key, requestID, requestHash string,
	write agentStockIssueWrite,
) (AgentStockIssue, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return AgentStockIssue{}, fmt.Errorf("begin agent stock issue: %w", err)
	}
	defer rollback(ctx, tx)
	claimed, previous, err := claimAgentStockIssueWrite(ctx, tx, companyID, key, requestHash)
	if err != nil {
		return AgentStockIssue{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return AgentStockIssue{}, fmt.Errorf("commit idempotent agent stock issue read: %w", err)
		}
		return previous, nil
	}
	var agentRole, membershipStatus string
	var userActive bool
	if err := tx.QueryRow(ctx, `
		SELECT m.role::text, m.status::text, u.is_active
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.company_id = $1 AND m.user_id = $2
		FOR SHARE OF m, u
	`, companyID, write.AgentUserID).Scan(&agentRole, &membershipStatus, &userActive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AgentStockIssue{}, ErrNotFound
		}
		return AgentStockIssue{}, fmt.Errorf("verify agent membership: %w", err)
	}
	if agentRole != "agent" || membershipStatus != "active" || !userActive {
		return AgentStockIssue{}, ErrNotFound
	}
	locationActive, err := lockInventoryLocation(ctx, tx, companyID, write.LocationID)
	if err != nil {
		return AgentStockIssue{}, err
	}
	if !locationActive {
		return AgentStockIssue{}, ErrConflict
	}
	for _, line := range write.Lines {
		var productActive bool
		if err := tx.QueryRow(ctx, `
			SELECT is_active FROM products
			WHERE company_id = $1 AND id = $2
			FOR SHARE
		`, companyID, line.ProductID).Scan(&productActive); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return AgentStockIssue{}, ErrNotFound
			}
			return AgentStockIssue{}, fmt.Errorf("verify agent issue product: %w", err)
		}
		if !productActive {
			return AgentStockIssue{}, ErrConflict
		}
		var onHand int64
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(sum(quantity_delta), 0)::bigint
			FROM inventory_movements
			WHERE company_id = $1 AND location_id = $2 AND product_id = $3
		`, companyID, write.LocationID, line.ProductID).Scan(&onHand); err != nil {
			return AgentStockIssue{}, fmt.Errorf("read warehouse stock for agent issue: %w", err)
		}
		if onHand < line.IssuedQuantity {
			return AgentStockIssue{}, ErrInsufficientStock
		}
	}
	var issueID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO agent_stock_issues (
			company_id, agent_user_id, location_id, issue_date, issued_by
		)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text
	`, companyID, write.AgentUserID, write.LocationID, write.IssueDate, actorID).Scan(&issueID); err != nil {
		return AgentStockIssue{}, mapDatabaseError(err)
	}
	for _, line := range write.Lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO agent_stock_issue_lines (
				company_id, issue_id, product_id, issued_quantity
			)
			VALUES ($1, $2, $3, $4)
		`, companyID, issueID, line.ProductID, line.IssuedQuantity); err != nil {
			return AgentStockIssue{}, mapDatabaseError(err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_movements (
				company_id, location_id, product_id, source_type, source_id,
				movement_type, quantity_delta, occurred_on, created_by
			)
			VALUES ($1, $2, $3, 'agent_issue', $4, 'agent_issue', $5, $6, $7)
		`, companyID, write.LocationID, line.ProductID, issueID,
			-line.IssuedQuantity, write.IssueDate, actorID); err != nil {
			return AgentStockIssue{}, fmt.Errorf("record warehouse issue movement: %w", err)
		}
	}
	issue, err := loadAgentStockIssue(ctx, tx, companyID, issueID, true)
	if err != nil {
		return AgentStockIssue{}, err
	}
	if err := saveAgentStockIssueWriteResult(ctx, tx, companyID, key, issueID); err != nil {
		return AgentStockIssue{}, err
	}
	if err := auditInventory(ctx, tx, companyID, actorID, requestID,
		"agent_stock_issue.created", "agent_stock_issue", issueID, nil, issue); err != nil {
		return AgentStockIssue{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AgentStockIssue{}, mapDatabaseError(err)
	}
	issue.Created = true
	return issue, nil
}

func (repo *Repository) ConfirmAgentStockReceipt(
	ctx context.Context,
	companyID, actorID, agentUserID, issueID, key, requestID, requestHash string,
	write agentStockReceiptWrite,
) (AgentStockIssue, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return AgentStockIssue{}, fmt.Errorf("begin agent stock receipt: %w", err)
	}
	defer rollback(ctx, tx)
	claimed, previous, err := claimAgentStockIssueWrite(ctx, tx, companyID, key, requestHash)
	if err != nil {
		return AgentStockIssue{}, err
	}
	if !claimed {
		if previous.AgentUserID != agentUserID {
			return AgentStockIssue{}, ErrNotFound
		}
		if err := tx.Commit(ctx); err != nil {
			return AgentStockIssue{}, fmt.Errorf("commit idempotent agent receipt read: %w", err)
		}
		return previous, nil
	}
	var issueAgentID, issueStatus string
	if err := tx.QueryRow(ctx, `
		SELECT agent_user_id::text, status
		FROM agent_stock_issues
		WHERE company_id = $1 AND id = $2
		FOR UPDATE
	`, companyID, issueID).Scan(&issueAgentID, &issueStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AgentStockIssue{}, ErrNotFound
		}
		return AgentStockIssue{}, fmt.Errorf("lock agent stock issue: %w", err)
	}
	if issueAgentID != agentUserID {
		return AgentStockIssue{}, ErrNotFound
	}
	if issueStatus != "awaiting_receipt" {
		return AgentStockIssue{}, ErrConflict
	}
	before, err := loadAgentStockIssue(ctx, tx, companyID, issueID, true)
	if err != nil {
		return AgentStockIssue{}, err
	}
	issuedByProduct := make(map[string]int64, len(before.Lines))
	for _, line := range before.Lines {
		issuedByProduct[line.ProductID] = line.IssuedQuantity
	}
	receivedByProduct := make(map[string]int64, len(write.Lines))
	for _, line := range write.Lines {
		issuedQuantity, exists := issuedByProduct[line.ProductID]
		if !exists || line.ReceivedQuantity > issuedQuantity {
			return AgentStockIssue{}, ErrInvalidRequest
		}
		receivedByProduct[line.ProductID] = line.ReceivedQuantity
	}
	if len(receivedByProduct) != len(issuedByProduct) {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	var variance bool
	for productID, issuedQuantity := range issuedByProduct {
		if receivedByProduct[productID] != issuedQuantity {
			variance = true
			break
		}
	}
	if variance && write.VarianceReason == nil || !variance && write.VarianceReason != nil {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	for productID, receivedQuantity := range receivedByProduct {
		if _, err := tx.Exec(ctx, `
			UPDATE agent_stock_issue_lines
			SET received_quantity = $4
			WHERE company_id = $1 AND issue_id = $2 AND product_id = $3
		`, companyID, issueID, productID, receivedQuantity); err != nil {
			return AgentStockIssue{}, fmt.Errorf("save agent stock receipt quantity: %w", err)
		}
		if receivedQuantity == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO agent_stock_movements (
				company_id, agent_user_id, product_id, source_type, source_id,
				movement_type, quantity_delta, occurred_on, created_by
			)
			VALUES ($1, $2, $3, 'issue_receipt', $4, 'receipt', $5, $6, $7)
		`, companyID, agentUserID, productID, issueID,
			receivedQuantity, before.IssueDate, actorID); err != nil {
			return AgentStockIssue{}, fmt.Errorf("post agent receipt movement: %w", err)
		}
	}
	status := "received"
	if variance {
		status = "received_variance"
	}
	if _, err := tx.Exec(ctx, `
		UPDATE agent_stock_issues
		SET status = $3, received_by = $4, received_at = now(), receipt_variance_reason = $5
		WHERE company_id = $1 AND id = $2
	`, companyID, issueID, status, actorID, write.VarianceReason); err != nil {
		return AgentStockIssue{}, fmt.Errorf("confirm agent stock receipt: %w", err)
	}
	after, err := loadAgentStockIssue(ctx, tx, companyID, issueID, true)
	if err != nil {
		return AgentStockIssue{}, err
	}
	if err := saveAgentStockIssueWriteResult(ctx, tx, companyID, key, issueID); err != nil {
		return AgentStockIssue{}, err
	}
	if err := auditInventory(ctx, tx, companyID, actorID, requestID,
		"agent_stock_issue.receipt_confirmed", "agent_stock_issue", issueID, &before, after); err != nil {
		return AgentStockIssue{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AgentStockIssue{}, mapDatabaseError(err)
	}
	return after, nil
}

func (repo *Repository) CountAgentStockBalances(
	ctx context.Context,
	companyID, agentUserID, search, status string,
) (int, error) {
	var count int
	err := repo.pool.QueryRow(ctx, `
		SELECT count(*) FROM (
			SELECT p.id
			FROM agent_stock_movements m
			JOIN products p ON p.company_id = m.company_id AND p.id = m.product_id
			WHERE m.company_id = $1 AND m.agent_user_id = $2
			  AND ($3::text = '' OR p.sku ILIKE '%' || $3 || '%' ESCAPE '\'
			       OR p.name ILIKE '%' || $3 || '%' ESCAPE '\')
			  AND ($4::text = 'all' OR p.is_active = ($4::text = 'active'))
			GROUP BY p.id
		) balances
	`, companyID, agentUserID, escapeSearch(search), status).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count agent stock balances: %w", err)
	}
	return count, nil
}

func (repo *Repository) ListAgentStockBalances(
	ctx context.Context,
	companyID, agentUserID string,
	cursor *agentStockBalanceCursor,
	search, status string,
	limit int,
) ([]AgentStockBalance, error) {
	var cursorSKU, cursorID any
	if cursor != nil {
		cursorSKU, cursorID = cursor.SKU, cursor.ProductID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT m.agent_user_id::text, p.id::text, p.sku, p.name, p.unit,
		       COALESCE(sum(m.quantity_delta), 0)::bigint
		FROM products p
		JOIN agent_stock_movements m
		  ON m.company_id = p.company_id AND m.product_id = p.id AND m.agent_user_id = $2
		WHERE p.company_id = $1
		  AND ($3::text = '' OR p.sku ILIKE '%' || $3 || '%' ESCAPE '\'
		       OR p.name ILIKE '%' || $3 || '%' ESCAPE '\')
		  AND ($4::text = 'all' OR p.is_active = ($4::text = 'active'))
		  AND ($5::text IS NULL OR (p.sku, p.id::text) > ($5, $6))
		GROUP BY m.agent_user_id, p.id
		ORDER BY p.sku, p.id
		LIMIT $7
	`, companyID, agentUserID, escapeSearch(search), status, cursorSKU, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list agent stock balances: %w", err)
	}
	defer rows.Close()
	items := make([]AgentStockBalance, 0, limit)
	for rows.Next() {
		var item AgentStockBalance
		if err := rows.Scan(
			&item.AgentUserID, &item.ProductID, &item.ProductSKU,
			&item.ProductName, &item.Unit, &item.QuantityOnHand,
		); err != nil {
			return nil, fmt.Errorf("scan agent stock balance: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read agent stock balances: %w", err)
	}
	return items, nil
}

func claimAgentStockIssueWrite(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, requestHash string,
) (bool, AgentStockIssue, error) {
	var claimed int
	err := tx.QueryRow(ctx, `
		INSERT INTO agent_stock_issue_write_idempotency (
			company_id, idempotency_key, request_hash
		)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING 1
	`, companyID, key, requestHash).Scan(&claimed)
	if err == nil {
		return true, AgentStockIssue{}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, AgentStockIssue{}, fmt.Errorf("claim agent stock issue idempotency key: %w", err)
	}
	var existingHash, issueID string
	if err := tx.QueryRow(ctx, `
		SELECT request_hash, COALESCE(issue_id::text, '')
		FROM agent_stock_issue_write_idempotency
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key).Scan(&existingHash, &issueID); err != nil {
		return false, AgentStockIssue{}, fmt.Errorf("read agent stock issue idempotency key: %w", err)
	}
	if existingHash != requestHash || issueID == "" {
		return false, AgentStockIssue{}, ErrIdempotency
	}
	issue, err := loadAgentStockIssue(ctx, tx, companyID, issueID, true)
	return false, issue, err
}

func saveAgentStockIssueWriteResult(
	ctx context.Context,
	tx pgx.Tx,
	companyID, key, issueID string,
) error {
	if _, err := tx.Exec(ctx, `
		UPDATE agent_stock_issue_write_idempotency SET issue_id = $3
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, key, issueID); err != nil {
		return fmt.Errorf("save agent stock issue idempotency result: %w", err)
	}
	return nil
}

func loadAgentStockIssue(
	ctx context.Context,
	queryer interface {
		QueryRow(context.Context, string, ...any) pgx.Row
		Query(context.Context, string, ...any) (pgx.Rows, error)
	},
	companyID, issueID string,
	includeLines bool,
) (AgentStockIssue, error) {
	issue, err := scanAgentStockIssue(queryer.QueryRow(ctx, `
		SELECT i.id::text, i.agent_user_id::text, u.full_name,
		       i.location_id::text, l.name, i.issue_date, i.status,
		       count(il.product_id)::int,
		       COALESCE(sum(il.issued_quantity), 0)::bigint,
		       COALESCE(sum(COALESCE(il.received_quantity, 0)), 0)::bigint,
		       i.issued_by::text, i.received_by::text, i.received_at,
		       i.receipt_variance_reason, i.created_at
		FROM agent_stock_issues i
		JOIN users u ON u.id = i.agent_user_id
		JOIN inventory_locations l ON l.company_id = i.company_id AND l.id = i.location_id
		LEFT JOIN agent_stock_issue_lines il
		  ON il.company_id = i.company_id AND il.issue_id = i.id
		WHERE i.company_id = $1 AND i.id = $2
		GROUP BY i.id, u.full_name, l.name
	`, companyID, issueID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AgentStockIssue{}, ErrNotFound
		}
		return AgentStockIssue{}, err
	}
	if !includeLines {
		return issue, nil
	}
	rows, err := queryer.Query(ctx, `
		SELECT il.product_id::text, p.sku, p.name, p.unit,
		       il.issued_quantity, il.received_quantity
		FROM agent_stock_issue_lines il
		JOIN products p ON p.company_id = il.company_id AND p.id = il.product_id
		WHERE il.company_id = $1 AND il.issue_id = $2
		ORDER BY p.sku, p.id
	`, companyID, issueID)
	if err != nil {
		return AgentStockIssue{}, fmt.Errorf("list agent stock issue lines: %w", err)
	}
	defer rows.Close()
	issue.Lines = make([]AgentStockIssueLine, 0, issue.LineCount)
	for rows.Next() {
		var line AgentStockIssueLine
		var received pgtype.Int8
		if err := rows.Scan(
			&line.ProductID, &line.ProductSKU, &line.ProductName, &line.Unit,
			&line.IssuedQuantity, &received,
		); err != nil {
			return AgentStockIssue{}, fmt.Errorf("scan agent stock issue line: %w", err)
		}
		if received.Valid {
			line.ReceivedQuantity = &received.Int64
		}
		issue.Lines = append(issue.Lines, line)
	}
	if err := rows.Err(); err != nil {
		return AgentStockIssue{}, fmt.Errorf("read agent stock issue lines: %w", err)
	}
	return issue, nil
}

func scanAgentStockIssue(row rowScanner) (AgentStockIssue, error) {
	var issue AgentStockIssue
	var issueDate pgtype.Date
	var receivedBy, varianceReason pgtype.Text
	var receivedAt pgtype.Timestamptz
	if err := row.Scan(
		&issue.ID, &issue.AgentUserID, &issue.AgentName,
		&issue.LocationID, &issue.LocationName, &issueDate, &issue.Status,
		&issue.LineCount, &issue.TotalIssuedQuantity, &issue.TotalReceivedQuantity,
		&issue.IssuedBy, &receivedBy, &receivedAt, &varianceReason, &issue.CreatedAt,
	); err != nil {
		return AgentStockIssue{}, fmt.Errorf("scan agent stock issue: %w", err)
	}
	issue.IssueDate = issueDate.Time.Format("2006-01-02")
	issue.ReceivedBy = nullableText(receivedBy)
	issue.ReceiptVarianceReason = nullableText(varianceReason)
	if receivedAt.Valid {
		issue.ReceivedAt = &receivedAt.Time
	}
	return issue, nil
}
