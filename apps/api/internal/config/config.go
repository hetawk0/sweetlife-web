package config

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Address                 string
	DatabaseURL             string
	AppBaseURL              string
	EKDSendAPIKey           string
	EKDSendAPIURL           string
	EKDSendFrom             string
	GoogleOAuthClientID     string
	GoogleOAuthClientSecret string
	GoogleOAuthRedirectURL  string
	MFAEncryptionKey        []byte
	AuthRateLimitKey        []byte
}

func Load() (Config, error) {
	address := strings.TrimSpace(os.Getenv("API_ADDR"))
	if address == "" {
		port := strings.TrimSpace(os.Getenv("PORT"))
		if port == "" {
			port = strings.TrimSpace(os.Getenv("API_PORT"))
		}
		if port == "" {
			port = "3001"
		}
		address = ":" + port
	}

	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return Config{}, fmt.Errorf("invalid API address: %w", err)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return Config{}, fmt.Errorf("invalid API port %q", port)
	}

	appBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/")
	if appBaseURL == "" {
		appBaseURL = "https://sweetlife.ekddigital.com"
	}
	if err := validateAppBaseURL(appBaseURL); err != nil {
		return Config{}, err
	}

	googleClientID := configuredValue("GOOGLE_CLIENT_ID", "GOOGLE_OAUTH_CLIENT_ID")
	googleClientSecret := configuredValue("GOOGLE_CLIENT_SECRET", "GOOGLE_OAUTH_CLIENT_SECRET")
	googleRedirectURL := strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_REDIRECT_URL"))
	if (googleClientID == "") != (googleClientSecret == "") {
		return Config{}, fmt.Errorf("GOOGLE_OAUTH_CLIENT_ID and GOOGLE_OAUTH_CLIENT_SECRET must be configured together")
	}
	if googleClientID != "" {
		if googleRedirectURL == "" {
			googleRedirectURL = appBaseURL + "/api/v1/auth/google_oauth2/callback"
		}
		if err := validateOAuthRedirectURL(googleRedirectURL, appBaseURL); err != nil {
			return Config{}, err
		}
	} else if googleRedirectURL != "" {
		return Config{}, fmt.Errorf("GOOGLE_OAUTH_REDIRECT_URL requires Google OAuth client credentials")
	}

	var mfaEncryptionKey []byte
	encodedKey := strings.TrimSpace(os.Getenv("MFA_ENCRYPTION_KEY"))
	if encodedKey != "" {
		mfaEncryptionKey, err = decodeBase64Key(encodedKey)
		if err != nil || len(mfaEncryptionKey) != 32 {
			return Config{}, fmt.Errorf("MFA_ENCRYPTION_KEY must be a base64-encoded 32-byte key")
		}
	}
	var authRateLimitKey []byte
	encodedKey = strings.TrimSpace(os.Getenv("AUTH_RATE_LIMIT_KEY"))
	if encodedKey != "" {
		authRateLimitKey, err = decodeBase64Key(encodedKey)
		if err != nil || len(authRateLimitKey) != 32 {
			return Config{}, fmt.Errorf("AUTH_RATE_LIMIT_KEY must be a base64-encoded 32-byte key")
		}
	}

	return Config{
		Address:                 address,
		DatabaseURL:             strings.TrimSpace(os.Getenv("DATABASE_URL")),
		AppBaseURL:              appBaseURL,
		EKDSendAPIKey:           strings.TrimSpace(os.Getenv("EKDSEND_API_KEY")),
		EKDSendAPIURL:           strings.TrimSpace(os.Getenv("EKDSEND_API_URL")),
		EKDSendFrom:             configuredValue("EKDSEND_FROM", "EMAIL_FROM"),
		GoogleOAuthClientID:     googleClientID,
		GoogleOAuthClientSecret: googleClientSecret,
		GoogleOAuthRedirectURL:  googleRedirectURL,
		MFAEncryptionKey:        mfaEncryptionKey,
		AuthRateLimitKey:        authRateLimitKey,
	}, nil
}

func decodeBase64Key(value string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(value)
	if err == nil {
		return key, nil
	}
	return base64.RawStdEncoding.DecodeString(value)
}

func configuredValue(primary, legacy string) string {
	value := strings.TrimSpace(os.Getenv(primary))
	if value != "" {
		return value
	}
	return strings.TrimSpace(os.Getenv(legacy))
}

func validateOAuthRedirectURL(value, appBaseURL string) error {
	redirect, err := url.Parse(value)
	app, _ := url.Parse(appBaseURL)
	if err != nil || redirect.Host == "" || redirect.User != nil || redirect.RawQuery != "" ||
		redirect.Fragment != "" || redirect.Path != "/api/v1/auth/google_oauth2/callback" {
		return fmt.Errorf("invalid GOOGLE_OAUTH_REDIRECT_URL")
	}
	if redirect.Scheme != app.Scheme || !strings.EqualFold(redirect.Host, app.Host) {
		return fmt.Errorf("GOOGLE_OAUTH_REDIRECT_URL must use the application origin")
	}
	return nil
}

func validateAppBaseURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return fmt.Errorf("invalid APP_BASE_URL")
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopback(parsed.Hostname())) {
		return fmt.Errorf("APP_BASE_URL must use HTTPS except for loopback development")
	}
	return nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
