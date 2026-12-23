package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/accounting"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/config"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/contacts"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/email"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/identity"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/inventory"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/notifications"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/products"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/website"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func Run() error {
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
	var payloadCipher *notifications.PayloadCipher
	if len(cfg.MFAEncryptionKey) == 32 {
		payloadCipher, err = notifications.NewPayloadCipher(cfg.MFAEncryptionKey)
		if err != nil {
			return err
		}
	}
	if cfg.EKDSendAPIKey != "" {
		emailClient, err = email.NewClient(email.Config{
			APIKey:  cfg.EKDSendAPIKey,
			APIURL:  cfg.EKDSendAPIURL,
			From:    cfg.EKDSendFrom,
			Timeout: 6 * time.Second,
		}, nil)
		if err != nil {
			return err
		}
	}
	if pool != nil {
		database = pool
		if emailClient != nil {
			notificationRepository, err := notifications.NewRepository(pool)
			if err != nil {
				return err
			}
			notificationDispatcher, err := notifications.NewDispatcher(notificationRepository, emailClient, payloadCipher)
			if err != nil {
				return err
			}
			routes.AfterMutation = notificationDispatcher.DispatchPending
		}
		repository, err := identity.NewRepository(pool)
		if err != nil {
			return err
		}
		if emailClient != nil && payloadCipher != nil {
			repository.SetMFAEmailPayloadCipher(payloadCipher)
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
		businessSetupService, err := identity.NewBusinessSetupService(repository)
		if err != nil {
			return err
		}
		authHandler.SetBusinessSetupService(businessSetupService)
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
		contactRepository, err := contacts.NewRepository(pool)
		if err != nil {
			return err
		}
		contactService, err := contacts.NewService(contactRepository)
		if err != nil {
			return err
		}
		contactHandler, err := contacts.NewHTTPHandler(authHandler, contactService)
		if err != nil {
			return err
		}
		routes.Contacts = contactHandler.Routes()
		accountingRepository, err := accounting.NewRepository(pool)
		if err != nil {
			return err
		}
		accountingService, err := accounting.NewService(accountingRepository)
		if err != nil {
			return err
		}
		accountingHandler, err := accounting.NewHTTPHandler(authHandler, accountingService)
		if err != nil {
			return err
		}
		routes.Accounting = accountingHandler.Routes()
		productRepository, err := products.NewRepository(pool)
		if err != nil {
			return err
		}
		productService, err := products.NewService(productRepository)
		if err != nil {
			return err
		}
		productHandler, err := products.NewHTTPHandler(authHandler, productService)
		if err != nil {
			return err
		}
		routes.Products = productHandler.Routes()
		inventoryRepository, err := inventory.NewRepository(pool)
		if err != nil {
			return err
		}
		inventoryService, err := inventory.NewService(inventoryRepository)
		if err != nil {
			return err
		}
		inventoryHandler, err := inventory.NewHTTPHandler(authHandler, inventoryService)
		if err != nil {
			return err
		}
		routes.Inventory = inventoryHandler.Routes()
		agentStockService, err := inventory.NewAgentStockService(inventoryRepository)
		if err != nil {
			return err
		}
		agentStockHandler, err := inventory.NewAgentStockHTTPHandler(authHandler, agentStockService)
		if err != nil {
			return err
		}
		routes.AgentStock = agentStockHandler.Routes()
	}

	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           useForwardedAddress(httpapi.NewServer(database, site, routes), os.Getenv("VERCEL") != ""),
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
