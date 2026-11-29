package inventory

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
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
