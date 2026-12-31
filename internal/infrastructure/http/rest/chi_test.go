package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/config"
	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	authservice "github.com/killerquinn/marketplaceBackend/internal/features/auth/service"
	cartservice "github.com/killerquinn/marketplaceBackend/internal/features/cart/service"
	catalogservice "github.com/killerquinn/marketplaceBackend/internal/features/catalog/service"
	homepageservice "github.com/killerquinn/marketplaceBackend/internal/features/homepage/service"
	ordersservice "github.com/killerquinn/marketplaceBackend/internal/features/orders/service"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"go.uber.org/zap"
)

func TestRoutes(t *testing.T) {
	app := NewApp(zap.NewNop(), &config.Config{}, &authservice.Auth{}, &catalogservice.Catalog{}, &homepageservice.Homepage{}, &cartservice.Cart{}, &ordersservice.Orders{})

	tests := []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/healthz", 200},
		{http.MethodPost, "/api/auth/register", 400},
		{http.MethodPost, "/api/auth/register/verify", 400},
		{http.MethodPost, "/api/auth/login", 400},
		{http.MethodPost, "/api/auth/magic", 400},
		{http.MethodPost, "/api/auth/logout", 401},
		{http.MethodGet, "/api/catalog?limit=0", 400},
		{http.MethodPost, "/api/auth/logout-all", 401},
		{http.MethodGet, "/api/cart", 401},
		{http.MethodPut, "/api/cart/items/x", 401},
		{http.MethodDelete, "/api/cart/items/x", 401},
		{http.MethodPost, "/api/cart/merge", 401},
		{http.MethodPost, "/api/orders", 401},
		{http.MethodGet, "/api/orders", 401},
		{http.MethodGet, "/api/orders/x", 401},
		{http.MethodPost, "/api/orders/x/pay", 401},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			app.router.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

type fakeSessions struct {
	authservice.SessionRepo
}

func (fakeSessions) FindUser(context.Context, string) (dto.CurrentUser, error) {
	return dto.CurrentUser{ID: "user-1", SessionID: "session-1"}, nil
}

func (fakeSessions) Delete(context.Context, string) error { return nil }

func (fakeSessions) DeleteAll(context.Context, string) error { return nil }

func TestLogoutWithSession(t *testing.T) {
	auth := authservice.New(zap.NewNop(), nil, nil, fakeSessions{}, nil, authservice.Config{})
	app := NewApp(zap.NewNop(), &config.Config{}, auth, &catalogservice.Catalog{}, &homepageservice.Homepage{}, &cartservice.Cart{}, &ordersservice.Orders{})

	for _, path := range []string{"/api/auth/logout", "/api/auth/logout-all"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.AddCookie(&http.Cookie{Name: middlewares.SessionCookie, Value: "token"})
		rec := httptest.NewRecorder()
		app.router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Errorf("%s: status = %d, want 204", path, rec.Code)
		}
	}
}

func TestProtectedFeaturesWithSession(t *testing.T) {
	auth := authservice.New(zap.NewNop(), nil, nil, fakeSessions{}, nil, authservice.Config{})
	app := NewApp(zap.NewNop(), &config.Config{}, auth, &catalogservice.Catalog{}, &homepageservice.Homepage{}, cartservice.New(nil), &ordersservice.Orders{})

	// Requests that the feature itself refuses, so a 401 means that the session was lost.
	for _, tt := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPut, "/api/cart/items/aaaaaaaa-0000-4000-8000-000000000000", `{"quantity":11}`, 400},
		{http.MethodGet, "/api/orders?limit=0", ``, 400},
	} {
		req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: middlewares.SessionCookie, Value: "token"})
		rec := httptest.NewRecorder()
		app.router.ServeHTTP(rec, req)
		if rec.Code != tt.want {
			t.Errorf("%s: status = %d, want %d", tt.path, rec.Code, tt.want)
		}
	}
}
