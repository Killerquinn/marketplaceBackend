// Package homepage_test runs the homepage over HTTP against a real database.
package homepage_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	catalogrepo "github.com/killerquinn/marketplaceBackend/internal/features/catalog/repo"
	catalogservice "github.com/killerquinn/marketplaceBackend/internal/features/catalog/service"
	"github.com/killerquinn/marketplaceBackend/internal/features/homepage/handler"
	"github.com/killerquinn/marketplaceBackend/internal/features/homepage/repo"
	"github.com/killerquinn/marketplaceBackend/internal/features/homepage/service"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/crypto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/dbtest"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/seed"
	"go.uber.org/zap"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

type block struct {
	Type  string           `json:"type"`
	Title string           `json:"title"`
	Items []map[string]any `json:"items"`
}

type fixture struct {
	t    *testing.T
	pool *pgxpool.Pool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, pool: dbtest.Pool(t)}
	f.exec(`TRUNCATE banners, products, platforms, regions, sellers, offers, digital_keys CASCADE`)
	f.exec(`INSERT INTO platforms (slug, name) VALUES ('steam', 'Steam')`)
	f.exec(`INSERT INTO regions (code, name) VALUES ('GLOBAL', 'Global')`)
	f.exec(`INSERT INTO sellers (name) VALUES ('seller')`)
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

// product creates a game with one offer and the given number of available keys.
func (f *fixture) product(slug string, daysAgo, price int, listPrice *int, keys int) {
	f.t.Helper()
	f.exec(`
		INSERT INTO products (slug, title, product_type, platform_id, region_id, created_at)
		SELECT $1, $1, 'game', pl.id, r.id, now() - make_interval(days => $2) FROM platforms pl, regions r`, slug, daysAgo)
	f.exec(`
		INSERT INTO offers (product_id, seller_id, price_cents, list_price_cents)
		SELECT p.id, s.id, $2, $3 FROM products p, sellers s WHERE p.slug = $1`, slug, price, listPrice)
	f.exec(`
		INSERT INTO digital_keys (offer_id, code_hash, code_encrypted)
		SELECT o.id, gen_random_uuid(), '' FROM offers o JOIN products p ON p.id = o.product_id, generate_series(1, $2)
		WHERE p.slug = $1`, slug, keys)
}

func (f *fixture) sales(slug string, count, daysAgo int) {
	f.t.Helper()
	f.exec(`
		INSERT INTO digital_keys (offer_id, code_hash, code_encrypted, status, sold_at)
		SELECT o.id, gen_random_uuid(), '', 'sold', now() - make_interval(days => $3)
		FROM offers o JOIN products p ON p.id = o.product_id, generate_series(1, $2)
		WHERE p.slug = $1`, slug, count, daysAgo)
}

func (f *fixture) blocks() []block {
	f.t.Helper()
	router := chi.NewRouter()
	catalog := catalogservice.New(catalogrepo.NewCatalog(f.pool))
	handler.Register(router, service.New(zap.NewNop(), repo.NewBanners(f.pool), catalog))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/homepage", nil))
	if rec.Code != http.StatusOK {
		f.t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var page struct {
		Blocks []block `json:"blocks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		f.t.Fatal(err)
	}
	if page.Blocks == nil {
		f.t.Fatal("blocks is null")
	}
	return page.Blocks
}

func types(blocks []block) []string {
	var out []string
	for _, b := range blocks {
		out = append(out, b.Type)
	}
	return out
}

// values returns one field of every item in a block, or nil if the block is missing.
func values(blocks []block, kind, field string) []string {
	var out []string
	for _, b := range blocks {
		if b.Type == kind {
			for _, item := range b.Items {
				out = append(out, fmt.Sprint(item[field]))
			}
		}
	}
	return out
}

func assertValues(t *testing.T, blocks []block, kind, field string, want ...string) {
	t.Helper()
	if got := values(blocks, kind, field); !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", kind, got, want)
	}
}

func TestInactiveBannersAreHidden(t *testing.T) {
	f := newFixture(t)
	f.exec(`
		INSERT INTO banners (title, image_url, link_url, position, starts_at, ends_at) VALUES
		('running', 'i', '/store', 3, now() - interval '1 day', now() + interval '1 day'),
		('always', 'i', '/store', 1, NULL, NULL),
		('started', 'i', '/store', 2, now() - interval '1 day', NULL),
		('ending', 'i', '/store', 4, NULL, now() + interval '1 day'),
		('scheduled', 'i', '/store', 0, now() + interval '1 day', NULL),
		('expired', 'i', '/store', 0, NULL, now() - interval '1 day')`)

	blocks := f.blocks()
	assertValues(t, blocks, "banners", "title", "always", "started", "running", "ending")
	if got := types(blocks); !slices.Equal(got, []string{"banners"}) {
		t.Errorf("empty blocks are shown: %v", got)
	}
}

func TestEverythingIsEmpty(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO banners (title, image_url, link_url, position, ends_at) VALUES ('expired', 'i', '/', 1, now() - interval '1 day')`)
	f.product("sold-out", 1, 100, nil, 0)
	if blocks := f.blocks(); len(blocks) != 0 {
		t.Errorf("blocks = %v", blocks)
	}
}

func TestBestSellers(t *testing.T) {
	f := newFixture(t)
	// p1 is the newest, p10 the oldest.
	var newest []string
	for i := 1; i <= 10; i++ {
		slug := fmt.Sprintf("p%d", i)
		f.product(slug, i, 1000, nil, 1)
		newest = append(newest, slug)
	}
	f.sales("p10", 50, 31) // too old to count

	blocks := f.blocks()
	assertValues(t, blocks, "best_sellers", "slug", newest[:8]...)
	assertValues(t, blocks, "new", "slug", newest[:8]...)

	f.sales("p9", 2, 5)
	f.sales("p2", 3, 29)
	assertValues(t, f.blocks(), "best_sellers", "slug", "p2", "p9", "p1", "p3", "p4", "p5", "p6", "p7")
}

func TestDealsAndLowestPrices(t *testing.T) {
	f := newFixture(t)
	list := 6000
	f.product("cheap", 1, 100, nil, 1)
	f.product("half", 1, 3000, &list, 1)
	f.product("ninety", 1, 600, &list, 1)
	f.product("not-reduced", 1, 6000, &list, 1)
	f.product("sold-out", 1, 1, &list, 0)

	blocks := f.blocks()
	assertValues(t, blocks, "deals", "slug", "ninety", "half")
	assertValues(t, blocks, "lowest_prices", "slug", "cheap", "ninety", "half", "not-reduced")

	f.exec(`UPDATE offers SET list_price_cents = NULL`)
	if got := types(f.blocks()); !slices.Equal(got, []string{"best_sellers", "lowest_prices", "new"}) {
		t.Errorf("blocks without discounts = %v", got)
	}
}

func TestSeededHomepage(t *testing.T) {
	f := newFixture(t)
	f.exec(`TRUNCATE products, platforms, regions, sellers CASCADE`)
	cipher, err := crypto.New(strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := seed.Run(context.Background(), f.pool, cipher); err != nil {
			t.Fatal(err)
		}
	}

	blocks := f.blocks()
	if got := types(blocks); !slices.Equal(got, []string{"banners", "best_sellers", "deals", "lowest_prices", "new"}) {
		t.Fatalf("blocks = %v", got)
	}
	assertValues(t, blocks, "banners", "size", "large", "large", "large", "large")
	for _, b := range blocks[1:] {
		if len(b.Items) != 8 || b.Title == "" {
			t.Errorf("%s: %d items, title %q", b.Type, len(b.Items), b.Title)
		}
		for _, field := range []string{"slug", "title", "cover_url", "platform", "region", "price_cents"} {
			if _, ok := b.Items[0][field]; !ok {
				t.Errorf("%s: no %s", b.Type, field)
			}
		}
	}
	if slices.Equal(values(blocks, "best_sellers", "slug"), values(blocks, "new", "slug")) {
		t.Error("best sellers are the same as new arrivals")
	}
}
