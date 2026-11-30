package identity

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
)

const recentAuthenticationWindow = 5 * time.Minute

func (service *AccountService) StartMFAEnrollment(
	ctx context.Context,
	userID, currentPassword string,
	sessionCreatedAt time.Time,
	clientAddress string,
) (TOTPEnrollment, error) {
	user, err := service.reauthenticateMFA(ctx, userID, currentPassword, sessionCreatedAt, clientAddress)
	if err != nil {
		return TOTPEnrollment{}, err
	}
	if user.MFAEnabled {
		return TOTPEnrollment{}, ErrMFAEnrollmentConflict
	}
	if len(service.authService.mfaKey) != 32 {
		return TOTPEnrollment{}, ErrMFAUnavailable
	}

	secret, err := auth.NewTOTPSecret()
	if err != nil {
		return TOTPEnrollment{}, err
	}
	encrypted, err := auth.EncryptTOTPSecret(service.authService.mfaKey, secret)
	if err != nil {
		return TOTPEnrollment{}, err
	}
	if err := service.authService.store.SavePendingTOTP(ctx, user.ID, encrypted); err != nil {
		return TOTPEnrollment{}, err
	}

	label := "Sweet Life"
	if user.Email != "" {
		label += ":" + user.Email
	}
	provisioning := url.URL{Scheme: "otpauth", Host: "totp", Path: label}
	provisioning.RawQuery = url.Values{
		"secret":    {secret},
		"issuer":    {"Sweet Life"},
		"algorithm": {"SHA1"},
		"digits":    {"6"},
		"period":    {"30"},
	}.Encode()
	return TOTPEnrollment{Secret: secret, ProvisioningURI: provisioning.String()}, nil
}

func (service *AccountService) ConfirmMFAEnrollment(
	ctx context.Context,
	userID, code, clientAddress string,
) ([]string, error) {
	user, err := service.authService.store.FindUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.MFAEnabled || len(service.authService.mfaKey) != 32 {
		if user.MFAEnabled {
			return nil, ErrMFAEnrollmentConflict
		}
		return nil, ErrMFAUnavailable
	}
	allowed, err := service.authService.AllowMFAAttempt(ctx, user.ID, clientAddress)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrRateLimited
	}
	if !isSixDigitOTP(code) {
		return nil, ErrInvalidMFA
	}
	_, pendingSecretEnc, err := service.authService.store.GetTOTPSecrets(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if len(pendingSecretEnc) == 0 {
		return nil, ErrMFAEnrollmentConflict
	}
	secret, err := auth.DecryptTOTPSecret(service.authService.mfaKey, pendingSecretEnc)
	if err != nil {
		return nil, err
	}
	if !auth.VerifyTOTP(secret, code, service.authService.now()) {
		return nil, ErrInvalidMFA
	}

	recoveryCodes, recoveryHashes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if err := service.authService.store.EnableAccountMFA(
		ctx, user.ID, pendingSecretEnc, recoveryHashes,
	); err != nil {
		return nil, err
	}
	return recoveryCodes, nil
}

func (service *AccountService) DisableMFA(
	ctx context.Context,
	userID, currentPassword, code string,
	sessionCreatedAt time.Time,
	clientAddress string,
) error {
	user, err := service.reauthenticateMFA(ctx, userID, currentPassword, sessionCreatedAt, clientAddress)
	if err != nil {
		return err
	}
	if !user.MFAEnabled {
		return nil
	}
	if len(service.authService.mfaKey) != 32 {
		return ErrMFAUnavailable
	}
	allowed, err := service.authService.AllowMFAAttempt(ctx, user.ID, clientAddress)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrRateLimited
	}
	activeSecretEnc, _, err := service.authService.store.GetTOTPSecrets(ctx, user.ID)
	if err != nil {
		return err
	}
	secret, err := auth.DecryptTOTPSecret(service.authService.mfaKey, activeSecretEnc)
	if err != nil {
		return err
	}
	valid := isSixDigitOTP(code) && auth.VerifyTOTP(secret, code, service.authService.now())
	if !valid {
		recoveryHash := hashRecoveryCode(code)
		if recoveryHash != nil {
			valid, err = service.authService.store.ConsumeRecoveryCode(ctx, user.ID, recoveryHash)
			if err != nil {
				return err
			}
		}
	}
	if !valid {
		return ErrInvalidMFA
	}
	return service.authService.store.DisableAccountMFA(ctx, user.ID)
}

func (service *AccountService) SetMFAEmailBackup(
	ctx context.Context,
	userID, currentPassword string,
	enabled bool,
	sessionCreatedAt time.Time,
	clientAddress string,
) (MFAAccountSettings, error) {
	user, err := service.reauthenticateMFA(ctx, userID, currentPassword, sessionCreatedAt, clientAddress)
	if err != nil {
		return MFAAccountSettings{}, err
	}
	if user.PlatformRole != "super_admin" {
		return MFAAccountSettings{}, ErrForbidden
	}
	if enabled {
		if !user.MFAEnabled {
			return MFAAccountSettings{}, ErrForbidden
		}
		settings, err := service.authService.store.GetMFAAccountSettings(ctx, user.ID)
		if err != nil {
			return MFAAccountSettings{}, err
		}
		if !settings.EmailBackupAvailable {
			return MFAAccountSettings{}, ErrMFAEmailUnavailable
		}
	}
	if err := service.authService.store.SetMFAEmailBackup(ctx, user.ID, enabled); err != nil {
		return MFAAccountSettings{}, err
	}
	return service.authService.store.GetMFAAccountSettings(ctx, user.ID)
}

func (service *AccountService) reauthenticateMFA(
	ctx context.Context,
	userID, currentPassword string,
	sessionCreatedAt time.Time,
	clientAddress string,
) (User, error) {
	if userID == "" {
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

	if user.PasswordHash == "" {
		age := service.authService.now().Sub(sessionCreatedAt)
		if sessionCreatedAt.IsZero() || age < 0 || age > recentAuthenticationWindow {
			return User{}, ErrRecentAuthentication
		}
		return user, nil
	}
	if currentPassword == "" {
		return User{}, ErrInvalidCredentials
	}
	valid, err := auth.VerifyPassword(currentPassword, user.PasswordHash)
	if err != nil {
		return User{}, err
	}
	if !valid {
		return User{}, ErrInvalidCredentials
	}
	return user, nil
}

func (service *AuthService) AllowMFAAttempt(ctx context.Context, userID, clientAddress string) (bool, error) {
	return service.allowAccountSecurityAttempt(
		ctx, "mfa_management", strings.TrimSpace(userID), clientAddress,
	)
}
