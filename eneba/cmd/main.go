// Entry point: config, logger, database, application, graceful shutdown.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/config"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/rest/app"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const shutdownTimeout = 10 * time.Second

func main() {
	cfg := config.MustLoad()

	logger := setupLogger(cfg.Server.Env)
	defer func() { _ = logger.Sync() }()
	zap.ReplaceGlobals(logger)

	logger.Info("starting application",
		zap.String("name", cfg.Server.Name),
		zap.String("env", cfg.Server.Env),
	)

	if cfg.Postgres.MigrateOnStart {
		version, err := database.Migrate(cfg.Postgres.DSN)
		if err != nil {
			logger.Fatal("failed to apply migrations", zap.Error(err))
		}
		logger.Info("migrations applied", zap.Uint("version", version))
	}

	postgres, err := database.NewPool(cfg.Postgres)
	if err != nil {
		logger.Fatal("failed to connect to postgres", zap.Error(err))
	}
	defer func() {
		if err := postgres.Close(); err != nil {
			logger.Error("failed to close postgres pool", zap.Error(err))
		}
	}()
	logger.Info("postgres connected")

	application, err := app.New(logger, cfg, postgres.Pool)
	if err != nil {
		logger.Fatal("failed to build application", zap.Error(err))
	}

	go application.RestServer.MustRun()

	jobsCtx, stopJobs := context.WithCancel(context.Background())
	jobsDone := make(chan struct{})
	go func() {
		defer close(jobsDone)
		application.RunJobs(jobsCtx)
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	sig := <-stop

	logger.Info("shutting down", zap.String("signal", sig.String()))

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := application.RestServer.GracefulShutdown(ctx); err != nil {
		logger.Error("graceful shutdown failed", zap.Error(err))
	}

	stopJobs()
	<-jobsDone

	logger.Info("application stopped")
}

func setupLogger(env string) *zap.Logger {
	var zapCfg zap.Config

	switch env {
	case config.EnvLocal:
		zapCfg = zap.NewDevelopmentConfig()
	case config.EnvDevelopment:
		zapCfg = zap.NewProductionConfig()
		zapCfg.Level = zap.NewAtomicLevelAt(zap.DebugLevel)
		zapCfg.Development = true
		zapCfg.Sampling = nil
	case config.EnvProduction:
		zapCfg = zap.NewProductionConfig()
	default:
		log.Fatalf("logger: unknown env %q", env)
	}

	zapCfg.EncoderConfig.TimeKey = "timestamp"
	zapCfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder

	logger, err := zapCfg.Build()
	if err != nil {
		log.Fatalf("logger: build: %v", err)
	}
	return logger
}
