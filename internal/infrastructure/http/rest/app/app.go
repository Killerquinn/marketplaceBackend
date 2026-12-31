// Package app wires features (repo -> service -> handler) and builds the REST server.
package app

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/config"
	authrepo "github.com/killerquinn/marketplaceBackend/internal/features/auth/repo"
	authservice "github.com/killerquinn/marketplaceBackend/internal/features/auth/service"
	cartrepo "github.com/killerquinn/marketplaceBackend/internal/features/cart/repo"
	cartservice "github.com/killerquinn/marketplaceBackend/internal/features/cart/service"
	catalogrepo "github.com/killerquinn/marketplaceBackend/internal/features/catalog/repo"
	catalogservice "github.com/killerquinn/marketplaceBackend/internal/features/catalog/service"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/rest"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/mailer"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

type App struct {
	RestServer *rest.App
}

func New(log *zap.Logger, cfg *config.Config, pool *pgxpool.Pool) (*App, error) {
	if cfg.Server.Env == config.EnvProduction {
		return nil, fmt.Errorf("app.New: %w", shared.ErrNoMailer)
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
	cartService := cartservice.New(cartrepo.NewCart(pool))

	restServer := rest.NewApp(log, cfg, authService, catalogService, cartService)

	return &App{
		RestServer: restServer,
	}, nil
}
