// Package cart_test runs the whole cart over HTTP against a real database.
package cart_test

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
	"github.com/jackc/pgx/v5/pgxpool"
	authdto "github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/features/cart/dto"
	"github.com/killerquinn/marketplaceBackend/internal/features/cart/handler"
	"github.com/killerquinn/marketplaceBackend/internal/features/cart/repo"
	"github.com/killerquinn/marketplaceBackend/internal/features/cart/service"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/dbtest"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// tokenIsUserID signs in the user whose ID is in the session cookie.
type tokenIsUserID struct{}

func (tokenIsUserID) Authenticate(_ context.Context, token string) (authdto.CurrentUser, error) {
	return authdto.CurrentUser{ID: token}, nil
}

type fixture struct {
	t         *testing.T
	pool      *pgxpool.Pool
	router    *chi.Mux
	john, ann string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, pool: dbtest.Pool(t), router: chi.NewRouter()}
	f.router.Use(middlewares.RequireSession(tokenIsUserID{}))
	handler.Register(f.router, service.New(repo.NewCart(f.pool)))

	f.exec(`TRUNCATE users, products, platforms, regions, sellers, offers, digital_keys, cart_items CASCADE`)
	f.exec(`INSERT INTO platforms (slug, name) VALUES ('steam', 'Steam')`)
	f.exec(`INSERT INTO regions (code, name) VALUES ('GLOBAL', 'Global')`)
	f.john = f.id(`INSERT INTO users (username, email) VALUES ('john', 'john@test.com') RETURNING id`)
	f.ann = f.id(`INSERT INTO users (username, email) VALUES ('ann', 'ann@test.com') RETURNING id`)
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) id(sql string, args ...any) string {
	f.t.Helper()
	var id string
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) offer(title string, price, keys int) string {
	f.t.Helper()
	id := f.id(`
		WITH p AS (
			INSERT INTO products (slug, title, product_type, platform_id, region_id)
			SELECT $1, $1, 'game', pl.id, r.id FROM platforms pl, regions r RETURNING id
		), s AS (
			INSERT INTO sellers (name) VALUES ('seller') RETURNING id
		)
		INSERT INTO offers (product_id, seller_id, price_cents) SELECT p.id, s.id, $2 FROM p, s RETURNING id`, title, price)
	f.exec(`INSERT INTO digital_keys (offer_id, code_hash, code_encrypted) SELECT $1, gen_random_uuid(), '' FROM generate_series(1, $2::int)`, id, keys)
	return id
}

func (f *fixture) send(user, method, path string, body any) *httptest.ResponseRecorder {
	f.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		f.t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: middlewares.SessionCookie, Value: user})
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) ok(rec *httptest.ResponseRecorder) dto.MergedCart {
	f.t.Helper()
	var cart dto.MergedCart
	if rec.Code != http.StatusOK {
		f.t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		f.t.Fatal(err)
	}
	return cart
}

func (f *fixture) get(user string) dto.MergedCart {
	f.t.Helper()
	return f.ok(f.send(user, "GET", "/cart", nil))
}

func (f *fixture) put(user, offerID string, quantity int) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.send(user, "PUT", "/cart/items/"+offerID, map[string]int{"quantity": quantity})
}

func (f *fixture) merge(user string, items ...dto.GuestItem) dto.MergedCart {
	f.t.Helper()
	return f.ok(f.send(user, "POST", "/cart/merge", dto.MergeRequest{Items: items}))
}

func (f *fixture) assertError(rec *httptest.ResponseRecorder, status int, want string) {
	f.t.Helper()
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != status || got != want {
		f.t.Errorf("got %d %s, want %d %s", rec.Code, got, status, want)
	}
}

func (f *fixture) assertQuantities(cart dto.MergedCart, want map[string]int) {
	f.t.Helper()
	if len(cart.Items) != len(want) {
		f.t.Errorf("cart has %d items, want %d: %+v", len(cart.Items), len(want), cart.Items)
	}
	for _, item := range cart.Items {
		if item.Quantity != want[item.OfferID] {
			f.t.Errorf("%s: quantity = %d, want %d", item.Product.Title, item.Quantity, want[item.OfferID])
		}
	}
}

func TestPutSetsAndDeleteRemoves(t *testing.T) {
	f := newFixture(t)
	a, b := f.offer("A", 100, 5), f.offer("B", 1000, 5)

	f.assertQuantities(f.ok(f.put(f.john, a, 2)), map[string]int{a: 2})
	f.assertQuantities(f.ok(f.put(f.john, a, 3)), map[string]int{a: 3})
	cart := f.ok(f.put(f.john, b, 1))
	f.assertQuantities(cart, map[string]int{a: 3, b: 1})
	if cart.TotalCents != 1300 {
		t.Errorf("total = %d, want 1300", cart.TotalCents)
	}

	for range 2 { // the second time there is nothing to remove
		f.assertQuantities(f.ok(f.send(f.john, "DELETE", "/cart/items/"+a, nil)), map[string]int{b: 1})
	}
	f.assertQuantities(f.get(f.john), map[string]int{b: 1})
}

func TestPutZeroRemoves(t *testing.T) {
	f := newFixture(t)
	a, b := f.offer("A", 100, 5), f.offer("B", 100, 5)
	f.ok(f.put(f.john, a, 2))
	f.ok(f.put(f.john, b, 2))
	f.exec(`UPDATE offers SET is_active = false WHERE id = $1`, a)

	f.assertQuantities(f.ok(f.put(f.john, a, 0)), map[string]int{b: 2})
	f.assertQuantities(f.ok(f.put(f.john, b, 0)), nil)
}

func TestPutErrorsKeepTheCart(t *testing.T) {
	f := newFixture(t)
	a, inactive, soldOut, usd := f.offer("A", 100, 3), f.offer("Inactive", 100, 3), f.offer("Sold out", 100, 0), f.offer("USD", 100, 3)
	f.exec(`UPDATE offers SET is_active = false WHERE id = $1`, inactive)
	f.exec(`UPDATE offers SET currency = 'USD' WHERE id = $1`, usd)
	f.ok(f.put(f.john, a, 2))

	f.assertError(f.put(f.john, a, 4), 409, `{"available_count":3,"error":"only 3 available"}`)
	f.assertError(f.put(f.john, soldOut, 1), 409, `{"available_count":0,"error":"out of stock"}`)
	f.assertError(f.put(f.john, usd, 1), 409, `{"error":"only EUR offers can be added to the cart"}`)
	f.assertError(f.put(f.john, inactive, 1), 404, `{"error":"offer not found"}`)
	f.assertError(f.put(f.john, f.ann, 1), 404, `{"error":"offer not found"}`)
	f.assertError(f.put(f.john, a, 11), 400, `{"error":"quantity must be between 0 and 10"}`)
	f.assertQuantities(f.get(f.john), map[string]int{a: 2})
}

func TestMergeSumsAndCaps(t *testing.T) {
	f := newFixture(t)
	summed, stock, limit, fresh := f.offer("Summed", 100, 9), f.offer("Stock", 100, 4), f.offer("Limit", 100, 50), f.offer("Fresh", 100, 1)
	f.ok(f.put(f.john, summed, 2))
	f.ok(f.put(f.john, stock, 3))
	f.ok(f.put(f.john, limit, 8))

	cart := f.merge(f.john,
		dto.GuestItem{OfferID: summed, Quantity: 1},
		dto.GuestItem{OfferID: stock, Quantity: 3},
		dto.GuestItem{OfferID: limit, Quantity: 5},
		dto.GuestItem{OfferID: fresh, Quantity: 1},
		dto.GuestItem{OfferID: summed, Quantity: 2},
	)
	want := map[string]int{summed: 5, stock: 4, limit: 10, fresh: 1}
	f.assertQuantities(cart, want)
	f.assertQuantities(f.get(f.john), want)
	assertAdjusted(t, cart, dto.MergedItem{OfferID: stock, Requested: 6, Quantity: 4}, dto.MergedItem{OfferID: limit, Requested: 13, Quantity: 10})
}

func TestMergeSkipsButNeverDeletes(t *testing.T) {
	f := newFixture(t)
	saved, inactive, soldOut, usd, good := f.offer("Saved", 100, 2), f.offer("Inactive", 100, 2), f.offer("Sold out", 100, 0), f.offer("USD", 100, 2), f.offer("Good", 100, 2)
	f.ok(f.put(f.john, saved, 2))
	f.exec(`UPDATE digital_keys SET status = 'sold', sold_at = now() WHERE offer_id = $1`, saved)
	f.exec(`UPDATE offers SET is_active = false WHERE id = $1`, inactive)
	f.exec(`UPDATE offers SET currency = 'USD' WHERE id = $1`, usd)

	unknown := f.ann
	cart := f.merge(f.john,
		dto.GuestItem{OfferID: saved, Quantity: 1},
		dto.GuestItem{OfferID: inactive, Quantity: 1},
		dto.GuestItem{OfferID: soldOut, Quantity: 1},
		dto.GuestItem{OfferID: usd, Quantity: 1},
		dto.GuestItem{OfferID: unknown, Quantity: 1},
		dto.GuestItem{OfferID: "broken", Quantity: 1},
		dto.GuestItem{OfferID: good, Quantity: 1},
	)
	f.assertQuantities(cart, map[string]int{saved: 2, good: 1})
	assertAdjusted(t, cart,
		dto.MergedItem{OfferID: saved, Requested: 3, Quantity: 2},
		dto.MergedItem{OfferID: inactive, Requested: 1},
		dto.MergedItem{OfferID: soldOut, Requested: 1},
		dto.MergedItem{OfferID: usd, Requested: 1},
		dto.MergedItem{OfferID: unknown, Requested: 1},
		dto.MergedItem{OfferID: "broken", Requested: 1},
	)
	for _, item := range cart.Items {
		if item.Unavailable != (item.OfferID == saved) {
			t.Errorf("%s: unavailable = %v", item.Product.Title, item.Unavailable)
		}
	}
}

func assertAdjusted(t *testing.T, cart dto.MergedCart, want ...dto.MergedItem) {
	t.Helper()
	if len(cart.Adjusted) != len(want) {
		t.Errorf("adjusted = %+v, want %+v", cart.Adjusted, want)
	}
	for _, item := range want {
		if !slices.Contains(cart.Adjusted, item) {
			t.Errorf("%+v is missing from adjusted %+v", item, cart.Adjusted)
		}
	}
}

func TestUnavailableItemsStayButAreNotCounted(t *testing.T) {
	f := newFixture(t)
	good, inactive, short := f.offer("Good", 1000, 2), f.offer("Inactive", 500, 2), f.offer("Short", 2000, 3)
	f.ok(f.put(f.john, good, 2))
	f.ok(f.put(f.john, inactive, 1))
	f.ok(f.put(f.john, short, 3))

	f.exec(`UPDATE offers SET is_active = false WHERE id = $1`, inactive)
	f.exec(`UPDATE digital_keys SET status = 'sold', sold_at = now() WHERE id IN (SELECT id FROM digital_keys WHERE offer_id = $1 LIMIT 2)`, short)
	f.exec(`UPDATE offers SET price_cents = 1100 WHERE id = $1`, good) // the total follows the current price

	cart := f.get(f.john)
	f.assertQuantities(cart, map[string]int{good: 2, inactive: 1, short: 3})
	if cart.TotalCents != 2200 {
		t.Errorf("total = %d, want 2200", cart.TotalCents)
	}
	available := map[string]int{good: 2, inactive: 0, short: 1}
	for _, item := range cart.Items {
		if item.Unavailable != (item.OfferID != good) || item.AvailableCount != available[item.OfferID] {
			t.Errorf("%s: unavailable = %v, available = %d", item.Product.Title, item.Unavailable, item.AvailableCount)
		}
	}
}

func TestUsersHaveSeparateCarts(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 9)
	f.ok(f.put(f.john, a, 2))

	f.assertQuantities(f.get(f.ann), nil)
	f.ok(f.send(f.ann, "DELETE", "/cart/items/"+a, nil))
	f.ok(f.put(f.ann, a, 0))
	f.assertQuantities(f.get(f.john), map[string]int{a: 2})

	f.assertQuantities(f.merge(f.ann, dto.GuestItem{OfferID: a, Quantity: 3}), map[string]int{a: 3})
	f.ok(f.put(f.ann, a, 5))
	f.assertQuantities(f.get(f.john), map[string]int{a: 2})
}

func TestCartReservesNothing(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 2)
	f.ok(f.put(f.john, a, 2))
	f.merge(f.ann, dto.GuestItem{OfferID: a, Quantity: 2})
	if n := f.id(`SELECT count(*)::text FROM digital_keys WHERE status = 'available'`); n != "2" {
		t.Errorf("%s keys are available, want 2", n)
	}
}
