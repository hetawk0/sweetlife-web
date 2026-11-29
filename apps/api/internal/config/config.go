package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Address       string
	DatabaseURL   string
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

	return Config{
		Address:       address,
		DatabaseURL:   strings.TrimSpace(os.Getenv("DATABASE_URL")),
		EKDSendAPIKey: strings.TrimSpace(os.Getenv("EKDSEND_API_KEY")),
		EKDSendAPIURL: strings.TrimSpace(os.Getenv("EKDSEND_API_URL")),
		EKDSendFrom:   strings.TrimSpace(os.Getenv("EKDSEND_FROM")),
	}, nil
}
