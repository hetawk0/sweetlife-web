package identity

import (
	"errors"
	"time"
)

var (
	ErrInvalidCredentials       = errors.New("invalid credentials")
	ErrUnauthenticated          = errors.New("authentication required")
	ErrForbidden                = errors.New("operation not permitted")
	ErrRefreshReuse             = errors.New("refresh token reuse detected")
	ErrNotFound                 = errors.New("resource not found")
	ErrInvitationInvalid        = errors.New("invitation is invalid or expired")
	ErrInvitationExists         = errors.New("an invitation is already pending")
	ErrAccountExists            = errors.New("an account already exists; sign in to accept")
	ErrResetTokenInvalid        = errors.New("password reset token is invalid or expired")
	ErrGoogleIdentityLinked     = errors.New("Google identity is already linked")
	ErrInvitationRequired       = errors.New("a valid company invitation is required")
	ErrAccountUnavailable       = errors.New("account management is unavailable")
	ErrPasswordReused           = errors.New("new password matches the current password")
	ErrEmailChangeInvalid       = errors.New("email change link is invalid or expired")
	ErrMFAEmailUnavailable      = errors.New("MFA email backup is unavailable")
	ErrMFAEnrollmentConflict    = errors.New("MFA enrollment cannot be completed")
	ErrRecentAuthentication     = errors.New("recent authentication is required")
	ErrInvalidMemberRequest     = errors.New("company member request is invalid")
	ErrLastCompanyOwner         = errors.New("company must retain an active owner")
	ErrInvalidBusinessSetup     = errors.New("business setup details are invalid")
	ErrBusinessSetupExists      = errors.New("business setup already exists with different details")
	ErrBusinessSetupUnavailable = errors.New("business setup is unavailable")
)

type User struct {
	ID                     string
	FullName               string
	Email                  string
	PasswordHash           string
	PlatformRole           string
	IsActive               bool
	MFAEnabled             bool
	PasswordChangeRequired bool
}

type Membership struct {
	CompanyID string `json:"companyId"`
	Name      string `json:"name"`
	Role      string `json:"role"`
}

type Session struct {
	ID                     string       `json:"id"`
	UserID                 string       `json:"userId"`
	FullName               string       `json:"fullName"`
	Email                  string       `json:"email"`
	EmailVerified          bool         `json:"emailVerified"`
	PasswordChangeRequired bool         `json:"passwordChangeRequired,omitempty"`
	PlatformRole           string       `json:"platformRole"`
	Memberships            []Membership `json:"memberships"`
	DeviceName             string       `json:"deviceName"`
	CreatedAt              time.Time    `json:"createdAt"`
	LastSeenAt             time.Time    `json:"lastSeenAt"`
	AccessExpires          time.Time    `json:"accessExpiresAt"`
	ExpiresAt              time.Time    `json:"expiresAt"`
	CSRFTokenHash          []byte       `json:"-"`
	MFAVerifiedAt          *time.Time   `json:"-"`
}

type SessionInput struct {
	UserID        string
	DeviceName    string
	UserAgent     string
	AccessHash    []byte
	RefreshHash   []byte
	CSRFHash      []byte
	MFAVerifiedAt *time.Time
	AccessExpires time.Time
	ExpiresAt     time.Time
}

type RotationInput struct {
	OldRefreshHash []byte
	NewAccessHash  []byte
	NewRefreshHash []byte
	NewCSRFHash    []byte
	AccessExpires  time.Time
}

type ChallengePurpose string

const (
	ChallengeMFAlogin ChallengePurpose = "mfa_login"
)

type Challenge struct {
	UserID        string
	Purpose       ChallengePurpose
	TOTPSecretEnc []byte
}

type MFAEmailOptions struct {
	Available bool `json:"emailCodeAvailable"`
	Requested bool `json:"emailCodeRequested"`
}

type MFAAccountSettings struct {
	Enabled              bool `json:"enabled"`
	EmailBackupAvailable bool `json:"emailBackupAvailable"`
	EmailBackupEnabled   bool `json:"emailBackupEnabled"`
}

type Invitation struct {
	ID          string
	Email       string
	CompanyName string
	Role        string
	InviterName string
}

type AcceptedInvitation struct {
	User      User
	Created   bool
	CompanyID string
	Role      string
}
