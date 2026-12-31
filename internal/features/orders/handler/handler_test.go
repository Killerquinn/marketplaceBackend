package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	authdto "github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
)

const orderPath = "/orders/aaaaaaaa-0000-4000-8000-000000000000"

type fakeService struct {
	called string
	limit  int
	cursor string
}

func (f *fakeService) Create(context.Context, string) (dto.Order, error) {
	f.called = "create"
	return dto.Order{}, nil
}

func (f *fakeService) Pay(context.Context, string, string) (dto.Order, error) {
	f.called = "pay"
	return dto.Order{}, nil
}

func (f *fakeService) List(_ context.Context, _, cursor string, limit int) (dto.Page, error) {
	f.called, f.cursor, f.limit = "list", cursor, limit
	return dto.Page{}, nil
}

func (f *fakeService) Get(context.Context, string, string) (dto.Order, error) {
	f.called = "get"
	return dto.Order{}, nil
}

type fakeAuth struct{}

func (fakeAuth) Authenticate(context.Context, string) (authdto.CurrentUser, error) {
	return authdto.CurrentUser{ID: "user-1"}, nil
}

func TestRequests(t *testing.T) {
	for _, tt := range []struct {
		method, path, called string
		status               int
	}{
		{"POST", "/orders", "create", 201},
		{"GET", "/orders?limit=5&cursor=abc", "list", 200},
		{"GET", "/orders?limit=0", "", 400},
		{"GET", "/orders?limit=x", "", 400},
		{"GET", orderPath, "get", 200},
		{"GET", "/orders/1", "", 404},
		{"POST", orderPath + "/pay", "pay", 200},
		{"POST", "/orders/1/pay", "", 404},
		{"GET", orderPath + "/pay", "", 405},
	} {
		service := &fakeService{}
		router := chi.NewRouter()
		router.Use(middlewares.RequireSession(fakeAuth{}))
		Register(router, service)
		req := httptest.NewRequest(tt.method, tt.path, nil)
		req.AddCookie(&http.Cookie{Name: middlewares.SessionCookie, Value: "token"})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != tt.status || service.called != tt.called {
			t.Errorf("%s %s: %d, called %q, want %d, %q", tt.method, tt.path, rec.Code, service.called, tt.status, tt.called)
		}
		if tt.called == "list" && (service.limit != 5 || service.cursor != "abc") {
			t.Errorf("limit = %d, cursor = %q", service.limit, service.cursor)
		}
		if (tt.called == "get" || tt.called == "pay") && rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: a response with keys can be cached", tt.path)
		}
	}
}

func TestNoUser(t *testing.T) {
	router := chi.NewRouter()
	Register(router, &fakeService{})
	for _, r := range [][2]string{{"POST", "/orders"}, {"GET", "/orders"}, {"GET", orderPath}, {"POST", orderPath + "/pay"}} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(r[0], r[1], nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", r[0], r[1], rec.Code)
		}
	}
}
