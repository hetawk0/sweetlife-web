package identity

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/email"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/notifications"
	"github.com/hetawk0/sweetlife-web/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresSessionRotationAndRateLimiting(t *testing.T) {
	ctx, pool := openIntegrationTestDatabase(t)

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
	if err != nil || len(invitations.Items) != 1 || invitations.Items[0].ID != invitationID ||
		invitations.Items[0].EmailDeliveryStatus != "missing" {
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
	manager, err := NewSessionManager(repository)
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	credentials, err := manager.Create(ctx, userID, "integration test", "test agent", true)
	if err != nil {
		t.Fatalf("create database session: %v", err)
	}
	resolved, err := manager.Resolve(ctx, credentials.AccessToken)
	if err != nil || resolved.UserID != userID || !resolved.EmailVerified || len(resolved.Memberships) != 1 {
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
	invitationEmail := "warehouse-" + userID + "@example.test"
	invitation, err := repository.CreateInvitation(
		ctx, userID, companyID, invitationEmail, "warehouse", "",
		invitationHash[:], time.Now().Add(time.Hour), []byte("encrypted invitation payload"),
		"invitation:"+hex.EncodeToString(invitationHash[:]),
	)
	if err != nil {
		t.Fatalf("create invitation and outbox record: %v", err)
	}
	invitationStatusPage, err := memberService.ListInvitations(
		ctx, companyID, httpapi.PageQuery{Limit: 10},
	)
	if err != nil || len(invitationStatusPage.Items) != 1 ||
		invitationStatusPage.Items[0].EmailDeliveryStatus != "queued" {
		t.Fatalf("queued invitation status = %#v, err=%v", invitationStatusPage, err)
	}
	oldInvitationID := invitation.ID
	oldInvitationHash := append([]byte(nil), invitationHash[:]...)
	_, replacementHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create replacement invitation token: %v", err)
	}
	replacement, err := repository.CreateInvitation(
		ctx, userID, companyID, invitationEmail, "warehouse", oldInvitationID,
		replacementHash[:], time.Now().Add(time.Hour),
		[]byte("encrypted replacement invitation payload"),
		"invitation:"+hex.EncodeToString(replacementHash[:]),
	)
	if err != nil {
		t.Fatalf("replace pending invitation: %v", err)
	}
	if replacement.ID == oldInvitationID {
		t.Fatal("resending an invitation must create a new invitation record")
	}
	var oldEmailStatus string
	var oldEmailAttempts int
	if err := pool.QueryRow(ctx, `
		SELECT status, attempts FROM email_outbox
		WHERE idempotency_key = 'invitation:' || encode($1, 'hex')
	`, oldInvitationHash).Scan(&oldEmailStatus, &oldEmailAttempts); err != nil ||
		oldEmailStatus != "failed" || oldEmailAttempts != 20 {
		t.Fatalf("replaced invitation email state = %q after %d attempts, err=%v",
			oldEmailStatus, oldEmailAttempts, err)
	}
	if _, err := repository.AcceptInvitation(
		ctx, oldInvitationHash, "", "Warehouse User", "unused-test-password-hash",
	); !errors.Is(err, ErrInvitationInvalid) {
		t.Fatalf("replaced invitation token error = %v", err)
	}
	invitationStatusPage, err = memberService.ListInvitations(
		ctx, companyID, httpapi.PageQuery{Limit: 10},
	)
	if err != nil || len(invitationStatusPage.Items) != 1 ||
		invitationStatusPage.Items[0].ID != replacement.ID ||
		invitationStatusPage.Items[0].EmailDeliveryStatus != "queued" {
		t.Fatalf("replacement invitation status = %#v, err=%v", invitationStatusPage, err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE email_outbox
		SET status = 'sent', sent_at = now()
		WHERE idempotency_key = $1
	`, "invitation:"+hex.EncodeToString(replacementHash[:])); err != nil {
		t.Fatalf("mark replacement invitation email accepted: %v", err)
	}
	invitationStatusPage, err = memberService.ListInvitations(
		ctx, companyID, httpapi.PageQuery{Limit: 10},
	)
	if err != nil || len(invitationStatusPage.Items) != 1 ||
		invitationStatusPage.Items[0].EmailDeliveryStatus != "accepted" {
		t.Fatalf("accepted invitation email status = %#v, err=%v", invitationStatusPage, err)
	}
	invitation = replacement
	invitationHash = replacementHash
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
		ctx, userID, companyID, googleInviteEmail, "viewer", "", googleInviteHash[:],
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

	mfaKey := bytes.Repeat([]byte{9}, 32)
	mfaSecret, err := auth.NewTOTPSecret()
	if err != nil {
		t.Fatalf("create integration TOTP secret: %v", err)
	}
	encryptedMFASecret, err := auth.EncryptTOTPSecret(mfaKey, mfaSecret)
	if err != nil {
		t.Fatalf("encrypt integration TOTP secret: %v", err)
	}
	mfaUserID := uuid.NewString()
	mfaEmail := "mfa-" + mfaUserID + "@example.test"
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (
			id, full_name, email, password_hash, platform_role, email_verified_at, totp_secret_enc, totp_enabled_at
		)
		VALUES ($1, 'MFA Test Admin', $2, 'unused-test-hash', 'super_admin', now(), $3, now())
	`, mfaUserID, mfaEmail, encryptedMFASecret); err != nil {
		t.Fatalf("create Super Admin MFA account: %v", err)
	}
	challengeToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create MFA email challenge token: %v", err)
	}
	challengeTokenHash, err := auth.HashOpaqueToken(challengeToken)
	if err != nil {
		t.Fatalf("hash MFA email challenge token: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO auth_challenges (token_hash, user_id, purpose, expires_at)
		VALUES ($1, $2, 'mfa_login', now() + interval '10 minutes')
	`, challengeTokenHash[:], mfaUserID); err != nil {
		t.Fatalf("store MFA email challenge: %v", err)
	}
	payloadCipher, err := notifications.NewPayloadCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatalf("create MFA outbox cipher: %v", err)
	}
	repository.SetMFAEmailPayloadCipher(payloadCipher)
	sessionManager, err := NewSessionManager(repository)
	if err != nil {
		t.Fatalf("create MFA test session manager: %v", err)
	}
	authService, err := NewAuthService(repository, sessionManager, mfaKey, bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatalf("create MFA test service: %v", err)
	}
	options, err := authService.MFAEmailOptions(ctx, challengeToken)
	if err != nil || !options.Available || options.Requested {
		t.Fatalf("email backup should be available by default: options=%#v err=%v", options, err)
	}
	if err := repository.SetMFAEmailBackup(ctx, mfaUserID, false); err != nil {
		t.Fatalf("disable Super Admin email backup: %v", err)
	}
	options, err = authService.MFAEmailOptions(ctx, challengeToken)
	if err != nil || options.Available || options.Requested {
		t.Fatalf("email backup should be unavailable after opting out: options=%#v err=%v", options, err)
	}
	if _, err := authService.RequestMFAEmailCode(ctx, challengeToken); !errors.Is(err, ErrForbidden) {
		t.Fatalf("request after opting out returned %v, want forbidden", err)
	}
	if err := repository.SetMFAEmailBackup(ctx, mfaUserID, true); err != nil {
		t.Fatalf("restore Super Admin email backup: %v", err)
	}
	options, err = authService.RequestMFAEmailCode(ctx, challengeToken)
	if err != nil || !options.Available || !options.Requested {
		t.Fatalf("request MFA backup email: options=%#v err=%v", options, err)
	}
	idempotencyKey := "mfa-login-email:" + hex.EncodeToString(challengeTokenHash[:])
	var payloadEnc []byte
	if err := pool.QueryRow(ctx, `
		SELECT payload_enc FROM email_outbox WHERE idempotency_key = $1
	`, idempotencyKey).Scan(&payloadEnc); err != nil {
		t.Fatalf("load encrypted MFA email payload: %v", err)
	}
	plaintext, err := payloadCipher.Open(payloadEnc, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "mfa_login_code",
		RecipientEmail: mfaEmail, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		t.Fatalf("decrypt MFA email payload for test: %v", err)
	}
	var emailData email.TemplateData
	if err := json.Unmarshal(plaintext, &emailData); err != nil {
		t.Fatalf("decode MFA email payload: %v", err)
	}
	var storedCodeHash []byte
	if err := pool.QueryRow(ctx, `
		SELECT mfa_email_code_hash
		FROM auth_challenges WHERE token_hash = $1
	`, challengeTokenHash[:]).Scan(&storedCodeHash); err != nil {
		t.Fatalf("read stored MFA code hash: %v", err)
	}
	if !isSixDigitOTP(emailData.Code) || len(storedCodeHash) != 32 ||
		bytes.Contains(payloadEnc, []byte(emailData.Code)) || bytes.Equal(storedCodeHash, []byte(emailData.Code)) {
		t.Fatal("MFA code was not safely stored in the encrypted outbox")
	}
	credentials, err = authService.VerifyMFAEmailCode(
		ctx, challengeToken, emailData.Code, "Integration test", "test-agent",
	)
	if err != nil || credentials.Session.ID == "" {
		t.Fatalf("verify MFA email code: session=%#v err=%v", credentials.Session, err)
	}
	assertAuthChallengeConsumed(t, ctx, pool, challengeTokenHash[:])
}

func TestPostgresAccountMFAEnrollmentLifecycle(t *testing.T) {
	ctx, pool := openIntegrationTestDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create identity repository: %v", err)
	}
	userID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash)
		VALUES ($1, 'MFA Test User', $2, 'unused-test-hash')
	`, userID, userID+"@example.test"); err != nil {
		t.Fatalf("create MFA test account: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
			t.Errorf("delete MFA test account: %v", err)
		}
	})

	mfaKey := []byte("01234567890123456789012345678901")
	secret, err := auth.NewTOTPSecret()
	if err != nil {
		t.Fatalf("create TOTP secret: %v", err)
	}
	encryptedSecret, err := auth.EncryptTOTPSecret(mfaKey, secret)
	if err != nil {
		t.Fatalf("encrypt TOTP secret: %v", err)
	}
	if err := repository.SavePendingTOTP(ctx, userID, encryptedSecret); err != nil {
		t.Fatalf("save pending TOTP secret: %v", err)
	}
	activeSecret, pendingSecret, err := repository.GetTOTPSecrets(ctx, userID)
	if err != nil || len(activeSecret) != 0 || !bytes.Equal(pendingSecret, encryptedSecret) {
		t.Fatalf("read pending TOTP secret: active=%x pending=%x err=%v", activeSecret, pendingSecret, err)
	}

	recoveryCodes, recoveryHashes, err := newRecoveryCodes()
	if err != nil {
		t.Fatalf("create recovery codes: %v", err)
	}
	if err := repository.EnableAccountMFA(ctx, userID, encryptedSecret, recoveryHashes); err != nil {
		t.Fatalf("enable account MFA: %v", err)
	}
	user, err := repository.FindUserByID(ctx, userID)
	if err != nil || !user.MFAEnabled {
		t.Fatalf("read enabled MFA status: user=%#v err=%v", user, err)
	}
	activeSecret, pendingSecret, err = repository.GetTOTPSecrets(ctx, userID)
	if err != nil || !bytes.Equal(activeSecret, encryptedSecret) || len(pendingSecret) != 0 {
		t.Fatalf("read active TOTP secret: active=%x pending=%x err=%v", activeSecret, pendingSecret, err)
	}
	recoveryHash := hashRecoveryCode(recoveryCodes[0])
	used, err := repository.ConsumeRecoveryCode(ctx, userID, recoveryHash)
	if err != nil || !used {
		t.Fatalf("consume recovery code: used=%t err=%v", used, err)
	}
	used, err = repository.ConsumeRecoveryCode(ctx, userID, recoveryHash)
	if err != nil || used {
		t.Fatalf("reused recovery code: used=%t err=%v", used, err)
	}
	if err := repository.DisableAccountMFA(ctx, userID); err != nil {
		t.Fatalf("disable account MFA: %v", err)
	}
	user, err = repository.FindUserByID(ctx, userID)
	if err != nil || user.MFAEnabled {
		t.Fatalf("read disabled MFA status: user=%#v err=%v", user, err)
	}
	activeSecret, pendingSecret, err = repository.GetTOTPSecrets(ctx, userID)
	if err != nil || len(activeSecret) != 0 || len(pendingSecret) != 0 {
		t.Fatalf("read cleared TOTP secrets: active=%x pending=%x err=%v", activeSecret, pendingSecret, err)
	}
	used, err = repository.ConsumeRecoveryCode(ctx, userID, hashRecoveryCode(recoveryCodes[1]))
	if err != nil || used {
		t.Fatalf("recovery code remained usable after MFA disable: used=%t err=%v", used, err)
	}
}

func TestPostgresEmailVerificationWithLinkAndCode(t *testing.T) {
	ctx, pool := openIntegrationTestDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create identity repository: %v", err)
	}
	payloadCipher, err := notifications.NewPayloadCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatalf("create email payload cipher: %v", err)
	}
	sessionManager, err := NewSessionManager(repository)
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	authService, err := NewAuthService(
		repository, sessionManager, bytes.Repeat([]byte{5}, 32), bytes.Repeat([]byte{3}, 32),
	)
	if err != nil {
		t.Fatalf("create authentication service: %v", err)
	}
	accountService, err := NewAccountService(
		repository, authService, true, payloadCipher, "https://sweetlife.example",
	)
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}

	password := "integration email verification password"
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash email verification test password: %v", err)
	}
	codeUserID, linkUserID := uuid.NewString(), uuid.NewString()
	codeEmail := "verify-code-" + codeUserID + "@example.test"
	linkEmail := "verify-link-" + linkUserID + "@example.test"
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for _, user := range []struct {
			id    string
			email string
		}{{codeUserID, codeEmail}, {linkUserID, linkEmail}} {
			if _, err := pool.Exec(cleanupCtx,
				`DELETE FROM email_verification_challenges WHERE user_id = $1`, user.id,
			); err != nil {
				t.Errorf("clean email verification challenges: %v", err)
			}
			if _, err := pool.Exec(cleanupCtx, `
				DELETE FROM email_outbox
				WHERE recipient_email = $1 AND template_key = 'email_verification'
			`, user.email); err != nil {
				t.Errorf("clean email verification outbox entries: %v", err)
			}
			if _, err := pool.Exec(cleanupCtx, `
				UPDATE users
				SET full_name = 'Inactive integration test account',
				    email = 'inactive-test+' || id::text || '@example.invalid',
				    password_hash = NULL, email_verified_at = NULL,
				    is_active = false, updated_at = now()
				WHERE id = $1
			`, user.id); err != nil {
				t.Errorf("anonymize email verification test account: %v", err)
			}
		}
	})
	for _, user := range []struct {
		id    string
		name  string
		email string
	}{
		{codeUserID, "Email Code Test", codeEmail},
		{linkUserID, "Email Link Test", linkEmail},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO users (id, full_name, email, password_hash)
			VALUES ($1, $2, $3, $4)
		`, user.id, user.name, user.email, passwordHash); err != nil {
			t.Fatalf("create unverified test account: %v", err)
		}
	}

	if err := accountService.RequestEmailVerification(
		ctx, codeUserID, password, "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("request code verification: %v", err)
	}
	var codePayload []byte
	var codeKey string
	if err := pool.QueryRow(ctx, `
		SELECT payload_enc, idempotency_key FROM email_outbox
		WHERE recipient_email = $1 AND template_key = 'email_verification'
	`, codeEmail).Scan(&codePayload, &codeKey); err != nil {
		t.Fatalf("load encrypted code verification email: %v", err)
	}
	codePlaintext, err := payloadCipher.Open(codePayload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "email_verification",
		RecipientEmail: codeEmail, IdempotencyKey: codeKey,
	})
	if err != nil {
		t.Fatalf("decrypt code verification email: %v", err)
	}
	var codeData email.TemplateData
	if err := json.Unmarshal(codePlaintext, &codeData); err != nil {
		t.Fatalf("decode code verification email: %v", err)
	}
	if !isSixDigitOTP(codeData.Code) || bytes.Contains(codePayload, []byte(codeData.Code)) {
		t.Fatal("email verification code was not encrypted in the outbox")
	}
	wrongCode := "000000"
	if codeData.Code == wrongCode {
		wrongCode = "000001"
	}
	if err := accountService.VerifyEmailCode(
		ctx, codeUserID, wrongCode, "127.0.0.1:1234",
	); !errors.Is(err, ErrEmailVerificationInvalid) {
		t.Fatalf("wrong email verification code error = %v", err)
	}
	if err := accountService.VerifyEmailCode(
		ctx, codeUserID, codeData.Code, "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("verify email with code: %v", err)
	}
	var emailVerified bool
	if err := pool.QueryRow(ctx, `
		SELECT email_verified_at IS NOT NULL FROM users WHERE id = $1
	`, codeUserID).Scan(&emailVerified); err != nil || !emailVerified {
		t.Fatalf("code verification state = %t, err=%v", emailVerified, err)
	}

	if err := accountService.RequestEmailVerification(
		ctx, linkUserID, password, "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("request link verification: %v", err)
	}
	var linkPayload []byte
	var linkKey string
	if err := pool.QueryRow(ctx, `
		SELECT payload_enc, idempotency_key FROM email_outbox
		WHERE recipient_email = $1 AND template_key = 'email_verification'
	`, linkEmail).Scan(&linkPayload, &linkKey); err != nil {
		t.Fatalf("load encrypted link verification email: %v", err)
	}
	linkPlaintext, err := payloadCipher.Open(linkPayload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "email_verification",
		RecipientEmail: linkEmail, IdempotencyKey: linkKey,
	})
	if err != nil {
		t.Fatalf("decrypt link verification email: %v", err)
	}
	var linkData email.TemplateData
	if err := json.Unmarshal(linkPlaintext, &linkData); err != nil {
		t.Fatalf("decode link verification email: %v", err)
	}
	linkURL, err := url.Parse(linkData.ActionURL)
	if err != nil {
		t.Fatalf("parse link verification URL: %v", err)
	}
	linkToken := strings.TrimPrefix(linkURL.Fragment, "token=")
	if linkToken == "" {
		t.Fatal("verification email does not contain a link token")
	}
	if err := accountService.CompleteEmailVerification(
		ctx, linkToken, "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("verify email with link: %v", err)
	}
	if err := accountService.CompleteEmailVerification(
		ctx, linkToken, "127.0.0.1:1234",
	); !errors.Is(err, ErrEmailVerificationInvalid) {
		t.Fatalf("reused email verification link error = %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT email_verified_at IS NOT NULL FROM users WHERE id = $1
	`, linkUserID).Scan(&emailVerified); err != nil || !emailVerified {
		t.Fatalf("link verification state = %t, err=%v", emailVerified, err)
	}
}

func TestPostgresDirectMemberCreationAndPasswordReset(t *testing.T) {
	ctx, pool := openIntegrationTestDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create identity repository: %v", err)
	}

	ownerID, groupID, companyID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	memberEmail := "direct-member-" + uuid.NewString() + "@example.test"
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash)
		VALUES ($1, 'Integration Owner', $2, 'unused-test-hash')
	`, ownerID, "owner-"+ownerID+"@example.test"); err != nil {
		t.Fatalf("create integration owner: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO company_groups (id, name) VALUES ($1, $2)
	`, groupID, "Member test group "+groupID); err != nil {
		t.Fatalf("create integration group: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO companies (id, group_id, name, base_currency)
		VALUES ($1, $2, $3, 'USD')
	`, companyID, groupID, "Member test company "+companyID); err != nil {
		t.Fatalf("create integration company: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role) VALUES ($1, $2, 'owner')
	`, companyID, ownerID); err != nil {
		t.Fatalf("create integration owner membership: %v", err)
	}
	service, err := NewMemberService(repository)
	if err != nil {
		t.Fatalf("create member service: %v", err)
	}
	initialPassword := "integration initial member passphrase"
	member, err := service.CreateMember(ctx, ownerID, companyID, MemberCreate{
		FullName: "Direct Member", Email: memberEmail, Role: "agent",
		Password: initialPassword, PasswordChangeRequired: true,
	})
	if err != nil {
		t.Fatalf("create direct member: %v", err)
	}
	if !member.PasswordChangeRequired || member.Status != "active" || member.Role != "agent" {
		t.Fatalf("created member security and role state = %#v", member)
	}
	if _, err := service.CreateMember(ctx, ownerID, companyID, MemberCreate{
		FullName: "Duplicate Member", Email: memberEmail, Role: "agent",
		Password: "integration duplicate member passphrase",
	}); !errors.Is(err, ErrAccountExists) {
		t.Fatalf("duplicate account error = %v", err)
	}

	user, err := repository.FindUserByLogin(ctx, memberEmail)
	if err != nil || user.ID != member.UserID || !user.PasswordChangeRequired {
		t.Fatalf("created account state = %#v, error=%v", user, err)
	}
	valid, err := auth.VerifyPassword(initialPassword, user.PasswordHash)
	if err != nil || !valid {
		t.Fatalf("created password hash verification: valid=%t error=%v", valid, err)
	}

	got, err := service.GetMember(ctx, companyID, member.UserID)
	if err != nil || got.Email != memberEmail || !got.PasswordChangeRequired {
		t.Fatalf("read direct member: member=%#v error=%v", got, err)
	}
	sessions, err := NewSessionManager(repository)
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	initialSession, err := sessions.Create(ctx, member.UserID, "Integration browser", "test", false)
	if err != nil {
		t.Fatalf("create forced-password session: %v", err)
	}
	resolvedSession, err := sessions.Resolve(ctx, initialSession.AccessToken)
	if err != nil || !resolvedSession.PasswordChangeRequired {
		t.Fatalf("resolved forced-password session = %#v, error=%v", resolvedSession, err)
	}

	name := "Updated Direct Member"
	managerRole := "manager"
	updated, err := service.UpdateMember(ctx, ownerID, companyID, member.UserID, MemberUpdate{
		FullName: &name, Role: &managerRole,
	})
	if err != nil || updated.FullName != name || updated.Role != managerRole {
		t.Fatalf("update direct member: member=%#v error=%v", updated, err)
	}

	temporaryPassword := "integration replacement passphrase"
	if err := service.SetMemberPassword(
		ctx, ownerID, companyID, member.UserID, temporaryPassword, true,
	); err != nil {
		t.Fatalf("reset member password: %v", err)
	}
	if _, err := sessions.Resolve(ctx, initialSession.AccessToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("member reset did not revoke the existing session: %v", err)
	}
	forcedSession, err := sessions.Create(ctx, member.UserID, "Integration browser", "test", false)
	if err != nil || !forcedSession.Session.PasswordChangeRequired {
		t.Fatalf("new forced-password session = %#v, error=%v", forcedSession, err)
	}
	authService, err := NewAuthService(repository, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	accountService, err := NewAccountService(
		repository, authService, false, nil, "https://sweetlife.example",
	)
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}
	if err := accountService.ChangePassword(
		ctx, member.UserID, temporaryPassword, "integration final member passphrase",
		forcedSession.Session.ID, "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("complete required password change: %v", err)
	}
	user, err = repository.FindUserByLogin(ctx, memberEmail)
	if err != nil || user.PasswordChangeRequired {
		t.Fatalf("changed password account state = %#v, error=%v", user, err)
	}
	valid, err = auth.VerifyPassword("integration final member passphrase", user.PasswordHash)
	if err != nil || !valid {
		t.Fatalf("changed password hash verification: valid=%t error=%v", valid, err)
	}
	if err := service.SetMemberPassword(
		ctx, ownerID, companyID, member.UserID, "integration owner set password", false,
	); err != nil {
		t.Fatalf("set member password without forced change: %v", err)
	}
	user, err = repository.FindUserByLogin(ctx, memberEmail)
	if err != nil || user.PasswordChangeRequired {
		t.Fatalf("owner-set password account state = %#v, error=%v", user, err)
	}
	valid, err = auth.VerifyPassword("integration owner set password", user.PasswordHash)
	if err != nil || !valid {
		t.Fatalf("owner-set password hash verification: valid=%t error=%v", valid, err)
	}

	// A platform administrator's password is not a company owner's to set.
	setPlatformRole := func(role string) {
		if _, err := pool.Exec(ctx, `UPDATE users SET platform_role = $2 WHERE id = $1`, member.UserID, role); err != nil {
			t.Fatalf("set platform role: %v", err)
		}
	}
	var originalRole string
	if err := pool.QueryRow(ctx, `SELECT platform_role::text FROM users WHERE id = $1`, member.UserID).Scan(&originalRole); err != nil {
		t.Fatalf("read platform role: %v", err)
	}
	setPlatformRole("super_admin")
	if err := service.SetMemberPassword(
		ctx, ownerID, companyID, member.UserID, "integration takeover attempt", false,
	); !errors.Is(err, ErrForbidden) {
		t.Fatalf("owner set a Super Admin password: %v", err)
	}
	setPlatformRole(originalRole)

	superAdminID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash, platform_role)
		VALUES ($1, 'Integration Super Admin', $2, 'unused-test-hash', 'super_admin')
	`, superAdminID, "super-admin-"+superAdminID+"@example.test"); err != nil {
		t.Fatalf("create integration Super Admin: %v", err)
	}
	directory, err := service.ListAdminCompanies(ctx, AdminCompanyQuery{
		Page: httpapi.PageQuery{Limit: 10}, Search: "Member test company " + companyID,
	})
	if err != nil || len(directory.Items) != 1 || directory.Items[0].CompanyID != companyID {
		t.Fatalf("list companies for Super Admin: page=%#v error=%v", directory, err)
	}

	adminMember, err := service.CreateMember(ctx, superAdminID, companyID, MemberCreate{
		FullName: "Super Admin Created Member",
		Email:    "admin-created-" + uuid.NewString() + "@example.test",
		Role:     "agent",
		Password: "integration admin-created member password",
	})
	if err != nil {
		t.Fatalf("Super Admin creates company member: %v", err)
	}
	managerRole = "manager"
	updated, err = service.UpdateMember(ctx, superAdminID, companyID, adminMember.UserID, MemberUpdate{
		Role: &managerRole,
	})
	if err != nil || updated.Role != managerRole {
		t.Fatalf("Super Admin updates company member: member=%#v error=%v", updated, err)
	}
	if err := service.SetMemberPassword(
		ctx, superAdminID, companyID, adminMember.UserID, "integration admin reset password", true,
	); err != nil {
		t.Fatalf("Super Admin resets company member password: %v", err)
	}

	ordinaryUserID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash)
		VALUES ($1, 'Unprivileged Platform User', $2, 'unused-test-hash')
	`, ordinaryUserID, "ordinary-user-"+ordinaryUserID+"@example.test"); err != nil {
		t.Fatalf("create ordinary integration user: %v", err)
	}
	if _, err := service.CreateMember(ctx, ordinaryUserID, companyID, MemberCreate{
		FullName: "Unauthorized Member",
		Email:    "unauthorized-" + uuid.NewString() + "@example.test",
		Role:     "agent",
		Password: "integration unauthorized member password",
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ordinary user without company membership authorization error = %v", err)
	}
}

func openIntegrationTestDatabase(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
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
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("connect to isolated PostgreSQL test database")
	}
	t.Cleanup(pool.Close)
	if _, err := db.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("apply schema to isolated PostgreSQL test database: %v", err)
	}
	return ctx, pool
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
