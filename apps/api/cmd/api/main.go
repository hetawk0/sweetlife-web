package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/enochdongbo/sweetlife-web/apps/api/internal/auth"
	"github.com/enochdongbo/sweetlife-web/apps/api/internal/config"
	"github.com/enochdongbo/sweetlife-web/apps/api/internal/email"
	"github.com/enochdongbo/sweetlife-web/apps/api/internal/httpapi"
	"github.com/enochdongbo/sweetlife-web/apps/api/internal/identity"
	"github.com/enochdongbo/sweetlife-web/apps/api/internal/notifications"
	"github.com/enochdongbo/sweetlife-web/apps/api/internal/website"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		slog.Error("API server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	var pool *pgxpool.Pool
	if cfg.DatabaseURL != "" {
		pool, err = pgxpool.New(context.Background(), cfg.DatabaseURL)
		if err != nil {
			return errors.New("invalid database configuration")
		}
		defer pool.Close()
	}

	site, err := website.New()
	if err != nil {
		return err
	}

	var database httpapi.Database
	var routes httpapi.APIHandlers
	var emailClient *email.Client
	var notificationRepository *notifications.Repository
	var payloadCipher *notifications.PayloadCipher
	if len(cfg.MFAEncryptionKey) == 32 {
		payloadCipher, err = notifications.NewPayloadCipher(cfg.MFAEncryptionKey)
		if err != nil {
			return err
		}
	}
	if cfg.EKDSendAPIKey != "" {
		emailClient, err = email.NewClient(email.Config{
			APIKey: cfg.EKDSendAPIKey,
			APIURL: cfg.EKDSendAPIURL,
			From:   cfg.EKDSendFrom,
		}, nil)
		if err != nil {
			return err
		}
	}
	if pool != nil {
		database = pool
		if emailClient != nil {
			notificationRepository, err = notifications.NewRepository(pool)
			if err != nil {
				return err
			}
			notificationWorker, err := notifications.NewWorker(notificationRepository, emailClient, payloadCipher)
			if err != nil {
				return err
			}
			workerContext, stopWorker := context.WithCancel(context.Background())
			defer stopWorker()
			go notificationWorker.Run(workerContext)
		}
		repository, err := identity.NewRepository(pool)
		if err != nil {
			return err
		}
		sessions, err := identity.NewSessionManager(repository)
		if err != nil {
			return err
		}
		authService, err := identity.NewAuthService(
			repository, sessions, cfg.MFAEncryptionKey, cfg.AuthRateLimitKey,
		)
		if err != nil {
			return err
		}
		var googleOAuth *auth.GoogleOAuth
		if cfg.GoogleOAuthClientID != "" {
			googleOAuth, err = auth.NewGoogleOAuth(auth.GoogleOAuthConfig{
				ClientID:     cfg.GoogleOAuthClientID,
				ClientSecret: cfg.GoogleOAuthClientSecret,
				RedirectURL:  cfg.GoogleOAuthRedirectURL,
			})
			if err != nil {
				return err
			}
		}
		accountService, err := identity.NewAccountService(
			repository, authService, emailClient != nil, payloadCipher, cfg.AppBaseURL,
		)
		if err != nil {
			return err
		}
		authHandler, err := identity.NewHTTPHandler(authService, sessions, cfg.AppBaseURL, googleOAuth)
		if err != nil {
			return err
		}
		authHandler.SetAccountService(accountService)
		routes.Auth = authHandler.Routes()
		memberService, err := identity.NewMemberService(repository)
		if err != nil {
			return err
		}
		companyHandler, err := identity.NewCompanyHTTPHandler(authHandler, memberService)
		if err != nil {
			return err
		}
		routes.Companies = companyHandler.Routes()
	}

	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           httpapi.NewServer(database, site, routes),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("Sweet Life API listening", "address", cfg.Address)
		serverErrors <- server.ListenAndServe()
	}()

	shutdownSignals := make(chan os.Signal, 1)
	signal.Notify(shutdownSignals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(shutdownSignals)

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-shutdownSignals:
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return server.Shutdown(ctx)
	}
}
