package repo

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/features/cart/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/dbtest"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

type fixture struct {
	t    *testing.T
	repo *Cart
	user string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, repo: NewCart(dbtest.Pool(t))}
	f.exec(`TRUNCATE users, products, platforms, regions, sellers, offers, digital_keys, cart_items CASCADE`)
	f.exec(`INSERT INTO platforms (slug, name) VALUES ('steam', 'Steam')`)
	f.exec(`INSERT INTO regions (code, name) VALUES ('GLOBAL', 'Global')`)
	f.user = f.id(`INSERT INTO users (username, email) VALUES ('john', 'john@test.com') RETURNING id`)
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.repo.pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) id(sql string, args ...any) string {
	f.t.Helper()
	var id string
	if err := f.repo.pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

// offer creates a product called title with one offer and its available keys.
func (f *fixture) offer(title string, price, keys int) string {
	f.t.Helper()
	id := f.id(`
		WITH p AS (
			INSERT INTO products (slug, title, product_type, platform_id, region_id)
			SELECT $1, $1, 'game', pl.id, r.id FROM platforms pl, regions r RETURNING id
		), s AS (
			INSERT INTO sellers (name) VALUES ('seller of ' || $1) RETURNING id
		)
		INSERT INTO offers (product_id, seller_id, price_cents) SELECT p.id, s.id, $2 FROM p, s RETURNING id`, title, price)
	f.exec(`INSERT INTO digital_keys (offer_id, code_hash, code_encrypted) SELECT $1, gen_random_uuid(), '' FROM generate_series(1, $2::int)`, id, keys)
	return id
}

func (f *fixture) save(offerID string, quantity int) {
	f.t.Helper()
	if err := f.repo.SaveItem(context.Background(), f.user, offerID, quantity); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) items() []dto.Item {
	f.t.Helper()
	items, err := f.repo.ListItems(context.Background(), f.user)
	if err != nil {
		f.t.Fatal(err)
	}
	return items
}

func TestListItems(t *testing.T) {
	f := newFixture(t)
	if items := f.items(); items == nil || len(items) != 0 {
		t.Errorf("empty cart = %#v, want an empty list", items)
	}

	zelda, abzu := f.offer("Zelda", 500, 3), f.offer("Abzu", 200, 1)
	f.exec(`UPDATE products SET cover_url = 'https://img.test/z.jpg' WHERE slug = 'Zelda'`)
	f.save(zelda, 2)
	f.save(abzu, 1)

	items := f.items()
	if len(items) != 2 || items[0].OfferID != abzu || items[1].OfferID != zelda {
		t.Fatalf("items = %+v, want Abzu and Zelda", items)
	}
	i := items[1]
	if i.Quantity != 2 || i.UnitPriceCents != 500 || i.AvailableCount != 3 ||
		i.Product.Slug != "Zelda" || i.Product.Title != "Zelda" || i.Product.CoverURL == nil ||
		i.Product.Platform != "Steam" || i.Product.Region != "Global" ||
		i.Seller.ID == "" || i.Seller.Name != "seller of Zelda" {
		t.Errorf("item = %+v", i)
	}
	if items[0].Product.CoverURL != nil {
		t.Error("a missing cover must be nil")
	}
}

func TestAvailableCount(t *testing.T) {
	f := newFixture(t)
	id := f.offer("Elden Ring", 100, 2)
	f.exec(`
		INSERT INTO digital_keys (offer_id, code_hash, code_encrypted, status, reserved_until, sold_at) VALUES
			($1, 'expired', '', 'reserved', now() - interval '1 second', NULL),
			($1, 'running', '', 'reserved', now() + interval '10 minutes', NULL),
			($1, 'sold', '', 'sold', NULL, now())`, id)
	f.save(id, 1)

	if got := f.items()[0].AvailableCount; got != 3 {
		t.Errorf("cart count = %d, want 3", got)
	}
	stock, err := f.repo.FindStock(context.Background(), id)
	if err != nil || stock != (dto.Stock{Currency: "EUR", AvailableCount: 3}) {
		t.Errorf("stock = %+v, %v", stock, err)
	}

	for name, change := range map[string]string{
		"inactive":         `UPDATE offers SET is_active = false`,
		"another currency": `UPDATE offers SET is_active = true, currency = 'USD'`,
	} {
		f.exec(change)
		if got := f.items()[0].AvailableCount; got != 0 {
			t.Errorf("%s: count = %d, want 0", name, got)
		}
	}
}

func TestFindStockNotFound(t *testing.T) {
	f := newFixture(t)
	inactive := f.offer("Inactive", 100, 1)
	f.exec(`UPDATE offers SET is_active = false`)
	for _, id := range []string{inactive, f.user} {
		if _, err := f.repo.FindStock(context.Background(), id); !errors.Is(err, shared.ErrOfferNotFound) {
			t.Errorf("err = %v, want ErrOfferNotFound", err)
		}
	}
	if stock, err := f.repo.FindStock(context.Background(), f.offer("Sold out", 100, 0)); err != nil || stock.AvailableCount != 0 {
		t.Errorf("sold out: stock = %+v, %v", stock, err)
	}
}
