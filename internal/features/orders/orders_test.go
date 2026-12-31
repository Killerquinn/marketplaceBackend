// Package orders_test runs the orders over HTTP against a real database.
package orders_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	authdto "github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	"github.com/killerquinn/marketplaceBackend/internal/features/orders/handler"
	"github.com/killerquinn/marketplaceBackend/internal/features/orders/repo"
	"github.com/killerquinn/marketplaceBackend/internal/features/orders/service"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/crypto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/dbtest"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/payments"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

// tokenIsUserID signs in the user whose ID is in the session cookie.
type tokenIsUserID struct{}

func (tokenIsUserID) Authenticate(_ context.Context, token string) (authdto.CurrentUser, error) {
	return authdto.CurrentUser{ID: token}, nil
}

// provider is the mock with a hook that runs before the charge.
type provider struct {
	payments.MockProvider
	before func() error
}

func (p *provider) Charge(ctx context.Context, order dto.Order) (string, error) {
	if p.before != nil {
		if err := p.before(); err != nil {
			return "", err
		}
	}
	return p.MockProvider.Charge(ctx, order)
}

type fixture struct {
	t         *testing.T
	pool      *pgxpool.Pool
	repo      *repo.Orders
	router    *chi.Mux
	provider  *provider
	cipher    *crypto.Cipher
	john, ann string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cipher, err := crypto.New(strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, pool: dbtest.Pool(t), router: chi.NewRouter(), provider: &provider{}, cipher: cipher}
	f.repo = repo.NewOrders(f.pool)
	f.router.Use(middlewares.RequireSession(tokenIsUserID{}))
	handler.Register(f.router, service.New(zap.NewNop(), f.repo, f.provider, cipher))

	f.exec(`TRUNCATE users, products, platforms, regions, sellers, offers, digital_keys, cart_items, orders, payments CASCADE`)
	f.exec(`INSERT INTO platforms (slug, name) VALUES ('steam', 'Steam')`)
	f.exec(`INSERT INTO regions (code, name) VALUES ('GLOBAL', 'Global')`)
	f.john, f.ann = f.user("john"), f.user("ann")
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) text(sql string, args ...any) string {
	f.t.Helper()
	var value string
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(&value); err != nil {
		f.t.Fatal(err)
	}
	return value
}

func (f *fixture) user(name string) string {
	f.t.Helper()
	return f.text(`INSERT INTO users (username, email) VALUES ($1::text, $1::text || '@test.com') RETURNING id::text`, name)
}

// offer creates a product called title with one offer. Its codes are title-1, title-2 and so on.
func (f *fixture) offer(title string, price, keys int) string {
	f.t.Helper()
	id := f.text(`
		WITH p AS (
			INSERT INTO products (slug, title, product_type, platform_id, region_id)
			SELECT $1::text, $1::text, 'game', pl.id, r.id FROM platforms pl, regions r RETURNING id
		), s AS (
			INSERT INTO sellers (name) VALUES ('seller of ' || $1::text) RETURNING id
		)
		INSERT INTO offers (product_id, seller_id, price_cents) SELECT p.id, s.id, $2 FROM p, s RETURNING id::text`, title, price)
	for n := range keys {
		code := fmt.Sprintf("%s-%d", title, n+1)
		f.exec(`INSERT INTO digital_keys (offer_id, code_hash, code_encrypted) VALUES ($1, $2, $3)`, id, f.cipher.Hash(code), f.cipher.Encrypt(code))
	}
	return id
}

func (f *fixture) cart(userID, offerID string, quantity int) {
	f.t.Helper()
	f.exec(`INSERT INTO cart_items (user_id, offer_id, quantity) VALUES ($1, $2, $3)`, userID, offerID, quantity)
}

func (f *fixture) send(userID, method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.AddCookie(&http.Cookie{Name: middlewares.SessionCookie, Value: userID})
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) decode(rec *httptest.ResponseRecorder, status int, dst any) {
	f.t.Helper()
	if rec.Code != status {
		f.t.Fatalf("status = %d, want %d, body %s", rec.Code, status, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		f.t.Fatal(err)
	}
}

// order puts one offer in the cart and places the order.
func (f *fixture) order(userID, offerID string, quantity int) dto.Order {
	f.t.Helper()
	f.cart(userID, offerID, quantity)
	var order dto.Order
	f.decode(f.send(userID, "POST", "/orders"), 201, &order)
	return order
}

func (f *fixture) get(userID, orderID string) dto.Order {
	f.t.Helper()
	var order dto.Order
	f.decode(f.send(userID, "GET", "/orders/"+orderID), 200, &order)
	return order
}

func (f *fixture) pay(userID, orderID string) *httptest.ResponseRecorder {
	return f.send(userID, "POST", "/orders/"+orderID+"/pay")
}

// expire moves the end of the reservation into the past.
func (f *fixture) expire(orderID string) {
	f.t.Helper()
	f.exec(`UPDATE orders SET expires_at = now() - interval '1 second' WHERE id = $1`, orderID)
	f.exec(`
		UPDATE digital_keys k SET reserved_until = now() - interval '1 second'
		FROM order_items oi WHERE oi.id = k.order_item_id AND oi.order_id = $1`, orderID)
}

func (f *fixture) assertError(rec *httptest.ResponseRecorder, status int, want string) {
	f.t.Helper()
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != status || got != want {
		f.t.Errorf("got %d %s, want %d %s", rec.Code, got, status, want)
	}
}

// assertKeys checks the offer's keys as "available/reserved/sold".
func (f *fixture) assertKeys(offerID, want string) {
	f.t.Helper()
	got := f.text(`
		SELECT concat_ws('/', count(*) FILTER (WHERE status = 'available' AND order_item_id IS NULL AND reserved_until IS NULL),
		       count(*) FILTER (WHERE status = 'reserved' AND order_item_id IS NOT NULL),
		       count(*) FILTER (WHERE status = 'sold' AND order_item_id IS NOT NULL AND reserved_until IS NULL))
		FROM digital_keys WHERE offer_id = $1`, offerID)
	if got != want {
		f.t.Errorf("keys = %s, want %s", got, want)
	}
}

func (f *fixture) assertCount(table, where string, want int) {
	f.t.Helper()
	if got := f.text(`SELECT count(*)::text FROM ` + table + ` WHERE ` + where); got != fmt.Sprint(want) {
		f.t.Errorf("%s with %s: %s, want %d", table, where, got, want)
	}
}

func (f *fixture) assertStatus(orderID, want string) {
	f.t.Helper()
	if got := f.text(`SELECT status FROM orders WHERE id = $1`, orderID); got != want {
		f.t.Errorf("order is %s, want %s", got, want)
	}
}

const (
	expired = `{"error":"the reservation has expired"}`
	closed  = `{"error":"this order has failed or was cancelled"}`
	missing = `{"error":"order not found"}`
)

func TestCreateReservesKeysAndClearsTheCart(t *testing.T) {
	f := newFixture(t)
	a, b := f.offer("A", 1000, 5), f.offer("B", 250, 3)
	f.cart(f.john, a, 2)
	f.cart(f.ann, a, 1)

	order := f.order(f.john, b, 3)
	if order.ID == "" || order.Status != "pending" || order.TotalCents != 2750 || order.Currency != "EUR" || len(order.Items) != 2 {
		t.Fatalf("order = %+v", order)
	}
	first := order.Items[0]
	if first.OfferID != a || first.Quantity != 2 || first.UnitPriceCents != 1000 || first.LineTotalCents != 2000 ||
		first.Product.Title != "A" || first.Seller.Name != "seller of A" {
		t.Errorf("item = %+v", first)
	}
	if left := time.Until(order.ExpiresAt); left < 14*time.Minute || left > 15*time.Minute {
		t.Errorf("expires in %s, want 15 minutes", left)
	}
	f.assertKeys(a, "3/2/0")
	f.assertKeys(b, "0/3/0")
	f.assertCount("digital_keys k JOIN order_items oi ON oi.id = k.order_item_id JOIN orders o ON o.id = oi.order_id",
		"k.reserved_until = o.expires_at AND k.offer_id = oi.offer_id", 5)
	f.assertCount("cart_items", "user_id = '"+f.john+"'", 0)
	f.assertCount("cart_items", "user_id = '"+f.ann+"'", 1)

	f.assertError(f.send(f.john, "POST", "/orders"), 400, `{"error":"the cart is empty"}`)
}

func TestShortageRollsEverythingBack(t *testing.T) {
	f := newFixture(t)
	good, short, inactive, usd := f.offer("Good", 100, 5), f.offer("Short", 100, 1), f.offer("Inactive", 100, 5), f.offer("USD", 100, 5)
	f.exec(`UPDATE offers SET is_active = false WHERE id = $1`, inactive)
	f.exec(`UPDATE offers SET currency = 'USD' WHERE id = $1`, usd)
	for _, offer := range []string{good, short, inactive, usd} {
		f.cart(f.john, offer, 2)
	}

	var body struct {
		Error string
		Items []shared.UnavailableItem
	}
	f.decode(f.send(f.john, "POST", "/orders"), 409, &body)
	want := []shared.UnavailableItem{
		{OfferID: short, Title: "Short", Requested: 2, AvailableCount: 1},
		{OfferID: inactive, Title: "Inactive", Requested: 2},
		{OfferID: usd, Title: "USD", Requested: 2},
	}
	if body.Error != "some items are unavailable" || len(body.Items) != len(want) {
		t.Errorf("body = %+v", body)
	}
	for _, item := range want {
		if !slices.Contains(body.Items, item) {
			t.Errorf("%+v is missing from %+v", item, body.Items)
		}
	}
	f.assertCount("orders", "true", 0)
	f.assertCount("order_items", "true", 0)
	f.assertCount("cart_items", "quantity = 2", 4)
	f.assertKeys(good, "5/0/0")
	f.assertKeys(short, "1/0/0")
}

// atOnce sends the requests at the same time and returns the sorted status codes.
func atOnce(sends ...func() *httptest.ResponseRecorder) []int {
	codes := make([]int, len(sends))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, send := range sends {
		wg.Go(func() {
			<-start
			codes[i] = send().Code
		})
	}
	close(start)
	wg.Wait()
	slices.Sort(codes)
	return codes
}

func TestTwoBuyersOneKey(t *testing.T) {
	f := newFixture(t)
	for round := range 20 {
		offer := f.offer(fmt.Sprint("Last key ", round), 100, 1)
		john, ann := f.user(fmt.Sprint("john", round)), f.user(fmt.Sprint("ann", round))
		f.cart(john, offer, 1)
		f.cart(ann, offer, 1)

		codes := atOnce(
			func() *httptest.ResponseRecorder { return f.send(john, "POST", "/orders") },
			func() *httptest.ResponseRecorder { return f.send(ann, "POST", "/orders") },
		)
		if !slices.Equal(codes, []int{201, 409}) {
			t.Fatalf("codes = %v, want 201 and 409", codes)
		}
		f.assertKeys(offer, "0/1/0")
		f.assertCount("cart_items", "offer_id = '"+offer+"'", 1)
	}
}

func TestDoubleClickCreatesOneOrder(t *testing.T) {
	f := newFixture(t)
	for round := range 20 {
		offer, buyer := f.offer(fmt.Sprint("Game ", round), 100, 5), f.user(fmt.Sprint("buyer", round))
		f.cart(buyer, offer, 1)
		place := func() *httptest.ResponseRecorder { return f.send(buyer, "POST", "/orders") }
		if codes := atOnce(place, place); !slices.Equal(codes, []int{201, 400}) {
			t.Fatalf("codes = %v, want 201 and 400", codes)
		}
		f.assertKeys(offer, "4/1/0")
	}
}

func TestOneUnpaidOrder(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 2)
	first := f.order(f.john, a, 2)

	f.cart(f.john, a, 1)
	f.assertError(f.send(f.john, "POST", "/orders"), 409, `{"error":"you already have an unpaid order","order_id":"`+first.ID+`"}`)

	// Once it expires, its own keys can be ordered again.
	f.expire(first.ID)
	var second dto.Order
	f.decode(f.send(f.john, "POST", "/orders"), 201, &second)
	f.assertStatus(first.ID, "failed")
	f.assertKeys(a, "1/1/0")

	f.decode(f.pay(f.john, second.ID), 200, &second)
	f.order(f.john, a, 1)
}

func TestPay(t *testing.T) {
	f := newFixture(t)
	a, b := f.offer("A", 1000, 3), f.offer("B", 100, 1)
	f.cart(f.john, a, 2)
	order := f.order(f.john, b, 1)

	var firstRef string
	for range 2 { // the second payment must change nothing
		var paid dto.Order
		f.decode(f.pay(f.john, order.ID), 200, &paid)
		if paid.Status != "paid" || paid.TotalCents != 2100 || len(paid.Items) != 2 || len(paid.Items[0].Keys) != 2 || !slices.Equal(paid.Items[1].Keys, []string{"B-1"}) {
			t.Errorf("order = %+v", paid)
		}
		if keys := paid.Items[0].Keys; keys[0] == keys[1] || !strings.HasPrefix(keys[0], "A-") || !strings.HasPrefix(keys[1], "A-") {
			t.Errorf("keys = %v, want two different ones of A", keys)
		}
		f.assertKeys(a, "1/0/2")
		f.assertKeys(b, "0/0/1")
		f.assertCount("digital_keys", "status = 'sold' AND sold_at IS NOT NULL", 3)
		f.assertCount("payments", "provider = 'mock' AND status = 'paid'", 1)
		f.assertCount("payments", "true", 1)

		ref := f.text(`SELECT provider_ref FROM payments`)
		if firstRef == "" {
			firstRef = ref
		}
		if ref == "" || ref != firstRef {
			t.Errorf("ref = %q, first was %q", ref, firstRef)
		}
	}
}

func TestPayTwiceAtOnceChargesOnce(t *testing.T) {
	f := newFixture(t)
	order := f.order(f.john, f.offer("A", 100, 1), 1)
	charges := 0 // safe, because the order lock lets one payment through at a time
	f.provider.before = func() error { charges++; return nil }

	pay := func() *httptest.ResponseRecorder { return f.pay(f.john, order.ID) }
	if codes := atOnce(pay, pay, pay); !slices.Equal(codes, []int{200, 200, 200}) || charges != 1 {
		t.Errorf("codes = %v, charges = %d", codes, charges)
	}
}

func TestPayAfterTheReservationExpired(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 2)
	order := f.order(f.john, a, 2)
	f.expire(order.ID)

	f.assertError(f.pay(f.john, order.ID), 409, expired)
	f.assertStatus(order.ID, "failed")
	f.assertKeys(a, "2/0/0")
	f.assertCount("payments", "true", 0)
	f.assertError(f.pay(f.john, order.ID), 409, closed)
}

func TestKeysTakenByAnotherOrderStayThere(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 2)
	johns := f.order(f.john, a, 2)
	f.expire(johns.ID)
	anns := f.order(f.ann, a, 1)

	f.assertError(f.pay(f.john, johns.ID), 409, expired)
	f.assertKeys(a, "1/1/0")
	var paid dto.Order
	f.decode(f.pay(f.ann, anns.ID), 200, &paid)
	f.assertKeys(a, "1/0/1")
}

func TestPayNeedsEveryKey(t *testing.T) {
	f := newFixture(t)
	order := f.order(f.john, f.offer("A", 100, 2), 2)
	f.exec(`UPDATE digital_keys SET order_item_id = NULL WHERE id = (SELECT id FROM digital_keys LIMIT 1)`)
	f.assertError(f.pay(f.john, order.ID), 409, expired)
	f.assertCount("payments", "true", 0)
}

func TestReservationEndsDuringThePayment(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 1)
	order := f.order(f.john, a, 1)
	f.cart(f.ann, a, 1)
	f.exec(`UPDATE orders SET expires_at = now() + interval '200 milliseconds'`)
	f.exec(`UPDATE digital_keys SET reserved_until = now() + interval '200 milliseconds'`)

	annsCode := 0
	f.provider.before = func() error {
		time.Sleep(300 * time.Millisecond)
		annsCode = f.send(f.ann, "POST", "/orders").Code
		_, err := f.repo.FailOverdue(context.Background(), 10)
		return err
	}
	var paid dto.Order
	f.decode(f.pay(f.john, order.ID), 200, &paid)
	if annsCode != 409 {
		t.Errorf("another order got %d during the payment, want 409", annsCode)
	}
	f.assertKeys(a, "0/0/1")
}

func TestDeclinedPayment(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 1)
	order := f.order(f.john, a, 1)
	f.provider.before = func() error { return fmt.Errorf("card: %w", shared.ErrPaymentDeclined) }

	f.assertError(f.pay(f.john, order.ID), 402, `{"error":"payment declined"}`)
	f.assertStatus(order.ID, "cancelled")
	f.assertKeys(a, "1/0/0")
	f.assertCount("payments", "status = 'cancelled' AND provider_ref IS NULL", 1)
	f.assertError(f.pay(f.john, order.ID), 409, closed)
}

func TestProviderFailureKeepsTheOrderPending(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 1)
	order := f.order(f.john, a, 1)
	f.provider.before = func() error { return errors.New("secret network details") }

	f.assertError(f.pay(f.john, order.ID), 500, `{"error":"internal error"}`)
	f.assertStatus(order.ID, "pending")
	f.assertKeys(a, "0/1/0")
	f.assertCount("payments", "true", 0)
}

func TestKeysAreShownOnlyInASinglePaidOrder(t *testing.T) {
	f := newFixture(t)
	a := f.offer("SECRET", 100, 1)
	f.cart(f.john, a, 1)
	hasKeys := func(rec *httptest.ResponseRecorder) bool {
		return strings.Contains(rec.Body.String(), "SECRET-1") || strings.Contains(rec.Body.String(), `"keys"`)
	}

	created := f.send(f.john, "POST", "/orders")
	var order dto.Order
	f.decode(created, 201, &order)
	if hasKeys(created) || hasKeys(f.send(f.john, "GET", "/orders/"+order.ID)) {
		t.Error("an unpaid order shows its keys")
	}

	f.decode(f.pay(f.john, order.ID), 200, &order)
	if got := f.get(f.john, order.ID).Items[0].Keys; !slices.Equal(got, []string{"SECRET-1"}) {
		t.Errorf("keys = %v", got)
	}
	if hasKeys(f.send(f.john, "GET", "/orders")) {
		t.Error("the history shows keys")
	}
}

func TestOtherUsersOrder(t *testing.T) {
	f := newFixture(t)
	order := f.order(f.john, f.offer("A", 100, 1), 1)
	check := func() {
		t.Helper()
		f.assertError(f.send(f.ann, "GET", "/orders/"+order.ID), 404, missing)
		f.assertError(f.pay(f.ann, order.ID), 404, missing)
		var page dto.Page
		f.decode(f.send(f.ann, "GET", "/orders"), 200, &page)
		if len(page.Orders) != 0 {
			t.Errorf("ann sees %+v", page.Orders)
		}
	}
	check()
	f.assertStatus(order.ID, "pending")
	f.decode(f.pay(f.john, order.ID), 200, &order)
	check()

	f.assertError(f.send(f.john, "GET", "/orders/"+f.ann), 404, missing)
}

func TestViewingFailsOverdueOrders(t *testing.T) {
	for _, path := range []string{"/orders", "/orders/"} {
		f := newFixture(t)
		a := f.offer("A", 100, 2)
		order, anns := f.order(f.john, a, 1), f.order(f.ann, a, 1)
		f.expire(order.ID)
		if path == "/orders/" {
			path += order.ID
		}
		if body := f.send(f.john, "GET", path).Body.String(); !strings.Contains(body, `"status":"failed"`) {
			t.Errorf("%s: %s", path, body)
		}
		f.assertStatus(anns.ID, "pending")
		f.assertKeys(a, "1/1/0")
	}
}

func TestFailOverdueWorksInBatches(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 5)
	for i := range 4 {
		order := f.order(f.user(fmt.Sprint("user", i)), a, 1)
		if i < 3 {
			f.expire(order.ID)
		}
	}
	for _, want := range []int{2, 1, 0} {
		if got, err := f.repo.FailOverdue(context.Background(), 2); err != nil || got != want {
			t.Errorf("failed %d orders, %v, want %d", got, err, want)
		}
	}
	f.assertKeys(a, "4/1/0")
	f.assertCount("orders", "status = 'pending'", 1)
}

func TestHistoryPages(t *testing.T) {
	f := newFixture(t)
	a := f.offer("A", 100, 5)
	var want []string
	for i := range 5 {
		order := f.order(f.john, a, 1)
		f.decode(f.pay(f.john, order.ID), 200, &order)
		// Orders 1 and 2 share a time, so only the ID can order them.
		f.exec(`UPDATE orders SET created_at = timestamptz '2026-01-01' + $2 * interval '1 microsecond' WHERE id = $1`, order.ID, max(i, 2))
		want = append(want, order.ID)
	}
	slices.Sort(want[:3])
	slices.Reverse(want)

	var got []string
	query := "?limit=2"
	for range want {
		var page dto.Page
		f.decode(f.send(f.john, "GET", "/orders"+query), 200, &page)
		for _, order := range page.Orders {
			got = append(got, order.ID)
			if len(order.Items) != 1 || order.Items[0].Product.Title != "A" {
				t.Errorf("items = %+v", order.Items)
			}
		}
		if page.NextCursor == nil {
			break
		}
		query = "?limit=2&cursor=" + *page.NextCursor
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if body := strings.TrimSpace(f.send(f.ann, "GET", "/orders").Body.String()); body != `{"orders":[],"next_cursor":null}` {
		t.Errorf("empty history = %s", body)
	}
}
