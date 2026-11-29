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
	"github.com/enochdongbo/sweetlife-web/apps/api/internal/httpapi"
	"github.com/enochdongbo/sweetlife-web/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresSessionRotationAndRateLimiting(t *testing.T) {
	databaseURL := os.Getenv("SWEETLIFE_TEST_DATABASE_URL")
	remoteTestURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = remoteTestURL
	}
	if databaseURL == "" {
		t.Skip("set SWEETLIFE_TEST_DATABASE_URL to an isolated local database")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal("integration test database URL is invalid")
	}
	remoteOptIn := os.Getenv("SWEETLIFE_ALLOW_REMOTE_TEST_DATABASE") == "true" &&
		remoteTestURL != "" && databaseURL == remoteTestURL
	localTestDatabase := isLoopbackHost(parsed.Hostname()) && strings.HasSuffix(parsed.Path, "_test")
	if !localTestDatabase && !remoteOptIn {
		t.Fatal("integration tests require a loopback *_test database or explicit remote test database opt-in")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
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
	memberService, err := NewMemberService(repository)
	if err != nil {
		t.Fatalf("create member service: %v", err)
	}
	secondUserID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash, email_verified_at)
		VALUES ($1, 'Second Test Owner', $2, 'unused-test-hash', now())
	`, secondUserID, "owner-"+secondUserID+"@example.test"); err != nil {
		t.Fatalf("create second test account: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role) VALUES ($1, $2, 'owner')
	`, companyID, secondUserID); err != nil {
		t.Fatalf("create second test company membership: %v", err)
	}
	firstMemberPage, err := memberService.ListMembers(ctx, companyID, MemberQuery{
		Page: httpapi.PageQuery{Limit: 1},
	})
	if err != nil || len(firstMemberPage.Items) != 1 || firstMemberPage.Page.NextCursor == nil {
		t.Fatalf("first member page: page=%#v err=%v", firstMemberPage, err)
	}
	secondMemberPage, err := memberService.ListMembers(ctx, companyID, MemberQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *firstMemberPage.Page.NextCursor},
	})
	if err != nil || len(secondMemberPage.Items) != 1 ||
		firstMemberPage.Items[0].UserID == secondMemberPage.Items[0].UserID {
		t.Fatalf("second member page: page=%#v err=%v", secondMemberPage, err)
	}

	managerRole := "manager"
	if _, err := memberService.UpdateMember(
		ctx, userID, companyID, secondUserID, MemberUpdate{Role: &managerRole},
	); err != nil {
		t.Fatalf("change second member role: %v", err)
	}
	if _, err := memberService.UpdateMember(
		ctx, userID, companyID, userID, MemberUpdate{Role: &managerRole},
	); !errors.Is(err, ErrLastCompanyOwner) {
		t.Fatalf("expected last-owner protection, got %v", err)
	}
	ownerRole := "owner"
	if _, err := memberService.UpdateMember(
		ctx, userID, companyID, secondUserID, MemberUpdate{Role: &ownerRole},
	); err != nil {
		t.Fatalf("restore second member owner role: %v", err)
	}

	invitationID := uuid.NewString()
	_, tokenHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create test invitation token hash: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO user_invitations (id, company_id, email, role, token_hash, invited_by, expires_at)
		VALUES ($1, $2, $3, 'viewer', $4, $5, now() + interval '1 day')
	`, invitationID, companyID, "invite-"+invitationID+"@example.test", tokenHash[:], userID); err != nil {
		t.Fatalf("create test invitation: %v", err)
	}
	invitations, err := memberService.ListInvitations(
		ctx, companyID, httpapi.PageQuery{Limit: 1},
	)
	if err != nil || len(invitations.Items) != 1 || invitations.Items[0].ID != invitationID {
		t.Fatalf("list test invitation: page=%#v err=%v", invitations, err)
	}
	if err := memberService.RevokeInvitation(ctx, userID, companyID, invitationID); err != nil {
		t.Fatalf("revoke test invitation: %v", err)
	}
	invitations, err = memberService.ListInvitations(ctx, companyID, httpapi.PageQuery{Limit: 1})
	if err != nil || len(invitations.Items) != 0 {
		t.Fatalf("revoked invitation remained listed: page=%#v err=%v", invitations, err)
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

	if err := repository.UpdateProfile(ctx, userID, "Updated Test Owner"); err != nil {
		t.Fatalf("update test account profile: %v", err)
	}
	updatedUser, err := repository.FindUserByID(ctx, userID)
	if err != nil || updatedUser.FullName != "Updated Test Owner" {
		t.Fatalf("updated account profile = %#v, err=%v", updatedUser, err)
	}
	otherCredentials, err := manager.Create(ctx, userID, "other integration device", "test agent", true)
	if err != nil {
		t.Fatalf("create second database session: %v", err)
	}
	oldPasswordHash, err := auth.HashPassword("old integration password phrase")
	if err != nil {
		t.Fatalf("hash old integration password: %v", err)
	}
	newPasswordHash, err := auth.HashPassword("new integration password phrase")
	if err != nil {
		t.Fatalf("hash new integration password: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, userID, oldPasswordHash); err != nil {
		t.Fatalf("set integration password: %v", err)
	}
	_, pendingResetHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create pending password reset token: %v", err)
	}
	if err := repository.CreatePasswordReset(
		ctx, userID, pendingResetHash[:], time.Now().Add(30*time.Minute),
		[]byte("encrypted pending password reset payload"), "integration-pending-reset:"+uuid.NewString(),
	); err != nil {
		t.Fatalf("create pending password reset: %v", err)
	}
	pendingChallengeHash := createPendingAuthChallenge(t, ctx, pool, userID)
	if err := repository.ChangePassword(
		ctx, userID, oldPasswordHash, newPasswordHash, credentials.Session.ID, "", nil, "",
	); err != nil {
		t.Fatalf("change integration password: %v", err)
	}
	if _, err := manager.Resolve(ctx, credentials.AccessToken); err != nil {
		t.Fatalf("password change revoked the current session: %v", err)
	}
	if _, err := manager.Resolve(ctx, otherCredentials.AccessToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("password change did not revoke the other session: %v", err)
	}
	changedUser, err := repository.FindUserByID(ctx, userID)
	if err != nil || changedUser.PasswordHash != newPasswordHash {
		t.Fatalf("changed account password = %#v, err=%v", changedUser, err)
	}
	if _, err := repository.CompletePasswordReset(
		ctx, pendingResetHash[:], "stale-reset-password-hash",
	); !errors.Is(err, ErrResetTokenInvalid) {
		t.Fatalf("password change did not invalidate reset token: %v", err)
	}
	assertAuthChallengeConsumed(t, ctx, pool, pendingChallengeHash)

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

	_, loginBucketHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create test login rate-limit bucket: %v", err)
	}
	allowed, err := repository.AllowLoginAttempt(ctx, [][]byte{loginBucketHash[:]}, time.Hour, 2, time.Hour)
	if err != nil || !allowed {
		t.Fatalf("first login attempt allowed=%t err=%v", allowed, err)
	}
	allowed, err = repository.AllowLoginAttempt(ctx, [][]byte{loginBucketHash[:]}, time.Hour, 2, time.Hour)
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
		Subject:       "google-" + uuid.NewString(),
		Email:         "owner-" + userID + "@example.test",
		Name:          "Test Owner",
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
	_, otherResetHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create second password reset token: %v", err)
	}
	if err := repository.CreatePasswordReset(
		ctx, userID, resetHash[:], time.Now().Add(30*time.Minute),
		[]byte("encrypted password reset payload"), "integration-password-reset:"+uuid.NewString(),
	); err != nil {
		t.Fatalf("create password reset and outbox record: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO password_reset_tokens (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
	`, otherResetHash[:], userID, time.Now().Add(30*time.Minute)); err != nil {
		t.Fatalf("create secondary pending password reset fixture: %v", err)
	}
	resetChallengeHash := createPendingAuthChallenge(t, ctx, pool, userID)
	resetUser, err := repository.CompletePasswordReset(ctx, resetHash[:], "replacement-test-password-hash")
	if err != nil || resetUser.ID != userID || resetUser.PasswordHash != "replacement-test-password-hash" {
		t.Fatalf("complete password reset: user=%#v err=%v", resetUser, err)
	}
	if _, err := repository.CompletePasswordReset(
		ctx, otherResetHash[:], "stale-reset-password-hash",
	); !errors.Is(err, ErrResetTokenInvalid) {
		t.Fatalf("password reset did not invalidate other reset token: %v", err)
	}
	assertAuthChallengeConsumed(t, ctx, pool, resetChallengeHash)
	emailChangeSession, err := manager.Create(ctx, userID, "email change test", "test agent", true)
	if err != nil {
		t.Fatalf("create email change test session: %v", err)
	}
	_, emailChangeHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create email change token: %v", err)
	}
	newEmail := "updated-" + userID + "@example.test"
	if err := repository.CreateEmailChange(
		ctx, userID, "owner-"+userID+"@example.test", newEmail, emailChangeHash[:],
		time.Now().Add(30*time.Minute), []byte("encrypted verification payload"),
		"integration-email-change:"+uuid.NewString(),
		[]byte("encrypted old-address notice"), "integration-email-notice:"+uuid.NewString(),
	); err != nil {
		t.Fatalf("create email change request: %v", err)
	}
	_, emailResetHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create pending password reset before email change: %v", err)
	}
	if err := repository.CreatePasswordReset(
		ctx, userID, emailResetHash[:], time.Now().Add(30*time.Minute),
		[]byte("encrypted email-change password reset payload"), "integration-email-reset:"+uuid.NewString(),
	); err != nil {
		t.Fatalf("create pending password reset before email change: %v", err)
	}
	emailChangeChallengeHash := createPendingAuthChallenge(t, ctx, pool, userID)
	if err := repository.CompleteEmailChange(ctx, emailChangeHash[:]); err != nil {
		t.Fatalf("complete email change request: %v", err)
	}
	changedEmailUser, err := repository.FindUserByEmail(ctx, newEmail)
	if err != nil || changedEmailUser.ID != userID {
		t.Fatalf("find user at verified new email: user=%#v err=%v", changedEmailUser, err)
	}
	if _, err := manager.Resolve(ctx, emailChangeSession.AccessToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("email change did not revoke the current session: %v", err)
	}
	if _, err := repository.CompletePasswordReset(
		ctx, emailResetHash[:], "stale-reset-password-hash",
	); !errors.Is(err, ErrResetTokenInvalid) {
		t.Fatalf("email change did not invalidate password reset token: %v", err)
	}
	assertAuthChallengeConsumed(t, ctx, pool, emailChangeChallengeHash)
	if invitation.ID == "" {
		t.Fatal("repository did not return the created invitation")
	}
}

func createPendingAuthChallenge(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	userID string,
) []byte {
	t.Helper()
	_, tokenHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create pending authentication challenge: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO auth_challenges (token_hash, user_id, purpose, expires_at)
		VALUES ($1, $2, 'mfa_login', now() + interval '10 minutes')
	`, tokenHash[:], userID); err != nil {
		t.Fatalf("insert pending authentication challenge: %v", err)
	}
	return append([]byte(nil), tokenHash[:]...)
}

func assertAuthChallengeConsumed(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	tokenHash []byte,
) {
	t.Helper()
	var consumed bool
	if err := pool.QueryRow(ctx, `
		SELECT consumed_at IS NOT NULL FROM auth_challenges WHERE token_hash = $1
	`, tokenHash).Scan(&consumed); err != nil {
		t.Fatalf("read authentication challenge: %v", err)
	}
	if !consumed {
		t.Fatal("credential change did not invalidate the authentication challenge")
	}
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
