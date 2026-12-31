// Package rest owns the HTTP server: chi router, middleware, routes, start and graceful shutdown.
package rest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/killerquinn/marketplaceBackend/internal/config"
	authhandler "github.com/killerquinn/marketplaceBackend/internal/features/auth/handler"
	authservice "github.com/killerquinn/marketplaceBackend/internal/features/auth/service"
	carthandler "github.com/killerquinn/marketplaceBackend/internal/features/cart/handler"
	cartservice "github.com/killerquinn/marketplaceBackend/internal/features/cart/service"
	cataloghandler "github.com/killerquinn/marketplaceBackend/internal/features/catalog/handler"
	catalogservice "github.com/killerquinn/marketplaceBackend/internal/features/catalog/service"
	homepagehandler "github.com/killerquinn/marketplaceBackend/internal/features/homepage/handler"
	homepageservice "github.com/killerquinn/marketplaceBackend/internal/features/homepage/service"
	ordershandler "github.com/killerquinn/marketplaceBackend/internal/features/orders/handler"
	ordersservice "github.com/killerquinn/marketplaceBackend/internal/features/orders/service"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"go.uber.org/zap"
	"golang.org/x/time/rate"
)

type App struct {
	log    *zap.Logger
	server *http.Server
	router *chi.Mux
	port   string
}

func NewApp(log *zap.Logger, cfg *config.Config, authService *authservice.Auth, catalogService *catalogservice.Catalog, homepageService *homepageservice.Homepage, cartService *cartservice.Cart, ordersService *ordersservice.Orders) *App {
	router := chi.NewRouter()

	router.Use(middleware.RequestID)
	router.Use(middlewares.ClientIPResolver(cfg.Server.TrustedProxies))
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

	ipLimiter := middlewares.NewRateLimiter(rate.Every(12*time.Second), 5, 10*time.Minute)
	emailLimiter := middlewares.NewRateLimiter(rate.Every(5*time.Minute), 3, 30*time.Minute)

	router.Route("/api", func(r chi.Router) {
		auth := authhandler.Register(r, authService, ipLimiter, emailLimiter)
		cataloghandler.Register(r, catalogService)
		homepagehandler.Register(r, homepageService)

		r.Group(func(r chi.Router) {
			r.Use(middlewares.RequireSession(authService))
			r.Post("/auth/logout", auth.Logout)
			r.Post("/auth/logout-all", auth.LogoutAll)
			carthandler.Register(r, cartService)
			ordershandler.Register(r, ordersService)
		})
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
