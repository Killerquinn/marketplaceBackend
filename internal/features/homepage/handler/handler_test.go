package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/homepage/dto"
)

type fakeService struct {
	page dto.Page
	err  error
}

func (f fakeService) Page(context.Context) (dto.Page, error) { return f.page, f.err }

func TestPage(t *testing.T) {
	tests := []struct {
		name    string
		service fakeService
		status  int
		body    string
	}{
		{"no blocks", fakeService{page: dto.Page{Blocks: []dto.Block{}}}, 200, `{"blocks":[]}`},
		{"banners have no title", fakeService{page: dto.Page{Blocks: []dto.Block{{Type: "banners", Items: []any{1}}}}}, 200,
			`{"blocks":[{"type":"banners","items":[1]}]}`},
		{"error details stay hidden", fakeService{err: errors.New("db password")}, 500, `{"error":"internal error"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := chi.NewRouter()
			Register(router, tt.service)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/homepage", nil))
			if body := strings.TrimSpace(rec.Body.String()); rec.Code != tt.status || body != tt.body {
				t.Errorf("got %d %s, want %d %s", rec.Code, body, tt.status, tt.body)
			}
		})
	}
}
