// Package app wires features (repo -> service -> handler) and builds the REST server.
package app

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/config"
	authrepo "github.com/killerquinn/marketplaceBackend/internal/features/auth/repo"
	authservice "github.com/killerquinn/marketplaceBackend/internal/features/auth/service"
	cartrepo "github.com/killerquinn/marketplaceBackend/internal/features/cart/repo"
	cartservice "github.com/killerquinn/marketplaceBackend/internal/features/cart/service"
	catalogrepo "github.com/killerquinn/marketplaceBackend/internal/features/catalog/repo"
	catalogservice "github.com/killerquinn/marketplaceBackend/internal/features/catalog/service"
	homepagerepo "github.com/killerquinn/marketplaceBackend/internal/features/homepage/repo"
	homepageservice "github.com/killerquinn/marketplaceBackend/internal/features/homepage/service"
	ordersrepo "github.com/killerquinn/marketplaceBackend/internal/features/orders/repo"
	ordersservice "github.com/killerquinn/marketplaceBackend/internal/features/orders/service"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/crypto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/rest"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/mailer"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/payments"
	"go.uber.org/zap"
)

type App struct {
	RestServer *rest.App
	orders     *ordersservice.Orders
}

func New(log *zap.Logger, cfg *config.Config, pool *pgxpool.Pool) (*App, error) {
	cipher, err := crypto.New(cfg.Keys.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("app.New: %w", err)
	}

	if cfg.DemoMode {
		log.Warn("DEMO MODE: codes and login links are returned by the API, anyone can log in as any user")
	} else if cfg.Mailer.SMTPHost == "" {
		log.Warn("SMTP is not configured, codes and login links are written to this log")
	}
	mail, err := newMailer(log, cfg.Mailer)
	if err != nil {
		return nil, fmt.Errorf("app.New: %w", err)
	}

	authService := authservice.New(
		log,
		authrepo.NewUsers(pool),
		authrepo.NewTokens(pool),
		authrepo.NewSessions(pool),
		mail,
		authservice.Config{
			OTPSecret:   cfg.Auth.OTPSecret,
			SessionTTL:  cfg.Auth.SessionTTL,
			FrontendURL: cfg.Options.FrontendURL,
			DemoMode:    cfg.DemoMode,
		},
	)

	catalogService := catalogservice.New(catalogrepo.NewCatalog(pool))
	homepageService := homepageservice.New(log, homepagerepo.NewBanners(pool), catalogService)
	cartService := cartservice.New(cartrepo.NewCart(pool))
	ordersService := ordersservice.New(log, ordersrepo.NewOrders(pool), payments.MockProvider{}, cipher)

	restServer := rest.NewApp(log, cfg, authService, catalogService, homepageService, cartService, ordersService)

	return &App{
		RestServer: restServer,
		orders:     ordersService,
	}, nil
}

// newMailer falls back to the log. In production the config requires SMTP.
func newMailer(log *zap.Logger, cfg config.MailerConfig) (authservice.Mailer, error) {
	if cfg.SMTPHost == "" {
		return mailer.NewLog(log), nil
	}
	return mailer.NewSMTP(mailer.SMTPConfig{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.From,
	})
}

// RunJobs runs the background jobs until ctx is cancelled.
func (a *App) RunJobs(ctx context.Context) {
	a.orders.RunCleanup(ctx)
}
