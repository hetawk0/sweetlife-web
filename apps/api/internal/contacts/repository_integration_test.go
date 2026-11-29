package contacts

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

func TestPostgresContactsAreCompanyScopedAuditedAndIdempotent(t *testing.T) {
	ctx, pool := openContactsTestDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create contacts repository: %v", err)
	}
	service, err := NewService(repository)
	if err != nil {
		t.Fatalf("create contacts service: %v", err)
	}
	companyID, ownerID := ensureContactsTestCompany(t, ctx, pool)
	input := ContactInput{
		Name:             "Integration customer " + uuid.NewString()[:8],
		Email:            "contact-" + uuid.NewString()[:8] + "@example.test",
		CreditLimitMinor: 12000, PaymentTermsDays: 14,
	}
	key := "contact-create-" + uuid.NewString()
	customer, err := service.Create(
		ctx, companyID, ownerID, Customer, "", key, "contacts-test", input,
	)
	if err != nil || !customer.Created || customer.Type != Customer {
		t.Fatalf("create customer = %#v, error %v", customer, err)
	}
	retry, err := service.Create(
		ctx, companyID, ownerID, Customer, "", key, "contacts-test", input,
	)
	if err != nil || retry.ID != customer.ID || retry.Created {
		t.Fatalf("idempotent customer retry = %#v, error %v", retry, err)
	}
	conflicting := input
	conflicting.Name += " changed"
	if _, err := service.Create(
		ctx, companyID, ownerID, Customer, "", key, "contacts-test", conflicting,
	); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("changed idempotent request error = %v", err)
	}

	active := false
	updated, err := service.Update(
		ctx, companyID, ownerID, Customer, customer.ID, "contact-update-"+uuid.NewString(),
		"contacts-test", "", ContactUpdateInput{ContactInput: input, IsActive: &active},
	)
	if err != nil || updated.IsActive {
		t.Fatalf("deactivate customer = %#v, error %v", updated, err)
	}
	inactivePage, err := service.List(ctx, companyID, Customer, ContactQuery{
		Page: httpapi.PageQuery{Limit: 30}, Search: input.Name, Status: "inactive",
	})
	if err != nil || inactivePage.TotalCount != 1 || len(inactivePage.Items) != 1 {
		t.Fatalf("list inactive customer = %#v, error %v", inactivePage, err)
	}

	supplier, err := service.Create(
		ctx, companyID, ownerID, Supplier, "", "supplier-create-"+uuid.NewString(),
		"contacts-test", ContactInput{Name: "Integration supplier " + uuid.NewString()[:8]},
	)
	if err != nil || supplier.Type != Supplier || supplier.CreditLimitMinor != 0 {
		t.Fatalf("create supplier = %#v, error %v", supplier, err)
	}

	agentID := createContactTestAgent(t, ctx, pool, companyID)
	agentCustomer, err := service.Create(
		ctx, companyID, agentID, Customer, agentID,
		"agent-contact-"+uuid.NewString(), "contacts-test",
		ContactInput{Name: "Agent customer " + uuid.NewString()[:8]},
	)
	if err != nil {
		t.Fatalf("create agent-owned customer: %v", err)
	}
	agentPage, err := service.List(ctx, companyID, Customer, ContactQuery{
		Page: httpapi.PageQuery{Limit: 30}, Scope: agentID,
	})
	if err != nil || agentPage.TotalCount != 1 || len(agentPage.Items) != 1 ||
		agentPage.Items[0].ID != agentCustomer.ID {
		t.Fatalf("list agent-owned customers = %#v, error %v", agentPage, err)
	}
	if _, err := service.Get(ctx, companyID, Customer, agentCustomer.ID, ownerID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-agent contact read error = %v", err)
	}

	var auditCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM audit_log
		WHERE company_id = $1 AND entity_type = 'business_contact'
		  AND entity_id = $2
	`, companyID, customer.ID).Scan(&auditCount); err != nil {
		t.Fatalf("count contact audit events: %v", err)
	}
	if auditCount != 2 {
		t.Fatalf("contact audit count = %d, want create and deactivate", auditCount)
	}
}

func openContactsTestDatabase(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	databaseURL := os.Getenv("SWEETLIFE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set SWEETLIFE_TEST_DATABASE_URL to an isolated local database")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal("contact integration database URL is invalid")
	}
	host := parsed.Hostname()
	ip := net.ParseIP(host)
	if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) ||
		!strings.HasSuffix(parsed.Path, "_test") {
		t.Fatal("contact integration tests require a loopback *_test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("connect to isolated PostgreSQL contact test database")
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatal("connect to isolated PostgreSQL contact test database")
	}
	if _, err := db.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("apply schema to isolated contact test database: %v", err)
	}
	return ctx, pool
}

func ensureContactsTestCompany(
	t *testing.T, ctx context.Context, pool *pgxpool.Pool,
) (string, string) {
	t.Helper()
	var companyID, ownerID string
	err := pool.QueryRow(ctx, `
		SELECT water_company_id::text, configured_by::text
		FROM system_business_setup WHERE id = true
	`).Scan(&companyID, &ownerID)
	if err == nil {
		return companyID, ownerID
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("read contacts test company: %v", err)
	}
	ownerID = uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash, platform_role, email_verified_at)
		VALUES ($1, 'Contacts Integration Owner', $2, 'unused-test-hash', 'super_admin', now())
	`, ownerID, "contacts-owner-"+ownerID+"@example.test"); err != nil {
		t.Fatalf("create contacts test owner: %v", err)
	}
	var groupID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO company_groups (name) VALUES ($1) RETURNING id::text
	`, "Contacts Integration "+ownerID).Scan(&groupID); err != nil {
		t.Fatalf("create contacts test group: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO companies (group_id, name, base_currency)
		VALUES ($1, 'Contacts Integration Water', 'USD') RETURNING id::text
	`, groupID).Scan(&companyID); err != nil {
		t.Fatalf("create contacts test company: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role) VALUES ($1, $2, 'owner')
	`, companyID, ownerID); err != nil {
		t.Fatalf("create contacts test owner membership: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO system_business_setup (id, group_id, water_company_id, configured_by)
		VALUES (true, $1, $2, $3)
	`, groupID, companyID, ownerID); err != nil {
		t.Fatalf("configure contacts test company: %v", err)
	}
	return companyID, ownerID
}

func createContactTestAgent(t *testing.T, ctx context.Context, pool *pgxpool.Pool, companyID string) string {
	t.Helper()
	userID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash, platform_role, email_verified_at)
		VALUES ($1, 'Contacts Integration Agent', $2, 'unused-test-hash', 'user', now())
	`, userID, "contacts-agent-"+userID+"@example.test"); err != nil {
		t.Fatalf("create contacts test agent: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role) VALUES ($1, $2, 'agent')
	`, companyID, userID); err != nil {
		t.Fatalf("create contacts test agent membership: %v", err)
	}
	return userID
}
