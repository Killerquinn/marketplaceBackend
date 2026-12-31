package catalog_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/dbtest"
)

func TestEveryCatalogCardMatchesItsProductPage(t *testing.T) {
	router := seededRouter(t)

	var catalog dto.Page
	getJSON(t, router, "/catalog?limit=60", &catalog)
	for _, card := range catalog.Products {
		var page dto.ProductPage
		getJSON(t, router, "/products/"+card.Slug, &page)
		if page.Title != card.Title || page.Platform != card.Platform || page.Region.Name != card.Region || page.Type != card.Type {
			t.Errorf("%s: page = %+v, card = %+v", card.Slug, page, card)
		}
		if page.MinPriceCents == nil || *page.MinPriceCents != card.PriceCents || page.Currency == nil || *page.Currency != card.Currency {
			t.Errorf("%s: page price = %v, card price = %d", card.Slug, page.MinPriceCents, card.PriceCents)
		}
		if len(page.Offers) < 1 {
			t.Errorf("%s has no offers", card.Slug)
		}
	}
}

func TestOutOfStockProductPage(t *testing.T) {
	router := seededRouter(t)
	for _, slug := range []string{"hades-xbox-europe", "celeste-xbox-global"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/products/"+slug, nil))
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, `"offers":[]`) ||
			!strings.Contains(body, `"min_price_cents":null`) || !strings.Contains(body, `"currency":null`) {
			t.Errorf("%s: status = %d, body %s", slug, rec.Code, body)
		}
	}
}

func TestUnknownProductPage(t *testing.T) {
	router := seededRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/products/no-such-product", nil))
	if rec.Code != http.StatusNotFound || strings.TrimSpace(rec.Body.String()) != `{"error":"product not found"}` {
		t.Errorf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestKeyCodesAreNeverReturned(t *testing.T) {
	router := seededRouter(t)
	const slug = "elden-ring-steam-global"

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/products/"+slug, nil))
	body := rec.Body.String()

	rows, err := dbtest.Pool(t).Query(context.Background(), `
		SELECT k.code_encrypted
		FROM digital_keys k
		JOIN offers o ON o.id = k.offer_id
		JOIN products p ON p.id = o.product_id
		WHERE p.slug = $1`, slug)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil || len(codes) == 0 {
		t.Fatalf("no codes to check: %v", err)
	}
	cipher := testCipher(t)
	for _, encrypted := range codes {
		code, err := cipher.Decrypt(encrypted)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body, code) {
			t.Fatalf("key %s is in the response", code)
		}
	}
}
