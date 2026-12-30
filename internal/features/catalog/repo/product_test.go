package repo

import (
	"context"
	"errors"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

func (f *fixture) offerFrom(productID, seller string, rating any, price int) string {
	f.t.Helper()
	sellerID := f.id(`INSERT INTO sellers (name, rating) VALUES ($1, $2::float8) RETURNING id`, seller, rating)
	return f.id(`INSERT INTO offers (product_id, seller_id, price_cents) VALUES ($1, $2, $3) RETURNING id`, productID, sellerID, price)
}

func (f *fixture) offers(productID string) []dto.Offer {
	f.t.Helper()
	offers, err := f.repo.ListOffers(context.Background(), productID)
	if err != nil {
		f.t.Fatal(err)
	}
	return offers
}

func TestFindProduct(t *testing.T) {
	f := newFixture(t)
	id := f.product("elden", "Elden Ring", "game", "steam", "EUROPE")
	f.exec(`UPDATE products SET description = 'About', cover_url = 'https://img.test/a.jpg'`)

	p, err := f.repo.FindProduct(context.Background(), "elden")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != id || p.Slug != "elden" || p.Title != "Elden Ring" || p.Description != "About" || p.Type != "game" ||
		p.CoverURL == nil || *p.CoverURL != "https://img.test/a.jpg" ||
		p.Platform != "Steam" || p.Region != (dto.Region{Code: "EUROPE", Name: "Europe"}) {
		t.Errorf("product = %+v", p)
	}

	if _, err := f.repo.FindProduct(context.Background(), "missing"); !errors.Is(err, shared.ErrProductNotFound) {
		t.Errorf("err = %v, want ErrProductNotFound", err)
	}
}

func TestOffersAreSortedAndCounted(t *testing.T) {
	f := newFixture(t)
	id := f.product("elden", "Elden Ring", "game", "steam", "GLOBAL")
	other := f.product("other", "Other", "game", "steam", "GLOBAL")
	f.availableKey(f.offerFrom(other, "another product", 5.0, 1))

	// Inserted out of order on purpose.
	want := []struct {
		seller string
		rating any
		price  int
		keys   int
	}{
		{"cheapest", 3.1, 100, 2},
		{"same price, best rating", 4.9, 200, 1},
		{"same price, lower rating", 4.2, 200, 3},
		{"same price, no rating", nil, 200, 1},
		{"expensive", 5.0, 300, 4},
	}
	for _, i := range []int{4, 2, 3, 0, 1} {
		offerID := f.offerFrom(id, want[i].seller, want[i].rating, want[i].price)
		for range want[i].keys {
			f.availableKey(offerID)
		}
		f.soldKeys(offerID, 2, 1)
		f.reservedKey(offerID, 600)
	}

	offers := f.offers(id)
	if len(offers) != len(want) {
		t.Fatalf("got %d offers, want %d", len(offers), len(want))
	}
	for i, o := range offers {
		if o.Seller.Name != want[i].seller || o.PriceCents != want[i].price || o.AvailableCount != want[i].keys {
			t.Errorf("offer %d = %+v, want %+v", i, o, want[i])
		}
		if o.ID == "" || o.Seller.ID == "" || o.Currency != "EUR" {
			t.Errorf("offer %d has empty fields: %+v", i, o)
		}
	}
	if offers[0].Seller.Rating == nil || *offers[0].Seller.Rating != 3.1 || offers[3].Seller.Rating != nil {
		t.Error("ratings are wrong")
	}
}

func TestOffersWithoutAvailableKeysAreExcluded(t *testing.T) {
	f := newFixture(t)
	id := f.product("elden", "Elden Ring", "game", "steam", "GLOBAL")

	f.offerFrom(id, "no keys", 5.0, 100)
	f.soldKeys(f.offerFrom(id, "sold out", 5.0, 100), 3, 1)
	f.reservedKey(f.offerFrom(id, "reserved", 5.0, 100), 600)
	f.availableKey(f.offer(id, 100, nil, false))

	offers := f.offers(id)
	if offers == nil || len(offers) != 0 {
		t.Errorf("offers = %#v, want an empty list", offers)
	}
}

func TestExpiredReservationIsAvailable(t *testing.T) {
	f := newFixture(t)
	id := f.product("elden", "Elden Ring", "game", "steam", "GLOBAL")
	offerID := f.offerFrom(id, "seller", 5.0, 100)
	f.reservedKey(offerID, -1)
	f.reservedKey(offerID, 600)
	f.availableKey(offerID)

	offers := f.offers(id)
	if len(offers) != 1 || offers[0].AvailableCount != 2 {
		t.Errorf("offers = %+v, want one with 2 available keys", offers)
	}
}

func TestOfferDiscount(t *testing.T) {
	f := newFixture(t)
	id := f.product("elden", "Elden Ring", "game", "steam", "GLOBAL")
	f.availableKey(f.offer(id, 2399, ptr(5999), true))
	f.availableKey(f.offer(id, 2500, ptr(2500), true))
	f.availableKey(f.offer(id, 2600, nil, true))

	offers := f.offers(id)
	if len(offers) != 3 {
		t.Fatalf("got %d offers, want 3", len(offers))
	}
	first := offers[0]
	if first.ListPriceCents == nil || *first.ListPriceCents != 5999 || first.DiscountPercent == nil || *first.DiscountPercent != 60 {
		t.Errorf("list = %v, discount = %v, want 5999 and 60", first.ListPriceCents, first.DiscountPercent)
	}
	for _, o := range offers[1:] {
		if o.ListPriceCents != nil || o.DiscountPercent != nil {
			t.Errorf("price %d: list = %v, discount = %v, want nil", o.PriceCents, o.ListPriceCents, o.DiscountPercent)
		}
	}
}
