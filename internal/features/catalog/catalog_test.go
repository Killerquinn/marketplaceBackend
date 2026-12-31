// Package catalog_test runs the whole catalog over HTTP against sql/seed.sql.
package catalog_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/handler"
	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/repo"
	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/service"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/crypto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/dbtest"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/seed"
)

const buyableProducts = 42 // the seed has 44, one is sold out and one has inactive offers

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

func seededRouter(t *testing.T) http.Handler {
	t.Helper()
	pool := dbtest.Pool(t)
	// Twice, because the seed promises to be safe to run again.
	for range 2 {
		if err := seed.Run(context.Background(), pool, testCipher(t)); err != nil {
			t.Fatal(err)
		}
	}
	router := chi.NewRouter()
	handler.Register(router, service.New(repo.NewCatalog(pool)))
	return router
}

func testCipher(t *testing.T) *crypto.Cipher {
	t.Helper()
	cipher, err := crypto.New(strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	return cipher
}

func getJSON(t *testing.T, router http.Handler, target string, dst any) {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, body %s", target, rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatal(err)
	}
}

func slugs(page dto.Page) []string {
	var out []string
	for _, p := range page.Products {
		out = append(out, p.Slug)
	}
	return out
}

func TestSeededCatalog(t *testing.T) {
	router := seededRouter(t)

	for _, query := range []string{
		"sort=popular", "sort=popular&period=year", "sort=popular&period=month", "sort=popular&period=week",
		"sort=newest", "sort=price_asc", "sort=price_desc", "sort=discount",
	} {
		t.Run(query, func(t *testing.T) {
			var all dto.Page
			getJSON(t, router, "/catalog?limit=60&"+query, &all)
			if all.Total == nil || *all.Total != buyableProducts || len(all.Products) != buyableProducts {
				t.Fatalf("total = %v, products = %d, want %d", all.Total, len(all.Products), buyableProducts)
			}
			if slices.Contains(slugs(all), "hades-xbox-europe") || slices.Contains(slugs(all), "celeste-xbox-global") {
				t.Error("a product nobody can buy is listed")
			}

			var walked []string
			cursor := ""
			for range buyableProducts {
				var page dto.Page
				getJSON(t, router, "/catalog?limit=7&"+query+"&cursor="+cursor, &page)
				walked = append(walked, slugs(page)...)
				if page.NextCursor == nil {
					break
				}
				cursor = *page.NextCursor
			}
			if !slices.Equal(walked, slugs(all)) {
				t.Errorf("page by page gave %v, want %v", walked, slugs(all))
			}
		})
	}
}

func TestSeededSearch(t *testing.T) {
	router := seededRouter(t)

	for search, want := range map[string]string{
		"wicher":        "the-witcher-3-wild-hunt-steam-global",
		"eldn+ring":     "elden-ring-steam-global",
		"cyberpnk":      "cyberpunk-2077-steam-global",
		"hadse":         "hades-steam-global",
		"balders+gate":  "baldurs-gate-3-steam-global",
		"rezident+evil": "resident-evil-4-steam-europe",
		"spiderman":     "marvels-spider-man-remastered-steam-global",
	} {
		t.Run(search, func(t *testing.T) {
			var page dto.Page
			getJSON(t, router, "/catalog?q="+search, &page)
			if len(page.Products) == 0 || page.Products[0].Slug != want {
				t.Errorf("got %v, want %s first", slugs(page), want)
			}
		})
	}
}

func TestSeededFilters(t *testing.T) {
	router := seededRouter(t)

	var filters dto.Filters
	getJSON(t, router, "/catalog/filters", &filters)
	if len(filters.Types) != 5 || len(filters.Platforms) != 6 || len(filters.Regions) != 4 ||
		filters.MinPriceCents != 199 || filters.MaxPriceCents != 5699 {
		t.Errorf("filters = %+v", filters)
	}

	for _, option := range filters.Types {
		var page dto.Page
		getJSON(t, router, "/catalog?type="+option.Value, &page)
		if len(page.Products) == 0 {
			t.Errorf("the seed has no products of type %s", option.Value)
		}
	}
}
