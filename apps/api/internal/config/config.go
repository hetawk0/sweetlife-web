package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Address       string
	DatabaseURL   string
	AppBaseURL    string
	EKDSendAPIKey string
	EKDSendAPIURL string
	EKDSendFrom   string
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

	return Config{
		Address:       address,
		DatabaseURL:   strings.TrimSpace(os.Getenv("DATABASE_URL")),
		AppBaseURL:    appBaseURL,
		EKDSendAPIKey: strings.TrimSpace(os.Getenv("EKDSEND_API_KEY")),
		EKDSendAPIURL: strings.TrimSpace(os.Getenv("EKDSEND_API_URL")),
		EKDSendFrom:   strings.TrimSpace(os.Getenv("EKDSEND_FROM")),
	}, nil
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
