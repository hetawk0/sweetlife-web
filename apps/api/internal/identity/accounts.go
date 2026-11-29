package identity

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/email"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/notifications"
)

var (
	ErrEmailUnavailable         = errors.New("transactional email is unavailable")
	ErrEmailAlreadyVerified     = errors.New("account email is already verified")
	ErrEmailVerificationInvalid = errors.New("email verification is invalid or expired")
	ErrInvalidAccount           = errors.New("account request is invalid")
)

type AccountStore interface {
	FindUserByEmail(context.Context, string) (User, error)
	CreateInvitation(context.Context, string, string, string, string, string, []byte, time.Time, []byte, string) (Invitation, error)
	AcceptInvitation(context.Context, []byte, string, string, string) (AcceptedInvitation, error)
	CreatePasswordReset(context.Context, string, []byte, time.Time, []byte, string) error
	CompletePasswordReset(context.Context, []byte, string) (User, error)
	UpdateProfile(context.Context, string, string) error
	ChangePassword(context.Context, string, string, string, string, string, []byte, string) error
	CreateEmailChange(context.Context, string, string, string, []byte, time.Time, []byte, string, []byte, string) error
	CompleteEmailChange(context.Context, []byte) error
	CreateEmailVerification(context.Context, string, string, []byte, []byte, time.Time, []byte, string) error
	GetEmailVerificationChallenge(context.Context, string) ([]byte, error)
	CompleteEmailVerification(context.Context, []byte) error
	ConsumeEmailVerificationCode(context.Context, string, []byte, []byte) (bool, error)
}

type AccountService struct {
	store         AccountStore
	authService   *AuthService
	emailEnabled  bool
	payloadCipher *notifications.PayloadCipher
	appBaseURL    string
	now           func() time.Time
}

func NewAccountService(
	store AccountStore,
	authService *AuthService,
	emailEnabled bool,
	payloadCipher *notifications.PayloadCipher,
	appBaseURL string,
) (*AccountService, error) {
	if store == nil || authService == nil {
		return nil, errors.New("account store and authentication service are required")
	}
	parsed, err := url.Parse(appBaseURL)
	if err != nil || parsed.Host == "" ||
		(parsed.Scheme != "https" && !(parsed.Scheme == "http" && accountLoopbackHost(parsed.Hostname()))) ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("account application URL is invalid")
	}
	return &AccountService{
		store:         store,
		authService:   authService,
		emailEnabled:  emailEnabled,
		payloadCipher: payloadCipher,
		appBaseURL:    strings.TrimRight(appBaseURL, "/"),
		now:           time.Now,
	}, nil
}

func (service *AccountService) CreateInvitation(
	ctx context.Context,
	inviterID, companyID, emailAddress, role string,
	replacesInvitationID string,
) (Invitation, error) {
	emailAddress = strings.ToLower(strings.TrimSpace(emailAddress))
	if !service.emailEnabled || service.payloadCipher == nil {
		return Invitation{}, ErrEmailUnavailable
	}
	if inviterID == "" || companyID == "" || !validEmail(emailAddress) || !validInviteRole(role) {
		return Invitation{}, ErrInvalidAccount
	}
	if replacesInvitationID != "" {
		if _, err := uuid.Parse(replacesInvitationID); err != nil {
			return Invitation{}, ErrInvalidAccount
		}
	}
	token, tokenHash, err := auth.NewOpaqueToken()
	if err != nil {
		return Invitation{}, fmt.Errorf("generate invitation token: %w", err)
	}
	actionURL := service.appBaseURL + "/invite/accept?token=" + url.QueryEscape(token)
	data := email.TemplateData{
		Name:      "there",
		Company:   "your Sweet Life company workspace",
		Role:      role,
		ActionURL: actionURL,
	}
	if _, err := email.RenderTemplate("user_invitation", emailAddress, data); err != nil {
		return Invitation{}, err
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return Invitation{}, fmt.Errorf("encode invitation email: %w", err)
	}
	idempotencyKey := "invitation:" + hex.EncodeToString(tokenHash[:])
	sealedPayload, err := service.payloadCipher.Seal(payload, notifications.PayloadContext{
		Category: "user_management", TemplateKey: "user_invitation",
		RecipientEmail: emailAddress, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return Invitation{}, err
	}
	return service.store.CreateInvitation(
		ctx, inviterID, companyID, emailAddress, role, replacesInvitationID, tokenHash[:],
		service.now().Add(7*24*time.Hour), sealedPayload, idempotencyKey,
	)
}

func (service *AccountService) AcceptInvitation(
	ctx context.Context,
	token, fullName, password, authenticatedUserID string,
) (AcceptedInvitation, error) {
	tokenHash, err := auth.HashOpaqueToken(token)
	if err != nil {
		return AcceptedInvitation{}, ErrInvitationInvalid
	}
	fullName = strings.TrimSpace(fullName)
	passwordHash := ""
	if authenticatedUserID == "" {
		if fullName == "" || len(fullName) > 160 {
			return AcceptedInvitation{}, ErrInvalidAccount
		}
		if err := auth.ValidatePassword(password); err != nil {
			return AcceptedInvitation{}, err
		}
		passwordHash, err = auth.HashPassword(password)
		if err != nil {
			return AcceptedInvitation{}, fmt.Errorf("hash invitation password: %w", err)
		}
	}
	return service.store.AcceptInvitation(ctx, tokenHash[:], authenticatedUserID, fullName, passwordHash)
}

func (service *AccountService) RequestPasswordReset(
	ctx context.Context,
	emailAddress, clientAddress string,
) error {
	emailAddress = strings.ToLower(strings.TrimSpace(emailAddress))
	if !validEmail(emailAddress) {
		return ErrInvalidAccount
	}
	if !service.emailEnabled || service.payloadCipher == nil {
		return ErrEmailUnavailable
	}
	allowed, err := service.authService.AllowRecoveryAttempt(ctx, emailAddress, clientAddress)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrRateLimited
	}
	user, err := service.store.FindUserByEmail(ctx, emailAddress)
	if errors.Is(err, ErrNotFound) || (err == nil && (!user.IsActive || user.Email == "")) {
		return nil
	}
	if err != nil {
		return err
	}
	token, tokenHash, err := auth.NewOpaqueToken()
	if err != nil {
		return fmt.Errorf("generate password reset token: %w", err)
	}
	data := email.TemplateData{
		Name:      user.FullName,
		ActionURL: service.appBaseURL + "/reset-password?token=" + url.QueryEscape(token),
	}
	if _, err := email.RenderTemplate("password_reset", user.Email, data); err != nil {
		return err
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode password reset email: %w", err)
	}
	idempotencyKey := "password-reset:" + hex.EncodeToString(tokenHash[:])
	sealedPayload, err := service.payloadCipher.Seal(payload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "password_reset",
		RecipientEmail: user.Email, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return err
	}
	return service.store.CreatePasswordReset(
		ctx, user.ID, tokenHash[:], service.now().Add(30*time.Minute), sealedPayload, idempotencyKey,
	)
}

func (service *AccountService) CompletePasswordReset(ctx context.Context, token, password string) error {
	tokenHash, err := auth.HashOpaqueToken(token)
	if err != nil {
		return ErrResetTokenInvalid
	}
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash password reset password: %w", err)
	}
	_, err = service.store.CompletePasswordReset(ctx, tokenHash[:], passwordHash)
	return err
}

func accountLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validEmail(value string) bool {
	if value == "" || len(value) > 320 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	return err == nil && parsed.Address == value && strings.Contains(parsed.Address, "@")
}

func validInviteRole(role string) bool {
	switch role {
	case "manager", "accountant", "warehouse", "agent", "viewer":
		return true
	default:
		return false
	}
}
