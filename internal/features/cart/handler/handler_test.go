package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	authdto "github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/features/cart/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

const itemPath = "/cart/items/aaaaaaaa-0000-4000-8000-000000000000"

type fakeService struct {
	err      error
	called   string
	userID   string
	quantity int
}

func (f *fakeService) Get(_ context.Context, userID string) (dto.Cart, error) {
	f.called, f.userID = "get", userID
	return dto.Cart{Items: []dto.Item{}, Currency: "EUR"}, f.err
}

func (f *fakeService) SetItem(_ context.Context, userID, _ string, quantity int) (dto.Cart, error) {
	f.called, f.userID, f.quantity = "set", userID, quantity
	return dto.Cart{Items: []dto.Item{}, Currency: "EUR"}, f.err
}

func (f *fakeService) RemoveItem(_ context.Context, userID, _ string) (dto.Cart, error) {
	f.called, f.userID = "remove", userID
	return dto.Cart{Items: []dto.Item{}, Currency: "EUR"}, f.err
}

func (f *fakeService) Merge(_ context.Context, userID string, _ []dto.GuestItem) (dto.MergedCart, error) {
	f.called, f.userID = "merge", userID
	return dto.MergedCart{Cart: dto.Cart{Items: []dto.Item{}, Currency: "EUR"}, Adjusted: []dto.MergedItem{}}, f.err
}

type fakeAuth struct{}

func (fakeAuth) Authenticate(context.Context, string) (authdto.CurrentUser, error) {
	return authdto.CurrentUser{ID: "user-1"}, nil
}

func send(service *fakeService, method, path, body string) *httptest.ResponseRecorder {
	router := chi.NewRouter()
	router.Use(middlewares.RequireSession(fakeAuth{}))
	Register(router, service)

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: middlewares.SessionCookie, Value: "token"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestRequests(t *testing.T) {
	const empty = `{"items":[],"total_cents":0,"currency":"EUR"}`
	tests := []struct {
		name, method, path, body string
		called                   string
		status                   int
		want                     string
	}{
		{"get", "GET", "/cart", ``, "get", 200, empty},
		{"set", "PUT", itemPath, `{"quantity":3}`, "set", 200, empty},
		{"set to 0", "PUT", itemPath, `{"quantity":0}`, "set", 200, empty},
		{"no quantity", "PUT", itemPath, `{}`, "", 400, `{"error":"quantity must be between 0 and 10"}`},
		{"text quantity", "PUT", itemPath, `{"quantity":"3"}`, "", 400, `{"error":"invalid JSON body"}`},
		{"set, bad id", "PUT", "/cart/items/1", `{"quantity":3}`, "", 404, `{"error":"offer not found"}`},
		{"remove", "DELETE", itemPath, ``, "remove", 200, empty},
		{"remove, bad id", "DELETE", "/cart/items/1", ``, "", 404, `{"error":"offer not found"}`},
		{"merge", "POST", "/cart/merge", `{"items":[]}`, "merge", 200, `{"items":[],"total_cents":0,"currency":"EUR","adjusted":[]}`},
		{"merge, bad JSON", "POST", "/cart/merge", `[`, "", 400, `{"error":"invalid JSON body"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &fakeService{}
			rec := send(service, tt.method, tt.path, tt.body)
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != tt.status || got != tt.want {
				t.Errorf("got %d %s, want %d %s", rec.Code, got, tt.status, tt.want)
			}
			if service.called != tt.called || tt.called != "" && service.userID != "user-1" {
				t.Errorf("called %q for %q, want %q", service.called, service.userID, tt.called)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		err    error
		status int
		want   string
	}{
		{shared.NotEnoughStockError{Available: 3}, 409, `{"available_count":3,"error":"only 3 available"}`},
		{shared.NotEnoughStockError{}, 409, `{"available_count":0,"error":"out of stock"}`},
		{shared.ErrCartCurrency, 409, `{"error":"only EUR offers can be added to the cart"}`},
		{shared.ErrInvalidQuantity, 400, `{"error":"quantity must be between 0 and 10"}`},
		{shared.ErrInvalidMergeQuantity, 400, `{"error":"every quantity must be 1 or more"}`},
		{shared.ErrOfferNotFound, 404, `{"error":"offer not found"}`},
		{errors.New("secret db details"), 500, `{"error":"internal error"}`},
	}
	for _, tt := range tests {
		rec := send(&fakeService{err: tt.err}, "PUT", itemPath, `{"quantity":3}`)
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != tt.status || got != tt.want {
			t.Errorf("%v: got %d %s, want %d %s", tt.err, rec.Code, got, tt.status, tt.want)
		}
	}
}

func TestNoUser(t *testing.T) {
	router := chi.NewRouter()
	Register(router, &fakeService{})
	for _, r := range [][2]string{{"GET", "/cart"}, {"PUT", itemPath}, {"DELETE", itemPath}, {"POST", "/cart/merge"}} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(r[0], r[1], nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", r[0], r[1], rec.Code)
		}
	}
}
