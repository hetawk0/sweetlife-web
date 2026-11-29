package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
)

var (
	ErrInvalidMFA           = errors.New("invalid MFA challenge")
	ErrMFAUnavailable       = errors.New("MFA is not configured on this server")
	ErrRateLimited          = errors.New("authentication rate limit exceeded")
	ErrRateLimitUnavailable = errors.New("authentication rate limiting is not configured")
)

type AuthenticatorStore interface {
	FindUserByLogin(context.Context, string) (User, error)
	FindUserByID(context.Context, string) (User, error)
	AllowLoginAttempt(context.Context, [][]byte, time.Duration, int, time.Duration) (bool, error)
	RequiresMFA(context.Context, string) (bool, error)
	CreateChallenge(context.Context, string, ChallengePurpose, []byte, time.Time) error
	FindChallenge(context.Context, []byte) (Challenge, error)
	GetMFAEmailOptions(context.Context, []byte) (MFAEmailOptions, error)
	QueueMFAEmailCode(context.Context, []byte, []byte, string) (bool, error)
	ConsumeMFAEmailCode(context.Context, []byte, []byte) (bool, error)
	IncrementChallengeAttempts(context.Context, []byte) error
	ConsumeChallenge(context.Context, []byte) error
	SavePendingTOTP(context.Context, string, []byte) error
	EnableMFA(context.Context, string, []byte, []byte, [][]byte) error
	ConsumeRecoveryCode(context.Context, string, []byte) (bool, error)
}

type GoogleAuthenticatorStore interface {
	FindUserByEmail(context.Context, string) (User, error)
	FindUserByGoogleSubject(context.Context, string) (User, error)
	LinkGoogleIdentity(context.Context, string, auth.GoogleIdentity) error
	AcceptGoogleInvitation(context.Context, []byte, auth.GoogleIdentity) (AcceptedInvitation, error)
	AcceptInvitation(context.Context, []byte, string, string, string) (AcceptedInvitation, error)
}

type AuthService struct {
	store        AuthenticatorStore
	sessions     *SessionManager
	mfaKey       []byte
	rateLimitKey []byte
	dummyHash    string
	now          func() time.Time
}

type LoginResult struct {
	Session   *SessionCredentials `json:"session,omitempty"`
	Challenge string              `json:"challenge,omitempty"`
	NextStep  string              `json:"nextStep,omitempty"`
}

type TOTPEnrollment struct {
	Secret          string `json:"secret"`
	ProvisioningURI string `json:"provisioningUri"`
}

type MFAConfirmation struct {
	Session       SessionCredentials `json:"session"`
	RecoveryCodes []string           `json:"recoveryCodes"`
}

func NewAuthService(store AuthenticatorStore, sessions *SessionManager, mfaKey, rateLimitKey []byte) (*AuthService, error) {
	if store == nil || sessions == nil {
		return nil, errors.New("authentication store and session manager are required")
	}
	dummyHash, err := auth.HashPassword("SweetLife invalid credential sentinel")
	if err != nil {
		return nil, fmt.Errorf("prepare password verifier: %w", err)
	}
	return &AuthService{
		store:        store,
		sessions:     sessions,
		mfaKey:       append([]byte(nil), mfaKey...),
		rateLimitKey: append([]byte(nil), rateLimitKey...),
		dummyHash:    dummyHash,
		now:          time.Now,
	}, nil
}

func (service *AuthService) Login(
	ctx context.Context,
	identifier, password, deviceName, userAgent, clientAddress string,
) (LoginResult, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" || password == "" || len(identifier) > 320 || len(password) > 1024 {
		return LoginResult{}, ErrInvalidCredentials
	}
	if len(service.rateLimitKey) != 32 {
		return LoginResult{}, ErrRateLimitUnavailable
	}
	allowed, err := service.store.AllowLoginAttempt(
		ctx, service.loginBuckets(identifier, clientAddress), 15*time.Minute, 10, 15*time.Minute,
	)
	if err != nil {
		return LoginResult{}, err
	}
	if !allowed {
		return LoginResult{}, ErrRateLimited
	}

	user, err := service.store.FindUserByLogin(ctx, identifier)
	if errors.Is(err, ErrInvalidCredentials) {
		_, _ = auth.VerifyPassword(password, service.dummyHash)
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, err
	}

	hash := user.PasswordHash
	if hash == "" {
		hash = service.dummyHash
	}
	validPassword, verifyErr := auth.VerifyPassword(password, hash)
	if verifyErr != nil || !validPassword || !user.IsActive {
		return LoginResult{}, ErrInvalidCredentials
	}

	mfaRequired, err := service.store.RequiresMFA(ctx, user.ID)
	if err != nil {
		return LoginResult{}, err
	}
	if mfaRequired || user.MFAEnabled {
		if len(service.mfaKey) != 32 {
			return LoginResult{}, ErrMFAUnavailable
		}
		purpose := ChallengeMFAlogin
		nextStep := "verify_mfa"
		if !user.MFAEnabled {
			purpose = ChallengeMFAEnrollment
			nextStep = "enroll_mfa"
		}
		challenge, err := service.createChallenge(ctx, user.ID, purpose)
		if err != nil {
			return LoginResult{}, err
		}
		return LoginResult{Challenge: challenge, NextStep: nextStep}, nil
	}

	session, err := service.sessions.Create(ctx, user.ID, deviceName, userAgent, false)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Session: &session}, nil
}

func (service *AuthService) LoginWithGoogle(
	ctx context.Context,
	identity auth.GoogleIdentity,
	invitationToken, deviceName, userAgent, clientAddress string,
) (LoginResult, error) {
	if !identity.EmailVerified || identity.Subject == "" || identity.Email == "" {
		return LoginResult{}, ErrInvalidCredentials
	}
	if len(service.rateLimitKey) != 32 {
		return LoginResult{}, ErrRateLimitUnavailable
	}
	allowed, err := service.store.AllowLoginAttempt(
		ctx, service.loginBuckets(identity.Email, clientAddress), 15*time.Minute, 10, 15*time.Minute,
	)
	if err != nil {
		return LoginResult{}, err
	}
	if !allowed {
		return LoginResult{}, ErrRateLimited
	}
	googleStore, ok := service.store.(GoogleAuthenticatorStore)
	if !ok {
		return LoginResult{}, errors.New("Google identity storage is unavailable")
	}

	user, err := googleStore.FindUserByGoogleSubject(ctx, identity.Subject)
	invitationAccepted := false
	if errors.Is(err, ErrNotFound) {
		user, err = googleStore.FindUserByEmail(ctx, identity.Email)
		switch {
		case err == nil:
			if !user.IsActive {
				return LoginResult{}, ErrInvalidCredentials
			}
			if err := googleStore.LinkGoogleIdentity(ctx, user.ID, identity); err != nil {
				if !errors.Is(err, ErrGoogleIdentityLinked) {
					return LoginResult{}, err
				}
				linkedUser, lookupErr := googleStore.FindUserByGoogleSubject(ctx, identity.Subject)
				if lookupErr != nil || linkedUser.ID != user.ID {
					return LoginResult{}, ErrInvalidCredentials
				}
			}
		case errors.Is(err, ErrNotFound):
			if invitationToken == "" {
				return LoginResult{}, ErrInvitationRequired
			}
			tokenHash, hashErr := auth.HashOpaqueToken(invitationToken)
			if hashErr != nil {
				return LoginResult{}, ErrInvitationInvalid
			}
			if identity.Name == "" {
				identity.Name = identity.Email
			}
			accepted, acceptErr := googleStore.AcceptGoogleInvitation(ctx, tokenHash[:], identity)
			if acceptErr != nil {
				return LoginResult{}, acceptErr
			}
			user = accepted.User
			invitationAccepted = true
		default:
			return LoginResult{}, err
		}
	} else if err != nil {
		return LoginResult{}, err
	}
	if !user.IsActive {
		return LoginResult{}, ErrInvalidCredentials
	}
	if invitationToken != "" && !invitationAccepted {
		tokenHash, hashErr := auth.HashOpaqueToken(invitationToken)
		if hashErr != nil {
			return LoginResult{}, ErrInvitationInvalid
		}
		if _, err := googleStore.AcceptInvitation(ctx, tokenHash[:], user.ID, "", ""); err != nil {
			return LoginResult{}, err
		}
	}

	mfaRequired, err := service.store.RequiresMFA(ctx, user.ID)
	if err != nil {
		return LoginResult{}, err
	}
	if mfaRequired || user.MFAEnabled {
		if len(service.mfaKey) != 32 {
			return LoginResult{}, ErrMFAUnavailable
		}
		purpose := ChallengeMFAlogin
		nextStep := "verify_mfa"
		if !user.MFAEnabled {
			purpose = ChallengeMFAEnrollment
			nextStep = "enroll_mfa"
		}
		challenge, err := service.createChallenge(ctx, user.ID, purpose)
		if err != nil {
			return LoginResult{}, err
		}
		return LoginResult{Challenge: challenge, NextStep: nextStep}, nil
	}
	session, err := service.sessions.Create(ctx, user.ID, deviceName, userAgent, false)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Session: &session}, nil
}

func (service *AuthService) loginBuckets(identifier, remoteAddr string) [][]byte {
	return service.rateLimitBuckets("login", identifier, remoteAddr)
}

func (service *AuthService) rateLimitBuckets(scope, identifier, remoteAddr string) [][]byte {
	address := remoteAddr
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		address = host
	}
	if ip := net.ParseIP(address); ip != nil {
		address = ip.String()
	}
	identifier = strings.ToLower(strings.TrimSpace(identifier))
	return [][]byte{
		service.rateLimitBucket(scope+":identifier", identifier),
		service.rateLimitBucket(scope+":address", address),
	}
}

func (service *AuthService) AllowRecoveryAttempt(ctx context.Context, identifier, clientAddress string) (bool, error) {
	return service.allowAccountSecurityAttempt(ctx, "password_reset", identifier, clientAddress)
}

func (service *AuthService) AllowReauthenticationAttempt(
	ctx context.Context,
	identifier, clientAddress string,
) (bool, error) {
	return service.allowAccountSecurityAttempt(ctx, "account_reauthentication", identifier, clientAddress)
}

func (service *AuthService) AllowEmailVerificationAttempt(
	ctx context.Context,
	identifier, clientAddress string,
) (bool, error) {
	return service.allowAccountSecurityAttempt(ctx, "email_verification", identifier, clientAddress)
}

func (service *AuthService) allowAccountSecurityAttempt(
	ctx context.Context,
	scope, identifier, clientAddress string,
) (bool, error) {
	if len(service.rateLimitKey) != 32 {
		return false, ErrRateLimitUnavailable
	}
	return service.store.AllowLoginAttempt(
		ctx, service.rateLimitBuckets(scope, identifier, clientAddress), time.Hour, 5, time.Hour,
	)
}

func (service *AuthService) rateLimitBucket(kind, value string) []byte {
	mac := hmac.New(sha256.New, service.rateLimitKey)
	_, _ = mac.Write([]byte(kind))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

func (service *AuthService) StartMFAEnrollment(ctx context.Context, challengeToken string) (TOTPEnrollment, error) {
	challengeHash, err := auth.HashOpaqueToken(challengeToken)
	if err != nil {
		return TOTPEnrollment{}, ErrUnauthenticated
	}
	challenge, err := service.store.FindChallenge(ctx, challengeHash[:])
	if err != nil {
		return TOTPEnrollment{}, err
	}
	if challenge.Purpose != ChallengeMFAEnrollment {
		return TOTPEnrollment{}, ErrForbidden
	}
	if len(service.mfaKey) != 32 {
		return TOTPEnrollment{}, ErrMFAUnavailable
	}

	user, err := service.store.FindUserByID(ctx, challenge.UserID)
	if err != nil {
		return TOTPEnrollment{}, err
	}
	secret, err := auth.NewTOTPSecret()
	if err != nil {
		return TOTPEnrollment{}, err
	}
	encrypted, err := auth.EncryptTOTPSecret(service.mfaKey, secret)
	if err != nil {
		return TOTPEnrollment{}, err
	}
	if err := service.store.SavePendingTOTP(ctx, challenge.UserID, encrypted); err != nil {
		return TOTPEnrollment{}, err
	}

	label := "Sweet Life"
	if user.Email != "" {
		label += ":" + user.Email
	}
	provisioning := url.URL{
		Scheme: "otpauth",
		Host:   "totp",
		Path:   label,
	}
	query := url.Values{
		"secret":    {secret},
		"issuer":    {"Sweet Life"},
		"algorithm": {"SHA1"},
		"digits":    {"6"},
		"period":    {"30"},
	}
	provisioning.RawQuery = query.Encode()
	return TOTPEnrollment{Secret: secret, ProvisioningURI: provisioning.String()}, nil
}

func (service *AuthService) ConfirmMFAEnrollment(
	ctx context.Context,
	challengeToken, code, deviceName, userAgent string,
) (MFAConfirmation, error) {
	challengeHash, err := auth.HashOpaqueToken(challengeToken)
	if err != nil {
		return MFAConfirmation{}, ErrUnauthenticated
	}
	challenge, err := service.store.FindChallenge(ctx, challengeHash[:])
	if err != nil {
		return MFAConfirmation{}, err
	}
	if challenge.Purpose != ChallengeMFAEnrollment || len(challenge.PendingTOTPSecretEnc) == 0 {
		return MFAConfirmation{}, ErrForbidden
	}
	secret, err := auth.DecryptTOTPSecret(service.mfaKey, challenge.PendingTOTPSecretEnc)
	if err != nil {
		return MFAConfirmation{}, err
	}
	if !auth.VerifyTOTP(secret, code, service.now()) {
		if err := service.store.IncrementChallengeAttempts(ctx, challengeHash[:]); err != nil {
			return MFAConfirmation{}, err
		}
		return MFAConfirmation{}, ErrInvalidMFA
	}

	recoveryCodes, recoveryHashes, err := newRecoveryCodes()
	if err != nil {
		return MFAConfirmation{}, err
	}
	if err := service.store.EnableMFA(
		ctx, challenge.UserID, challengeHash[:], challenge.PendingTOTPSecretEnc, recoveryHashes,
	); err != nil {
		return MFAConfirmation{}, err
	}
	session, err := service.sessions.Create(ctx, challenge.UserID, deviceName, userAgent, true)
	if err != nil {
		return MFAConfirmation{}, err
	}
	return MFAConfirmation{Session: session, RecoveryCodes: recoveryCodes}, nil
}

func (service *AuthService) VerifyMFA(
	ctx context.Context,
	challengeToken, code, deviceName, userAgent string,
) (SessionCredentials, error) {
	challengeHash, err := auth.HashOpaqueToken(challengeToken)
	if err != nil {
		return SessionCredentials{}, ErrUnauthenticated
	}
	challenge, err := service.store.FindChallenge(ctx, challengeHash[:])
	if err != nil {
		return SessionCredentials{}, err
	}
	if challenge.Purpose != ChallengeMFAlogin || len(challenge.TOTPSecretEnc) == 0 {
		return SessionCredentials{}, ErrForbidden
	}
	secret, err := auth.DecryptTOTPSecret(service.mfaKey, challenge.TOTPSecretEnc)
	if err != nil {
		return SessionCredentials{}, err
	}
	valid := auth.VerifyTOTP(secret, code, service.now())
	if !valid {
		recoveryHash := hashRecoveryCode(code)
		if recoveryHash != nil {
			valid, err = service.store.ConsumeRecoveryCode(ctx, challenge.UserID, recoveryHash)
			if err != nil {
				return SessionCredentials{}, err
			}
		}
	}
	if !valid {
		if err := service.store.IncrementChallengeAttempts(ctx, challengeHash[:]); err != nil {
			return SessionCredentials{}, err
		}
		return SessionCredentials{}, ErrInvalidMFA
	}
	if err := service.store.ConsumeChallenge(ctx, challengeHash[:]); err != nil {
		return SessionCredentials{}, err
	}
	return service.sessions.Create(ctx, challenge.UserID, deviceName, userAgent, true)
}

func (service *AuthService) VerifyMFAEmailCode(
	ctx context.Context,
	challengeToken, code, deviceName, userAgent string,
) (SessionCredentials, error) {
	challengeHash, err := auth.HashOpaqueToken(challengeToken)
	if err != nil {
		return SessionCredentials{}, ErrUnauthenticated
	}
	challenge, err := service.store.FindChallenge(ctx, challengeHash[:])
	if err != nil {
		return SessionCredentials{}, err
	}
	if challenge.Purpose != ChallengeMFAlogin || len(challenge.TOTPSecretEnc) == 0 {
		return SessionCredentials{}, ErrForbidden
	}
	if !isEmailMFAOTP(code) {
		if err := service.store.IncrementChallengeAttempts(ctx, challengeHash[:]); err != nil {
			return SessionCredentials{}, err
		}
		return SessionCredentials{}, ErrInvalidMFA
	}
	codeHash := service.hashMFAEmailCode(challengeHash[:], code)
	valid, err := service.store.ConsumeMFAEmailCode(ctx, challengeHash[:], codeHash)
	if err != nil {
		return SessionCredentials{}, err
	}
	if !valid {
		if err := service.store.IncrementChallengeAttempts(ctx, challengeHash[:]); err != nil {
			return SessionCredentials{}, err
		}
		return SessionCredentials{}, ErrInvalidMFA
	}
	return service.sessions.Create(ctx, challenge.UserID, deviceName, userAgent, true)
}

func (service *AuthService) MFAEmailOptions(ctx context.Context, challengeToken string) (MFAEmailOptions, error) {
	challengeHash, err := auth.HashOpaqueToken(challengeToken)
	if err != nil {
		return MFAEmailOptions{}, ErrUnauthenticated
	}
	return service.store.GetMFAEmailOptions(ctx, challengeHash[:])
}

func (service *AuthService) RequestMFAEmailCode(ctx context.Context, challengeToken string) (MFAEmailOptions, error) {
	challengeHash, err := auth.HashOpaqueToken(challengeToken)
	if err != nil {
		return MFAEmailOptions{}, ErrUnauthenticated
	}
	options, err := service.store.GetMFAEmailOptions(ctx, challengeHash[:])
	if err != nil {
		return MFAEmailOptions{}, err
	}
	if !options.Available {
		return MFAEmailOptions{}, ErrForbidden
	}
	if options.Requested {
		return options, nil
	}

	code, err := newSixDigitCode()
	if err != nil {
		return MFAEmailOptions{}, err
	}
	codeHash := service.hashMFAEmailCode(challengeHash[:], code)
	if _, err := service.store.QueueMFAEmailCode(ctx, challengeHash[:], codeHash, code); err != nil {
		return MFAEmailOptions{}, err
	}
	return service.store.GetMFAEmailOptions(ctx, challengeHash[:])
}

func (service *AuthService) hashMFAEmailCode(challengeHash []byte, code string) []byte {
	return hashOneTimeCode(service.mfaKey, "sweetlife/mfa/email-code/v1", challengeHash, code)
}

func (service *AuthService) hashEmailVerificationCode(challengeHash []byte, code string) []byte {
	return hashOneTimeCode(
		service.mfaKey, "sweetlife/email/verification-code/v1", challengeHash, code,
	)
}

func hashOneTimeCode(key []byte, purpose string, challengeHash []byte, code string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(purpose + "\x00"))
	_, _ = mac.Write(challengeHash)
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(code))
	return mac.Sum(nil)
}

func (service *AuthService) createChallenge(
	ctx context.Context,
	userID string,
	purpose ChallengePurpose,
) (string, error) {
	token, hash, err := auth.NewOpaqueToken()
	if err != nil {
		return "", err
	}
	if err := service.store.CreateChallenge(
		ctx, userID, purpose, hash[:], service.now().Add(10*time.Minute),
	); err != nil {
		return "", err
	}
	return token, nil
}

func newSixDigitCode() (string, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generate MFA email code: %w", err)
	}
	return fmt.Sprintf("%06d", value.Int64()), nil
}

func isEmailMFAOTP(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func newRecoveryCodes() ([]string, [][]byte, error) {
	const recoveryCodeCount = 10
	codes := make([]string, 0, recoveryCodeCount)
	hashes := make([][]byte, 0, recoveryCodeCount)
	for range recoveryCodeCount {
		random := make([]byte, 10)
		if _, err := rand.Read(random); err != nil {
			return nil, nil, fmt.Errorf("generate MFA recovery code: %w", err)
		}
		code := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(random)
		codes = append(codes, code)
		hash := sha256.Sum256([]byte(code))
		hashes = append(hashes, hash[:])
	}
	return codes, hashes, nil
}

func hashRecoveryCode(code string) []byte {
	canonical := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	if len(canonical) != 16 {
		return nil
	}
	if _, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(canonical); err != nil {
		return nil
	}
	hash := sha256.Sum256([]byte(canonical))
	return hash[:]
}
