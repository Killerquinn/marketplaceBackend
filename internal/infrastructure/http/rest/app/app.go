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
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

type App struct {
	RestServer *rest.App
	orders     *ordersservice.Orders
}

func New(log *zap.Logger, cfg *config.Config, pool *pgxpool.Pool) (*App, error) {
	if cfg.Server.Env == config.EnvProduction {
		return nil, fmt.Errorf("app.New: %w", shared.ErrNoMailer)
	}

	cipher, err := crypto.New(cfg.Keys.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("app.New: %w", err)
	}

	authService := authservice.New(
		log,
		authrepo.NewUsers(pool),
		authrepo.NewTokens(pool),
		authrepo.NewSessions(pool),
		mailer.NewLog(log),
		authservice.Config{
			OTPSecret:   cfg.Auth.OTPSecret,
			SessionTTL:  cfg.Auth.SessionTTL,
			FrontendURL: cfg.Options.FrontendURL,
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

// RunJobs runs the background jobs until ctx is cancelled.
func (a *App) RunJobs(ctx context.Context) {
	a.orders.RunCleanup(ctx)
}
