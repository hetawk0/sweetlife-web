package inventory

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/products"
	"github.com/hetawk0/sweetlife-web/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresProductionApprovalUpdatesStockAtomically(t *testing.T) {
	ctx, pool := openInventoryTestDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create inventory repository: %v", err)
	}
	service, err := NewService(repository)
	if err != nil {
		t.Fatalf("create inventory service: %v", err)
	}
	companyID, actorID := ensureInventoryTestCompany(t, ctx, pool)
	productRepository, err := products.NewRepository(pool)
	if err != nil {
		t.Fatalf("create product repository: %v", err)
	}
	productService, err := products.NewService(productRepository)
	if err != nil {
		t.Fatalf("create product service: %v", err)
	}
	sku := "INV-" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:12])
	product, err := productService.Create(ctx, companyID, actorID, "product-"+uuid.NewString(), "",
		products.ProductInput{SKU: sku, Name: "Integration water", PackageSize: "500 ml", Unit: "bottle"})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}

	locationKey := "location-" + uuid.NewString()
	location, err := service.CreateLocation(ctx, companyID, actorID, locationKey, "",
		LocationInput{Name: "Main warehouse"})
	if err != nil || !location.Created {
		t.Fatalf("create inventory location = %#v, error %v", location, err)
	}
	locationRetry, err := service.CreateLocation(
		ctx, companyID, actorID, locationKey, "", LocationInput{Name: "Main warehouse"},
	)
	if err != nil || locationRetry.ID != location.ID || locationRetry.Created {
		t.Fatalf("idempotent location creation = %#v, error %v", locationRetry, err)
	}
	if _, err := service.CreateLocation(
		ctx, companyID, actorID, "location-second-"+uuid.NewString(), "", LocationInput{Name: "Second warehouse"},
	); err != nil {
		t.Fatalf("create second inventory location: %v", err)
	}
	if _, err := service.CreateLocation(ctx, companyID, actorID, "location-replay-key", "",
		LocationInput{Name: "main warehouse"}); !errors.Is(err, ErrLocationConflict) {
		t.Fatalf("case-insensitive location conflict = %v", err)
	}
	locationPage, err := service.ListLocations(ctx, companyID, LocationQuery{
		Page: httpapi.PageQuery{Limit: 50}, Status: "active",
	})
	if err != nil || locationPage.TotalCount != 2 || len(locationPage.Items) != 2 {
		t.Fatalf("list inventory locations = %#v, error %v", locationPage, err)
	}

	createKey := "production-" + uuid.NewString()
	draft, err := service.CreateProductionRun(ctx, companyID, actorID, createKey, "inventory-test",
		ProductionInput{
			ProductID: product.ID, LocationID: location.ID, ProductionDate: time.Now().Format("2006-01-02"),
			QuantityProduced: 12, QuantityWasted: 2, WasteReason: "Damaged during sealing",
			BatchReference: "SHIFT-A-001", ResponsiblePerson: "Shift lead",
		})
	if err != nil || draft.Status != "draft" || !draft.Created {
		t.Fatalf("create production draft = %#v, error %v", draft, err)
	}
	replayedDraft, err := service.CreateProductionRun(ctx, companyID, actorID, createKey, "inventory-test",
		ProductionInput{
			ProductID: product.ID, LocationID: location.ID, ProductionDate: draft.ProductionDate,
			QuantityProduced: 12, QuantityWasted: 2, WasteReason: "Damaged during sealing",
			BatchReference: "SHIFT-A-001", ResponsiblePerson: "Shift lead",
		})
	if err != nil || replayedDraft.ID != draft.ID || replayedDraft.Created {
		t.Fatalf("idempotent production creation = %#v, error %v", replayedDraft, err)
	}
	secondDraft, err := service.CreateProductionRun(
		ctx, companyID, actorID, "production-second-"+uuid.NewString(), "", ProductionInput{
			ProductID: product.ID, LocationID: location.ID, ProductionDate: draft.ProductionDate,
			QuantityProduced: 5, ResponsiblePerson: "Second shift",
		},
	)
	if err != nil {
		t.Fatalf("create second production draft: %v", err)
	}
	firstDraftPage, err := service.ListProductionRuns(ctx, companyID, ProductionQuery{
		Page: httpapi.PageQuery{Limit: 1}, LocationID: location.ID, Search: sku, Status: "draft",
	})
	if err != nil || firstDraftPage.TotalCount != 2 || len(firstDraftPage.Items) != 1 ||
		firstDraftPage.Page.NextCursor == nil {
		t.Fatalf("first production page = %#v, error %v", firstDraftPage, err)
	}
	secondDraftPage, err := service.ListProductionRuns(ctx, companyID, ProductionQuery{
		Page:       httpapi.PageQuery{Limit: 1, Cursor: *firstDraftPage.Page.NextCursor},
		LocationID: location.ID, Search: sku, Status: "draft",
	})
	if err != nil || len(secondDraftPage.Items) != 1 ||
		secondDraftPage.Items[0].ID == firstDraftPage.Items[0].ID ||
		secondDraftPage.Items[0].ID != draft.ID && secondDraftPage.Items[0].ID != secondDraft.ID ||
		secondDraftPage.Page.NextCursor != nil {
		t.Fatalf("second production page = %#v, error %v", secondDraftPage, err)
	}
	beforeApproval, err := service.ListBalances(ctx, companyID, BalanceQuery{
		Page: httpapi.PageQuery{Limit: 50}, LocationID: location.ID, Status: "all",
	})
	if err != nil || len(beforeApproval.Items) != 1 || beforeApproval.Items[0].QuantityOnHand != 0 {
		t.Fatalf("stock before approval = %#v, error %v", beforeApproval, err)
	}

	approvalKey := "approval-" + uuid.NewString()
	approved, err := service.ApproveProductionRun(ctx, companyID, actorID, draft.ID, approvalKey, "inventory-test")
	if err != nil || approved.Status != "approved" || approved.ApprovedBy == nil {
		t.Fatalf("approve production = %#v, error %v", approved, err)
	}
	approvedRetry, err := service.ApproveProductionRun(ctx, companyID, actorID, draft.ID, approvalKey, "inventory-test")
	if err != nil || approvedRetry.Status != "approved" || approvedRetry.ID != draft.ID {
		t.Fatalf("idempotent production approval = %#v, error %v", approvedRetry, err)
	}
	if _, err := service.ApproveProductionRun(
		ctx, companyID, actorID, draft.ID, "approval-second-"+uuid.NewString(), "",
	); !errors.Is(err, ErrConflict) {
		t.Fatalf("second production approval error = %v", err)
	}
	approvedPage, err := service.ListProductionRuns(ctx, companyID, ProductionQuery{
		Page: httpapi.PageQuery{Limit: 50}, LocationID: location.ID, Search: sku, Status: "approved",
	})
	if err != nil || approvedPage.TotalCount != 1 || len(approvedPage.Items) != 1 ||
		approvedPage.Items[0].ID != draft.ID {
		t.Fatalf("approved production page = %#v, error %v", approvedPage, err)
	}

	balances, err := service.ListBalances(ctx, companyID, BalanceQuery{
		Page: httpapi.PageQuery{Limit: 50}, LocationID: location.ID, Status: "all",
	})
	if err != nil || len(balances.Items) != 1 || balances.Items[0].QuantityOnHand != 10 {
		t.Fatalf("stock after approval = %#v, error %v", balances, err)
	}
	var movementCount, auditCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM inventory_movements
		WHERE company_id = $1 AND source_id = $2
	`, companyID, draft.ID).Scan(&movementCount); err != nil {
		t.Fatalf("count production movements: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM audit_log
		WHERE company_id = $1 AND entity_type = 'production_run' AND entity_id = $2
	`, companyID, draft.ID).Scan(&auditCount); err != nil {
		t.Fatalf("count production audit records: %v", err)
	}
	if movementCount != 2 || auditCount != 2 {
		t.Fatalf("production movement/audit counts = %d/%d, want 2/2", movementCount, auditCount)
	}

	adjustmentDate := time.Now().Format("2006-01-02")
	firstAdjustment, err := service.CreateStockAdjustment(ctx, companyID, actorID,
		"adjustment-"+uuid.NewString(), "inventory-test",
		StockAdjustmentInput{
			ProductID: product.ID, LocationID: location.ID, AdjustmentDate: adjustmentDate,
			QuantityDelta: -3, Reason: "Physical count variance",
		})
	if err != nil || firstAdjustment.Status != "draft" || !firstAdjustment.Created {
		t.Fatalf("create adjustment draft = %#v, error %v", firstAdjustment, err)
	}
	adjustmentIDs := []string{firstAdjustment.ID}
	adjustmentRetryKey := "adjustment-retry-" + uuid.NewString()
	retryInput := StockAdjustmentInput{
		ProductID: product.ID, LocationID: location.ID, AdjustmentDate: adjustmentDate,
		QuantityDelta: 1, Reason: "Delivery count variance",
	}
	retryDraft, err := service.CreateStockAdjustment(
		ctx, companyID, actorID, adjustmentRetryKey, "inventory-test", retryInput,
	)
	if err != nil {
		t.Fatalf("create second adjustment draft: %v", err)
	}
	adjustmentIDs = append(adjustmentIDs, retryDraft.ID)
	replayedAdjustment, err := service.CreateStockAdjustment(
		ctx, companyID, actorID, adjustmentRetryKey, "inventory-test", retryInput,
	)
	if err != nil || replayedAdjustment.ID != retryDraft.ID || replayedAdjustment.Created {
		t.Fatalf("idempotent stock adjustment creation = %#v, error %v", replayedAdjustment, err)
	}
	mismatchedRetry := retryInput
	mismatchedRetry.QuantityDelta++
	if _, err := service.CreateStockAdjustment(
		ctx, companyID, actorID, adjustmentRetryKey, "inventory-test", mismatchedRetry,
	); !errors.Is(err, ErrIdempotency) {
		t.Fatalf("mismatched stock adjustment idempotency key error = %v", err)
	}
	firstAdjustmentPage, err := service.ListStockAdjustments(ctx, companyID, StockAdjustmentQuery{
		Page: httpapi.PageQuery{Limit: 1}, LocationID: location.ID, Search: "variance", Status: "draft",
	})
	if err != nil || firstAdjustmentPage.TotalCount != 2 || len(firstAdjustmentPage.Items) != 1 ||
		firstAdjustmentPage.Page.NextCursor == nil {
		t.Fatalf("first adjustment page = %#v, error %v", firstAdjustmentPage, err)
	}
	secondAdjustmentPage, err := service.ListStockAdjustments(ctx, companyID, StockAdjustmentQuery{
		Page:       httpapi.PageQuery{Limit: 1, Cursor: *firstAdjustmentPage.Page.NextCursor},
		LocationID: location.ID, Search: "variance", Status: "draft",
	})
	if err != nil || len(secondAdjustmentPage.Items) != 1 ||
		secondAdjustmentPage.Items[0].ID == firstAdjustmentPage.Items[0].ID ||
		secondAdjustmentPage.Page.NextCursor != nil {
		t.Fatalf("second adjustment page = %#v, error %v", secondAdjustmentPage, err)
	}
	adjustmentApprovalKey := "adjustment-approval-" + uuid.NewString()
	approvedAdjustment, err := service.ApproveStockAdjustment(
		ctx, companyID, actorID, firstAdjustment.ID, adjustmentApprovalKey, "inventory-test",
	)
	if err != nil || approvedAdjustment.Status != "approved" || approvedAdjustment.ApprovedBy == nil {
		t.Fatalf("approve stock adjustment = %#v, error %v", approvedAdjustment, err)
	}
	replayedApproval, err := service.ApproveStockAdjustment(
		ctx, companyID, actorID, firstAdjustment.ID, adjustmentApprovalKey, "inventory-test",
	)
	if err != nil || replayedApproval.ID != firstAdjustment.ID || replayedApproval.Status != "approved" {
		t.Fatalf("idempotent stock adjustment approval = %#v, error %v", replayedApproval, err)
	}
	storedAdjustment, err := service.GetStockAdjustment(ctx, companyID, firstAdjustment.ID)
	if err != nil || storedAdjustment.Status != "approved" || storedAdjustment.ID != firstAdjustment.ID {
		t.Fatalf("get approved stock adjustment = %#v, error %v", storedAdjustment, err)
	}
	foreignAdjustment, err := service.GetStockAdjustment(ctx, uuid.NewString(), firstAdjustment.ID)
	if !errors.Is(err, ErrNotFound) || foreignAdjustment.ID != "" {
		t.Fatalf("cross-company stock adjustment read = %#v, error %v", foreignAdjustment, err)
	}
	adjustmentBalances, err := service.ListBalances(ctx, companyID, BalanceQuery{
		Page: httpapi.PageQuery{Limit: 50}, LocationID: location.ID, Status: "all",
	})
	if err != nil || len(adjustmentBalances.Items) != 1 || adjustmentBalances.Items[0].QuantityOnHand != 7 {
		t.Fatalf("stock after adjustment approval = %#v, error %v", adjustmentBalances, err)
	}

	concurrentDrafts := make([]StockAdjustment, 2)
	for index := range concurrentDrafts {
		concurrentDrafts[index], err = service.CreateStockAdjustment(
			ctx, companyID, actorID, "concurrent-adjustment-"+uuid.NewString(), "inventory-test",
			StockAdjustmentInput{
				ProductID: product.ID, LocationID: location.ID, AdjustmentDate: adjustmentDate,
				QuantityDelta: -5, Reason: "Concurrent count variance",
			},
		)
		if err != nil {
			t.Fatalf("create concurrent adjustment draft %d: %v", index, err)
		}
		adjustmentIDs = append(adjustmentIDs, concurrentDrafts[index].ID)
	}
	var approvals sync.WaitGroup
	approvalErrors := make(chan error, len(concurrentDrafts))
	for _, adjustment := range concurrentDrafts {
		approvals.Add(1)
		go func(adjustment StockAdjustment) {
			defer approvals.Done()
			_, approvalErr := service.ApproveStockAdjustment(
				ctx, companyID, actorID, adjustment.ID,
				"concurrent-approval-"+uuid.NewString(), "inventory-test",
			)
			approvalErrors <- approvalErr
		}(adjustment)
	}
	approvals.Wait()
	close(approvalErrors)
	var approvedCount, rejectedCount int
	for approvalErr := range approvalErrors {
		switch {
		case approvalErr == nil:
			approvedCount++
		case errors.Is(approvalErr, ErrInsufficientStock):
			rejectedCount++
		default:
			t.Fatalf("unexpected concurrent adjustment approval error: %v", approvalErr)
		}
	}
	if approvedCount != 1 || rejectedCount != 1 {
		t.Fatalf("concurrent approvals success/conflict = %d/%d, want 1/1", approvedCount, rejectedCount)
	}

	oversizedDraft, err := service.CreateStockAdjustment(
		ctx, companyID, actorID, "adjustment-negative-"+uuid.NewString(), "inventory-test",
		StockAdjustmentInput{
			ProductID: product.ID, LocationID: location.ID, AdjustmentDate: adjustmentDate,
			QuantityDelta: -100, Reason: "Unmatched stock count",
		},
	)
	if err != nil {
		t.Fatalf("create oversized negative adjustment draft: %v", err)
	}
	adjustmentIDs = append(adjustmentIDs, oversizedDraft.ID)
	if _, err := service.ApproveStockAdjustment(
		ctx, companyID, actorID, oversizedDraft.ID, "adjustment-reject-"+uuid.NewString(), "inventory-test",
	); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("approval that would make stock negative error = %v", err)
	}
	var adjustmentMovementCount, adjustmentAuditCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM inventory_movements
		WHERE company_id = $1 AND source_type = 'adjustment' AND source_id::text = ANY($2::text[])
	`, companyID, adjustmentIDs).Scan(&adjustmentMovementCount); err != nil {
		t.Fatalf("count adjustment stock movements: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM audit_log
		WHERE company_id = $1 AND entity_type = 'stock_adjustment' AND entity_id::text = ANY($2::text[])
	`, companyID, adjustmentIDs).Scan(&adjustmentAuditCount); err != nil {
		t.Fatalf("count adjustment audit records: %v", err)
	}
	finalBalances, err := service.ListBalances(ctx, companyID, BalanceQuery{
		Page: httpapi.PageQuery{Limit: 50}, LocationID: location.ID, Status: "all",
	})
	if err != nil || len(finalBalances.Items) != 1 || finalBalances.Items[0].QuantityOnHand != 2 {
		t.Fatalf("stock after serialized adjustments = %#v, error %v", finalBalances, err)
	}
	if adjustmentMovementCount != 2 || adjustmentAuditCount != 7 {
		t.Fatalf("adjustment movement/audit counts = %d/%d, want 2/7", adjustmentMovementCount, adjustmentAuditCount)
	}
}

func openInventoryTestDatabase(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	databaseURL := os.Getenv("SWEETLIFE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set SWEETLIFE_TEST_DATABASE_URL to an isolated local database")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal("integration test database URL is invalid")
	}
	if !isLoopbackHost(parsed.Hostname()) || !strings.HasSuffix(parsed.Path, "_test") {
		t.Fatal("inventory integration tests require a loopback *_test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("connect to isolated PostgreSQL inventory test database")
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatal("connect to isolated PostgreSQL inventory test database")
	}
	if _, err := db.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("apply schema to isolated inventory test database: %v", err)
	}
	return ctx, pool
}

func ensureInventoryTestCompany(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
) (string, string) {
	t.Helper()
	var companyID, actorID string
	err := pool.QueryRow(ctx, `
		SELECT water_company_id::text, configured_by::text
		FROM system_business_setup WHERE id = true
	`).Scan(&companyID, &actorID)
	if err == nil {
		return companyID, actorID
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("read inventory integration company: %v", err)
	}
	actorID = uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (
			id, full_name, email, password_hash, platform_role, email_verified_at
		)
		VALUES ($1, 'Inventory Integration Admin', $2, 'unused-test-hash', 'super_admin', now())
	`, actorID, "inventory-"+actorID+"@example.test"); err != nil {
		t.Fatalf("create inventory integration user: %v", err)
	}
	var groupID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO company_groups (name) VALUES ($1) RETURNING id::text
	`, "Inventory Integration "+actorID).Scan(&groupID); err != nil {
		t.Fatalf("create inventory integration group: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO companies (group_id, name, base_currency)
		VALUES ($1, 'Inventory Integration Mineral Water', 'USD')
		RETURNING id::text
	`, groupID).Scan(&companyID); err != nil {
		t.Fatalf("create inventory integration company: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role) VALUES ($1, $2, 'owner')
	`, companyID, actorID); err != nil {
		t.Fatalf("create inventory integration membership: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO system_business_setup (id, group_id, water_company_id, configured_by)
		VALUES (true, $1, $2, $3)
	`, groupID, companyID, actorID); err != nil {
		t.Fatalf("configure inventory integration company: %v", err)
	}
	return companyID, actorID
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func TestPostgresAgentStockIssueAndReceiptAreAtomicAndIdempotent(t *testing.T) {
	ctx, pool := openInventoryTestDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create inventory repository: %v", err)
	}
	service, err := NewAgentStockService(repository)
	if err != nil {
		t.Fatalf("create agent stock service: %v", err)
	}
	inventoryService, err := NewService(repository)
	if err != nil {
		t.Fatalf("create inventory service: %v", err)
	}
	companyID, actorID := ensureInventoryTestCompany(t, ctx, pool)
	productRepository, err := products.NewRepository(pool)
	if err != nil {
		t.Fatalf("create product repository: %v", err)
	}
	productService, err := products.NewService(productRepository)
	if err != nil {
		t.Fatalf("create product service: %v", err)
	}
	productIDs := make([]string, 2)
	for index := range productIDs {
		sku := "AGT-" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:12])
		product, err := productService.Create(ctx, companyID, actorID, "agent-product-"+uuid.NewString(), "",
			products.ProductInput{
				SKU: sku, Name: "Agent issue water " + sku, PackageSize: "500 ml", Unit: "bottle",
			})
		if err != nil {
			t.Fatalf("create agent issue product: %v", err)
		}
		productIDs[index] = product.ID
	}
	location, err := inventoryService.CreateLocation(ctx, companyID, actorID, "agent-location-"+uuid.NewString(), "",
		LocationInput{Name: "Agent issue warehouse " + uuid.NewString()})
	if err != nil {
		t.Fatalf("create agent issue location: %v", err)
	}
	for _, productID := range productIDs {
		sourceID := uuid.NewString()
		if _, err := pool.Exec(ctx, `
			INSERT INTO inventory_movements (
				company_id, location_id, product_id, source_type, source_id,
				movement_type, quantity_delta, occurred_on, created_by
			)
			VALUES ($1, $2, $3, 'production', $4, 'production_in', 20, current_date, $5)
		`, companyID, location.ID, productID, sourceID, actorID); err != nil {
			t.Fatalf("seed warehouse stock: %v", err)
		}
	}
	agentID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash, platform_role, email_verified_at)
		VALUES ($1, $2, $3, 'unused-test-hash', 'user', now())
	`, agentID, "Agent Stock "+agentID[:8], "agent-stock-"+agentID+"@example.test"); err != nil {
		t.Fatalf("create agent stock member: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role, status)
		VALUES ($1, $2, 'agent', 'active')
	`, companyID, agentID); err != nil {
		t.Fatalf("create agent membership: %v", err)
	}
	otherAgentID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash, platform_role, email_verified_at)
		VALUES ($1, $2, $3, 'unused-test-hash', 'user', now())
	`, otherAgentID, "Agent Stock Backup "+otherAgentID[:8], "agent-stock-backup-"+otherAgentID+"@example.test"); err != nil {
		t.Fatalf("create second agent stock member: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role, status)
		VALUES ($1, $2, 'agent', 'active')
	`, companyID, otherAgentID); err != nil {
		t.Fatalf("create second agent membership: %v", err)
	}
	agents, err := service.ListAgents(ctx, companyID, AgentStockAgentQuery{
		Page: httpapi.PageQuery{Limit: 1}, Search: "Agent Stock",
	})
	if err != nil || agents.TotalCount != 2 || len(agents.Items) != 1 || agents.Page.NextCursor == nil {
		t.Fatalf("list active agent = %#v, error %v", agents, err)
	}
	agentPageTwo, err := service.ListAgents(ctx, companyID, AgentStockAgentQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *agents.Page.NextCursor}, Search: "Agent Stock",
	})
	if err != nil || len(agentPageTwo.Items) != 1 || agentPageTwo.Items[0].UserID == agents.Items[0].UserID ||
		agentPageTwo.Page.NextCursor != nil {
		t.Fatalf("second active agent page = %#v, error %v", agentPageTwo, err)
	}
	input := AgentStockIssueInput{
		AgentUserID: agentID,
		LocationID:  location.ID,
		IssueDate:   time.Now().Format("2006-01-02"),
		Lines: []AgentStockIssueLineInput{
			{ProductID: productIDs[0], IssuedQuantity: 8},
			{ProductID: productIDs[1], IssuedQuantity: 5},
		},
	}
	issueKey := "agent-issue-" + uuid.NewString()
	issue, err := service.CreateIssue(ctx, companyID, actorID, issueKey, "agent-stock-integration", input)
	if err != nil || !issue.Created || issue.Status != "awaiting_receipt" || len(issue.Lines) != 2 {
		t.Fatalf("create agent issue = %#v, error %v", issue, err)
	}
	replayedIssue, err := service.CreateIssue(ctx, companyID, actorID, issueKey, "agent-stock-integration", input)
	if err != nil || replayedIssue.Created || replayedIssue.ID != issue.ID {
		t.Fatalf("replay agent issue = %#v, error %v", replayedIssue, err)
	}
	secondIssueInput := AgentStockIssueInput{
		AgentUserID: agentID,
		LocationID:  location.ID,
		IssueDate:   time.Now().AddDate(0, 0, -1).Format("2006-01-02"),
		Lines:       []AgentStockIssueLineInput{{ProductID: productIDs[0], IssuedQuantity: 2}},
	}
	secondIssue, err := service.CreateIssue(
		ctx, companyID, actorID, "agent-issue-"+uuid.NewString(), "agent-stock-integration", secondIssueInput,
	)
	if err != nil || secondIssue.ID == issue.ID {
		t.Fatalf("create second agent issue = %#v, error %v", secondIssue, err)
	}
	issuePage, err := service.ListIssues(ctx, companyID, AgentStockIssueQuery{
		Page: httpapi.PageQuery{Limit: 1}, AgentUserID: agentID, Status: "all",
	})
	if err != nil || issuePage.TotalCount != 2 || len(issuePage.Items) != 1 ||
		issuePage.Items[0].ID != issue.ID || issuePage.Page.NextCursor == nil {
		t.Fatalf("list agent issues = %#v, error %v", issuePage, err)
	}
	issuePageTwo, err := service.ListIssues(ctx, companyID, AgentStockIssueQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *issuePage.Page.NextCursor},
		AgentUserID: agentID, Status: "all",
	})
	if err != nil || len(issuePageTwo.Items) != 1 || issuePageTwo.Items[0].ID != secondIssue.ID ||
		issuePageTwo.Page.NextCursor != nil {
		t.Fatalf("second agent issue page = %#v, error %v", issuePageTwo, err)
	}
	beforeReceipt, err := service.ListBalances(ctx, companyID, agentID, AgentStockBalanceQuery{
		Page: httpapi.PageQuery{Limit: 10}, Status: "all",
	})
	if err != nil || beforeReceipt.TotalCount != 0 || len(beforeReceipt.Items) != 0 {
		t.Fatalf("agent stock before receipt = %#v, error %v", beforeReceipt, err)
	}
	receipt := AgentStockReceiptInput{
		Lines: []AgentStockReceiptLineInput{
			{ProductID: productIDs[0], ReceivedQuantity: 7},
			{ProductID: productIDs[1], ReceivedQuantity: 5},
		},
		VarianceReason: "One bottle was damaged during dispatch.",
	}
	receiptKey := "agent-receipt-" + uuid.NewString()
	withoutReason := receipt
	withoutReason.VarianceReason = ""
	if _, err := service.ConfirmReceipt(
		ctx, companyID, agentID, agentID, issue.ID, receiptKey, "agent-stock-integration", withoutReason,
	); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("confirm receipt without variance reason error = %v, want invalid request", err)
	}
	confirmed, err := service.ConfirmReceipt(
		ctx, companyID, agentID, agentID, issue.ID, receiptKey, "agent-stock-integration", receipt,
	)
	if err != nil || confirmed.Status != "received_variance" || confirmed.TotalReceivedQuantity != 12 {
		t.Fatalf("confirm agent receipt = %#v, error %v", confirmed, err)
	}
	replayedReceipt, err := service.ConfirmReceipt(
		ctx, companyID, agentID, agentID, issue.ID, receiptKey, "agent-stock-integration", receipt,
	)
	if err != nil || replayedReceipt.ID != issue.ID || replayedReceipt.Status != "received_variance" {
		t.Fatalf("replay agent receipt = %#v, error %v", replayedReceipt, err)
	}
	agentBalances, err := service.ListBalances(ctx, companyID, agentID, AgentStockBalanceQuery{
		Page: httpapi.PageQuery{Limit: 10}, Status: "all",
	})
	if err != nil || agentBalances.TotalCount != 2 || len(agentBalances.Items) != 2 {
		t.Fatalf("agent balances after receipt = %#v, error %v", agentBalances, err)
	}
	receivedByProduct := map[string]int64{}
	for _, balance := range agentBalances.Items {
		receivedByProduct[balance.ProductID] = balance.QuantityOnHand
	}
	if receivedByProduct[productIDs[0]] != 7 || receivedByProduct[productIDs[1]] != 5 {
		t.Fatalf("agent stock quantities = %#v", receivedByProduct)
	}
	warehouseBalances, err := inventoryService.ListBalances(ctx, companyID, BalanceQuery{
		Page: httpapi.PageQuery{Limit: 10}, LocationID: location.ID, Status: "all",
	})
	if err != nil {
		t.Fatalf("warehouse balances after issue = %#v, error %v", warehouseBalances, err)
	}
	warehouseByProduct := map[string]int64{}
	for _, balance := range warehouseBalances.Items {
		warehouseByProduct[balance.ProductID] = balance.QuantityOnHand
	}
	if warehouseByProduct[productIDs[0]] != 10 || warehouseByProduct[productIDs[1]] != 15 {
		t.Fatalf("warehouse stock quantities = %#v", warehouseByProduct)
	}
	var movementCount, auditCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM agent_stock_movements
		WHERE company_id = $1 AND source_id = $2 AND source_type = 'issue_receipt'
	`, companyID, issue.ID).Scan(&movementCount); err != nil {
		t.Fatalf("count agent receipt movements: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM audit_log
		WHERE company_id = $1 AND entity_type = 'agent_stock_issue' AND entity_id = $2
	`, companyID, issue.ID).Scan(&auditCount); err != nil {
		t.Fatalf("count agent issue audit events: %v", err)
	}
	if movementCount != 2 || auditCount != 2 {
		t.Fatalf("agent stock movement/audit counts = %d/%d, want 2/2", movementCount, auditCount)
	}
}
