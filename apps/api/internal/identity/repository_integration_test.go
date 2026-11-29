package identity

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/enochdongbo/sweetlife-web/apps/api/internal/auth"
	"github.com/enochdongbo/sweetlife-web/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresSessionRotationAndRateLimiting(t *testing.T) {
	databaseURL := os.Getenv("SWEETLIFE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set SWEETLIFE_TEST_DATABASE_URL to an isolated local test database")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil || !isLoopbackHost(parsed.Hostname()) ||
		!strings.HasSuffix(parsed.Path, "_test") {
		t.Fatal("integration tests require a loopback PostgreSQL database with a _test name")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("connect to isolated PostgreSQL test database")
	}
	defer pool.Close()
	if _, err := db.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("apply schema to isolated PostgreSQL test database: %v", err)
	}

	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create identity repository: %v", err)
	}
	userID := uuid.NewString()
	groupID := uuid.NewString()
	companyID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash, email_verified_at)
		VALUES ($1, 'Test Owner', $2, 'unused-test-hash', now())
	`, userID, "owner-"+userID+"@example.test"); err != nil {
		t.Fatalf("create test account: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO company_groups (id, name) VALUES ($1, $2)
	`, groupID, "Integration "+groupID); err != nil {
		t.Fatalf("create test company group: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO companies (id, group_id, name, base_currency) VALUES ($1, $2, $3, 'USD')
	`, companyID, groupID, "Company "+companyID); err != nil {
		t.Fatalf("create test company: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role) VALUES ($1, $2, 'owner')
	`, companyID, userID); err != nil {
		t.Fatalf("create test company membership: %v", err)
	}

	user, err := repository.FindUserByLogin(ctx, "owner-"+userID+"@example.test")
	if err != nil || user.ID != userID {
		t.Fatalf("find test user: user=%#v err=%v", user, err)
	}
	required, err := repository.RequiresMFA(ctx, userID)
	if err != nil || !required {
		t.Fatalf("owner MFA requirement = %t, err=%v", required, err)
	}

	manager, err := NewSessionManager(repository)
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	credentials, err := manager.Create(ctx, userID, "integration test", "test agent", true)
	if err != nil {
		t.Fatalf("create database session: %v", err)
	}
	resolved, err := manager.Resolve(ctx, credentials.AccessToken)
	if err != nil || resolved.UserID != userID || len(resolved.Memberships) != 1 {
		t.Fatalf("resolve session: session=%#v err=%v", resolved, err)
	}
	if resolved.Memberships[0].CompanyID != companyID || resolved.Memberships[0].Role != "owner" {
		t.Fatalf("unexpected membership: %#v", resolved.Memberships[0])
	}

	if _, err := manager.RefreshCSRFHash(ctx, credentials.RefreshToken); err != nil {
		t.Fatalf("validate refresh token: %v", err)
	}
	rotated, err := manager.Refresh(ctx, credentials.RefreshToken)
	if err != nil {
		t.Fatalf("rotate refresh token: %v", err)
	}
	if _, err := manager.Resolve(ctx, credentials.AccessToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("old access token should be invalid after rotation, got %v", err)
	}
	if _, err := manager.Refresh(ctx, credentials.RefreshToken); !errors.Is(err, ErrRefreshReuse) {
		t.Fatalf("old refresh token reuse should be detected, got %v", err)
	}
	if _, err := manager.Resolve(ctx, rotated.AccessToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("refresh reuse should revoke the full session, got %v", err)
	}

	allowed, err := repository.AllowLoginAttempt(ctx, [][]byte{make([]byte, 32)}, time.Hour, 2, time.Hour)
	if err != nil || !allowed {
		t.Fatalf("first login attempt allowed=%t err=%v", allowed, err)
	}
	allowed, err = repository.AllowLoginAttempt(ctx, [][]byte{make([]byte, 32)}, time.Hour, 2, time.Hour)
	if err != nil || allowed {
		t.Fatalf("threshold login attempt allowed=%t err=%v", allowed, err)
	}

	_, invitationHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create invitation token: %v", err)
	}
	invitation, err := repository.CreateInvitation(
		ctx, userID, companyID, "warehouse-"+userID+"@example.test", "warehouse",
		invitationHash[:], time.Now().Add(time.Hour), []byte("encrypted invitation payload"),
		"integration-invitation:"+uuid.NewString(),
	)
	if err != nil {
		t.Fatalf("create invitation and outbox record: %v", err)
	}
	accepted, err := repository.AcceptInvitation(
		ctx, invitationHash[:], "", "Warehouse User", "unused-test-password-hash",
	)
	if err != nil || !accepted.Created || accepted.CompanyID != companyID || accepted.Role != "warehouse" {
		t.Fatalf("accept password invitation: result=%#v err=%v", accepted, err)
	}

	googleIdentity := auth.GoogleIdentity{
		Subject: "google-" + uuid.NewString(),
		Email:   "owner-" + userID + "@example.test",
		Name:    "Test Owner",
		EmailVerified: true,
	}
	if err := repository.LinkGoogleIdentity(ctx, userID, googleIdentity); err != nil {
		t.Fatalf("link verified Google identity: %v", err)
	}
	googleUser, err := repository.FindUserByGoogleSubject(ctx, googleIdentity.Subject)
	if err != nil || googleUser.ID != userID {
		t.Fatalf("find linked Google identity: user=%#v err=%v", googleUser, err)
	}

	_, googleInviteHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create Google invitation token: %v", err)
	}
	googleInviteEmail := "google-invite-" + uuid.NewString() + "@example.test"
	if _, err := repository.CreateInvitation(
		ctx, userID, companyID, googleInviteEmail, "viewer", googleInviteHash[:],
		time.Now().Add(time.Hour), []byte("encrypted Google invitation payload"),
		"integration-google-invitation:"+uuid.NewString(),
	); err != nil {
		t.Fatalf("create Google invitation: %v", err)
	}
	googleAccepted, err := repository.AcceptGoogleInvitation(ctx, googleInviteHash[:], auth.GoogleIdentity{
		Subject: "google-" + uuid.NewString(), Email: googleInviteEmail,
		Name: "Google User", EmailVerified: true,
	})
	if err != nil || !googleAccepted.Created || googleAccepted.Role != "viewer" {
		t.Fatalf("accept Google invitation: result=%#v err=%v", googleAccepted, err)
	}

	_, resetHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create password reset token: %v", err)
	}
	if err := repository.CreatePasswordReset(
		ctx, userID, resetHash[:], time.Now().Add(30*time.Minute),
		[]byte("encrypted password reset payload"), "integration-password-reset:"+uuid.NewString(),
	); err != nil {
		t.Fatalf("create password reset and outbox record: %v", err)
	}
	resetUser, err := repository.CompletePasswordReset(ctx, resetHash[:], "replacement-test-password-hash")
	if err != nil || resetUser.ID != userID || resetUser.PasswordHash != "replacement-test-password-hash" {
		t.Fatalf("complete password reset: user=%#v err=%v", resetUser, err)
	}
	if invitation.ID == "" {
		t.Fatal("repository did not return the created invitation")
	}
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
