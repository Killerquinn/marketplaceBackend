// Package rest owns the HTTP server: chi router, middleware, routes, start and graceful shutdown.
package rest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/killerquinn/marketplaceBackend/internal/config"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"go.uber.org/zap"
)

type App struct {
	log    *zap.Logger
	server *http.Server
	router *chi.Mux
	port   string
}

func NewApp(log *zap.Logger, cfg *config.Config) *App {
	trusted := make([]netip.Prefix, 0, len(cfg.Server.TrustedProxies))
	for _, cidr := range cfg.Server.TrustedProxies {
		trusted = append(trusted, netip.MustParsePrefix(cidr))
	}

	router := chi.NewRouter()

	router.Use(middleware.RequestID)
	router.Use(middlewares.RealIP(trusted))
	router.Use(middlewares.RequestLogger(log))
	router.Use(middleware.Recoverer)
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.Server.CORSOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-Id"},
		ExposedHeaders:   []string{"X-Request-Id"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	router.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	port := fmt.Sprintf(":%d", cfg.Server.Port)

	return &App{
		log:    log,
		router: router,
		port:   port,
		server: &http.Server{
			Addr:              port,
			Handler:           router,
			ReadTimeout:       cfg.Server.ReadTimeout,
			ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
			WriteTimeout:      cfg.Server.WriteTimeout,
			IdleTimeout:       cfg.Server.IdleTimeout,
		},
	}
}

func (a *App) MustRun() {
	a.log.Info("http server started", zap.String("port", a.port))

	if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		panic(fmt.Sprintf("http server: %v", err))
	}
}

func (a *App) GracefulShutdown(ctx context.Context) error {
	if err := a.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("rest.GracefulShutdown: %w", err)
	}
	a.log.Info("http server stopped")
	return nil
}
