package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

func (f *fakeService) Product(_ context.Context, slug string) (dto.ProductPage, error) {
	f.slug, f.called = slug, true
	return dto.ProductPage{Slug: slug, Offers: []dto.Offer{}}, f.err
}

func TestProductOutOfStockJSON(t *testing.T) {
	service := &fakeService{}
	rec := get(service, "/products/elden-ring")
	if rec.Code != http.StatusOK || service.slug != "elden-ring" {
		t.Fatalf("status = %d, slug = %q", rec.Code, service.slug)
	}
	want := `{"id":"","slug":"elden-ring","title":"","description":"","type":"","cover_url":null,"platform":"",` +
		`"region":{"code":"","name":""},"min_price_cents":null,"currency":null,"offers":[]}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestProductErrors(t *testing.T) {
	rec := get(&fakeService{err: shared.ErrProductNotFound}, "/products/missing")
	if rec.Code != http.StatusNotFound || strings.TrimSpace(rec.Body.String()) != `{"error":"product not found"}` {
		t.Errorf("status = %d, body %s", rec.Code, rec.Body)
	}

	rec = get(&fakeService{err: errors.New("secret db details")}, "/products/elden")
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("status = %d, body %s", rec.Code, rec.Body)
	}

	for _, slug := range []string{"%00", "%ff"} {
		service := &fakeService{}
		if rec := get(service, "/products/"+slug); rec.Code != http.StatusNotFound || service.called {
			t.Errorf("%s: status = %d, service called = %v", slug, rec.Code, service.called)
		}
	}
}
