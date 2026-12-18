// Package app wires features (repo -> service -> handler) and builds the REST server.
package app

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/config"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/rest"
	"go.uber.org/zap"
)

type App struct {
	RestServer *rest.App
}

func New(log *zap.Logger, cfg *config.Config, pool *pgxpool.Pool) (*App, error) {
	_ = pool

	restServer := rest.NewApp(log, cfg)

	return &App{
		RestServer: restServer,
	}, nil
}
