package service

import (
	"context"
	"errors"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

func (f *fakeRepo) FindProduct(context.Context, string) (dto.ProductPage, error) {
	return dto.ProductPage{ID: "product-1"}, f.err
}

func (f *fakeRepo) ListOffers(_ context.Context, productID string) ([]dto.Offer, error) {
	f.offersOf = productID
	return f.offers, f.offersErr
}

func TestProductTakesPriceFromTheFirstOffer(t *testing.T) {
	repo := newRepo(0)
	repo.offers = []dto.Offer{{PriceCents: 100, Currency: "EUR"}, {PriceCents: 200, Currency: "EUR"}}

	p, err := New(repo).Product(context.Background(), "elden")
	if err != nil {
		t.Fatal(err)
	}
	if repo.offersOf != "product-1" || len(p.Offers) != 2 {
		t.Errorf("offers of %q = %+v", repo.offersOf, p.Offers)
	}
	if p.MinPriceCents == nil || *p.MinPriceCents != 100 || p.Currency == nil || *p.Currency != "EUR" {
		t.Errorf("min price = %v, currency = %v", p.MinPriceCents, p.Currency)
	}
}

func TestProductOutOfStock(t *testing.T) {
	repo := newRepo(0)
	repo.offers = []dto.Offer{}

	p, err := New(repo).Product(context.Background(), "elden")
	if err != nil {
		t.Fatal(err)
	}
	if p.MinPriceCents != nil || p.Currency != nil || p.Offers == nil {
		t.Errorf("product = %+v", p)
	}
}

func TestProductErrors(t *testing.T) {
	dbErr := errors.New("db is down")

	repo := newRepo(0)
	repo.err = shared.ErrProductNotFound
	if _, err := New(repo).Product(context.Background(), "x"); !errors.Is(err, shared.ErrProductNotFound) {
		t.Errorf("err = %v, want ErrProductNotFound", err)
	}
	if repo.offersOf != "" {
		t.Error("offers were loaded for a missing product")
	}

	repo.err = dbErr
	if _, err := New(repo).Product(context.Background(), "x"); !errors.Is(err, dbErr) {
		t.Errorf("err = %v, want the db error", err)
	}

	repo.err, repo.offersErr = nil, dbErr
	if _, err := New(repo).Product(context.Background(), "x"); !errors.Is(err, dbErr) {
		t.Errorf("err = %v, want the db error", err)
	}
}
