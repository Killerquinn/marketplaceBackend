package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/config"
	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	authservice "github.com/killerquinn/marketplaceBackend/internal/features/auth/service"
	catalogservice "github.com/killerquinn/marketplaceBackend/internal/features/catalog/service"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"go.uber.org/zap"
)

func TestRoutes(t *testing.T) {
	app := NewApp(zap.NewNop(), &config.Config{}, &authservice.Auth{}, &catalogservice.Catalog{})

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
	app := NewApp(zap.NewNop(), &config.Config{}, auth, &catalogservice.Catalog{})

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
