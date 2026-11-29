package products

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
	"github.com/hetawk0/sweetlife-web/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresProductCatalogIsScopedAuditedAndIdempotent(t *testing.T) {
	ctx, pool := openProductTestDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create product repository: %v", err)
	}
	service, err := NewService(repository)
	if err != nil {
		t.Fatalf("create product service: %v", err)
	}
	companyID, actorID := ensureProductTestCompany(t, ctx, pool)
	sku := "IT-" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:12])
	input := ProductInput{
		SKU: sku, Name: "Integration product", PackageSize: "500 ml", Unit: "bottle",
	}
	key := "product-create-" + uuid.NewString()
	product, err := service.Create(ctx, companyID, actorID, key, "product-test", input)
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	if !product.Created || product.SKU != sku || product.PriceUSDMinor != nil {
		t.Fatalf("created product = %#v", product)
	}
	retry, err := service.Create(ctx, companyID, actorID, key, "product-test", input)
	if err != nil || retry.ID != product.ID || retry.Created {
		t.Fatalf("idempotent product retry = %#v, error %v", retry, err)
	}
	if _, err := service.Create(
		ctx, companyID, actorID, "duplicate-product-"+uuid.NewString(), "",
		input,
	); !errors.Is(err, ErrProductConflict) {
		t.Fatalf("duplicate product SKU error = %v", err)
	}
	conflicting := input
	conflicting.Name = "Different product"
	if _, err := service.Create(ctx, companyID, actorID, key, "", conflicting); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("different idempotent retry error = %v", err)
	}

	price := int64(250)
	active := false
	updated, err := service.Update(ctx, companyID, actorID, product.ID,
		"product-update-"+uuid.NewString(), "product-test", ProductUpdateInput{
			ProductInput: ProductInput{
				SKU: sku, Name: input.Name, PackageSize: input.PackageSize, Unit: input.Unit,
				PriceUSDMinor: &price,
			},
			IsActive: &active,
		})
	if err != nil || updated.IsActive || updated.PriceUSDMinor == nil || *updated.PriceUSDMinor != price {
		t.Fatalf("update and deactivate product = %#v, error %v", updated, err)
	}
	page, err := service.List(ctx, companyID, PageQuery{
		Page: httpapi.PageQuery{Limit: 30}, Search: sku, Status: "inactive",
	})
	if err != nil || page.TotalCount != 1 || len(page.Items) != 1 ||
		page.Items[0].PriceUSDMinor == nil || *page.Items[0].PriceUSDMinor != price {
		t.Fatalf("list updated product = %#v, error %v", page, err)
	}
	var auditCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM audit_log
		WHERE company_id = $1 AND entity_type = 'product' AND entity_id = $2
	`, companyID, product.ID).Scan(&auditCount); err != nil {
		t.Fatalf("count product audit records: %v", err)
	}
	if auditCount != 2 {
		t.Fatalf("product audit record count = %d, want 2", auditCount)
	}
}

func openProductTestDatabase(t *testing.T) (context.Context, *pgxpool.Pool) {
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
		t.Fatal("product integration tests require a loopback *_test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("connect to isolated PostgreSQL product test database")
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatal("connect to isolated PostgreSQL product test database")
	}
	if _, err := db.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("apply schema to isolated product test database: %v", err)
	}
	return ctx, pool
}

func ensureProductTestCompany(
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
		t.Fatalf("read product integration company: %v", err)
	}
	actorID = uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (
			id, full_name, email, password_hash, platform_role, email_verified_at
		)
		VALUES ($1, 'Product Integration Admin', $2, 'unused-test-hash', 'super_admin', now())
	`, actorID, "products-"+actorID+"@example.test"); err != nil {
		t.Fatalf("create product integration user: %v", err)
	}
	var groupID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO company_groups (name) VALUES ($1) RETURNING id::text
	`, "Product Integration "+actorID).Scan(&groupID); err != nil {
		t.Fatalf("create product integration group: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO companies (group_id, name, base_currency)
		VALUES ($1, 'Product Integration Mineral Water', 'USD')
		RETURNING id::text
	`, groupID).Scan(&companyID); err != nil {
		t.Fatalf("create product integration company: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role) VALUES ($1, $2, 'owner')
	`, companyID, actorID); err != nil {
		t.Fatalf("create product integration membership: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO system_business_setup (id, group_id, water_company_id, configured_by)
		VALUES (true, $1, $2, $3)
	`, groupID, companyID, actorID); err != nil {
		t.Fatalf("configure product integration company: %v", err)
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
