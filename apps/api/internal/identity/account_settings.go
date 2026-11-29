package identity

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/email"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/notifications"
)

func (service *AccountService) UpdateProfile(ctx context.Context, userID, fullName string) error {
	fullName = strings.TrimSpace(fullName)
	if userID == "" || !utf8.ValidString(fullName) || fullName == "" || utf8.RuneCountInString(fullName) > 160 {
		return ErrInvalidAccount
	}
	return service.store.UpdateProfile(ctx, userID, fullName)
}

func (service *AccountService) ChangePassword(
	ctx context.Context,
	userID, currentPassword, newPassword, currentSessionID, clientAddress string,
) error {
	if currentSessionID == "" {
		return ErrInvalidAccount
	}
	if err := auth.ValidatePassword(newPassword); err != nil {
		return err
	}
	user, err := service.reauthenticate(ctx, userID, currentPassword, clientAddress)
	if err != nil {
		return err
	}
	reused, err := auth.VerifyPassword(newPassword, user.PasswordHash)
	if err != nil {
		return fmt.Errorf("verify new account password: %w", err)
	}
	if reused {
		return ErrPasswordReused
	}
	passwordHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash new account password: %w", err)
	}

	recipient, sealedPayload, idempotencyKey, err := service.passwordChangeNotice(user)
	if err != nil {
		return err
	}
	return service.store.ChangePassword(
		ctx, userID, user.PasswordHash, passwordHash, currentSessionID,
		recipient, sealedPayload, idempotencyKey,
	)
}

func (service *AccountService) RequestEmailChange(
	ctx context.Context,
	userID, currentPassword, newEmail, clientAddress string,
) error {
	if !service.emailEnabled || service.payloadCipher == nil {
		return ErrEmailUnavailable
	}
	newEmail = strings.ToLower(strings.TrimSpace(newEmail))
	if !validEmail(newEmail) {
		return ErrInvalidAccount
	}
	user, err := service.reauthenticate(ctx, userID, currentPassword, clientAddress)
	if err != nil {
		return err
	}
	if strings.EqualFold(user.Email, newEmail) {
		return ErrInvalidAccount
	}

	token, tokenHash, err := auth.NewOpaqueToken()
	if err != nil {
		return fmt.Errorf("generate email change token: %w", err)
	}
	verificationData := email.TemplateData{
		Name:      user.FullName,
		ActionURL: service.appBaseURL + "/verify-email-change#token=" + url.QueryEscape(token),
	}
	verificationPayload, verificationKey, err := service.sealEmail(
		"email_change_verification", newEmail, "email-change-verify:", verificationData,
	)
	if err != nil {
		return err
	}

	var oldNoticePayload []byte
	var oldNoticeKey string
	if user.Email != "" {
		oldNoticeData := email.TemplateData{
			Name:  user.FullName,
			Event: "A request was made to change your Sweet Life account email to " + newEmail + ".",
		}
		oldNoticePayload, oldNoticeKey, err = service.sealEmail(
			"security_notice", user.Email, "email-change-notice:", oldNoticeData,
		)
		if err != nil {
			return err
		}
	}
	return service.store.CreateEmailChange(
		ctx, userID, user.Email, newEmail, tokenHash[:], service.now().Add(30*time.Minute),
		verificationPayload, verificationKey, oldNoticePayload, oldNoticeKey,
	)
}

func (service *AccountService) RequestEmailVerification(
	ctx context.Context,
	userID, currentPassword, clientAddress string,
) error {
	if !service.emailEnabled || service.payloadCipher == nil {
		return ErrEmailUnavailable
	}
	if len(service.authService.mfaKey) != 32 {
		return ErrMFAUnavailable
	}
	user, err := service.reauthenticate(ctx, userID, currentPassword, clientAddress)
	if err != nil {
		return err
	}
	if !validEmail(user.Email) {
		return ErrInvalidAccount
	}

	token, tokenHash, err := auth.NewOpaqueToken()
	if err != nil {
		return fmt.Errorf("generate email verification token: %w", err)
	}
	code, err := newSixDigitCode()
	if err != nil {
		return fmt.Errorf("generate email verification code: %w", err)
	}
	codeHash := service.authService.hashEmailVerificationCode(tokenHash[:], code)
	verificationData := email.TemplateData{
		Name:      user.FullName,
		ActionURL: service.appBaseURL + "/verify-email#token=" + url.QueryEscape(token),
		Code:      code,
	}
	verificationKey := "email-verification:" + hex.EncodeToString(tokenHash[:])
	verificationPayload, err := service.sealEmailWithIdempotencyKey(
		"email_verification", user.Email, verificationKey, verificationData,
	)
	if err != nil {
		return err
	}
	return service.store.CreateEmailVerification(
		ctx, user.ID, user.Email, tokenHash[:], codeHash, service.now().Add(10*time.Minute),
		verificationPayload, verificationKey,
	)
}

func (service *AccountService) VerifyEmailCode(
	ctx context.Context,
	userID, code, clientAddress string,
) error {
	if len(service.authService.mfaKey) != 32 {
		return ErrMFAUnavailable
	}
	if userID == "" || !isEmailMFAOTP(code) {
		return ErrEmailVerificationInvalid
	}
	user, err := service.authService.store.FindUserByID(ctx, userID)
	if err != nil {
		return err
	}
	allowed, err := service.authService.AllowEmailVerificationAttempt(
		ctx, "email-verification-code:"+user.ID, clientAddress,
	)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrRateLimited
	}
	challengeHash, err := service.store.GetEmailVerificationChallenge(ctx, userID)
	if err != nil {
		return err
	}
	codeHash := service.authService.hashEmailVerificationCode(challengeHash, code)
	valid, err := service.store.ConsumeEmailVerificationCode(
		ctx, userID, challengeHash, codeHash,
	)
	if err != nil {
		return err
	}
	if !valid {
		return ErrEmailVerificationInvalid
	}
	return nil
}

func (service *AccountService) CompleteEmailVerification(
	ctx context.Context,
	token, clientAddress string,
) error {
	tokenHash, err := auth.HashOpaqueToken(token)
	if err != nil {
		return ErrEmailVerificationInvalid
	}
	identifier := "email-verification-link:" + hex.EncodeToString(tokenHash[:])
	allowed, err := service.authService.AllowEmailVerificationAttempt(ctx, identifier, clientAddress)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrRateLimited
	}
	return service.store.CompleteEmailVerification(ctx, tokenHash[:])
}

func (service *AccountService) CompleteEmailChange(
	ctx context.Context,
	token, clientAddress string,
) error {
	tokenHash, err := auth.HashOpaqueToken(token)
	if err != nil {
		return ErrEmailChangeInvalid
	}
	identifier := "email-change-verify:" + hex.EncodeToString(tokenHash[:])
	allowed, err := service.authService.AllowRecoveryAttempt(ctx, identifier, clientAddress)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrRateLimited
	}
	return service.store.CompleteEmailChange(ctx, tokenHash[:])
}

func (service *AccountService) reauthenticate(
	ctx context.Context,
	userID, currentPassword, clientAddress string,
) (User, error) {
	if userID == "" || currentPassword == "" {
		return User{}, ErrInvalidAccount
	}
	user, err := service.authService.store.FindUserByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	identifier := user.Email
	if identifier == "" {
		identifier = user.ID
	}
	allowed, err := service.authService.AllowReauthenticationAttempt(ctx, identifier, clientAddress)
	if err != nil {
		return User{}, err
	}
	if !allowed {
		return User{}, ErrRateLimited
	}
	valid, err := auth.VerifyPassword(currentPassword, user.PasswordHash)
	if err != nil {
		return User{}, fmt.Errorf("verify current account password: %w", err)
	}
	if !valid {
		return User{}, ErrInvalidCredentials
	}
	return user, nil
}

func (service *AccountService) passwordChangeNotice(
	user User,
) (string, []byte, string, error) {
	if !service.emailEnabled || service.payloadCipher == nil || user.Email == "" {
		return "", nil, "", nil
	}
	data := email.TemplateData{
		Name:  user.FullName,
		Event: "Your Sweet Life account password was changed.",
	}
	sealedPayload, idempotencyKey, err := service.sealEmail(
		"security_notice", user.Email, "password-change:", data,
	)
	if err != nil {
		return "", nil, "", err
	}
	return user.Email, sealedPayload, idempotencyKey, nil
}

func (service *AccountService) sealEmail(
	templateKey, recipient, idempotencyPrefix string,
	data email.TemplateData,
) ([]byte, string, error) {
	_, tokenHash, err := auth.NewOpaqueToken()
	if err != nil {
		return nil, "", fmt.Errorf("generate email notification key: %w", err)
	}
	idempotencyKey := idempotencyPrefix + hex.EncodeToString(tokenHash[:])
	sealedPayload, err := service.sealEmailWithIdempotencyKey(
		templateKey, recipient, idempotencyKey, data,
	)
	if err != nil {
		return nil, "", err
	}
	return sealedPayload, idempotencyKey, nil
}

func (service *AccountService) sealEmailWithIdempotencyKey(
	templateKey, recipient, idempotencyKey string,
	data email.TemplateData,
) ([]byte, error) {
	if _, err := email.RenderTemplate(templateKey, recipient, data); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("encode email notification: %w", err)
	}
	sealedPayload, err := service.payloadCipher.Seal(payload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: templateKey,
		RecipientEmail: recipient, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, err
	}
	return sealedPayload, nil
}
