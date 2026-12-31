package service

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/features/cart/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

const offerA, offerB = "aaaaaaaa-0000-4000-8000-000000000000", "bbbbbbbb-0000-4000-8000-000000000000"

type fakeRepo struct {
	items    []dto.Item
	stock    dto.Stock
	stockErr error
	err      error
	saved    int
	deleted  bool
	guest    []dto.GuestItem
	merged   []dto.MergedItem
}

func (f *fakeRepo) ListItems(context.Context, string) ([]dto.Item, error) { return f.items, f.err }

func (f *fakeRepo) FindStock(context.Context, string) (dto.Stock, error) { return f.stock, f.stockErr }

func (f *fakeRepo) SaveItem(_ context.Context, _, _ string, quantity int) error {
	f.saved = quantity
	return f.err
}

func (f *fakeRepo) DeleteItem(context.Context, string, string) error {
	f.deleted = true
	return f.err
}

func (f *fakeRepo) MergeItems(_ context.Context, _ string, items []dto.GuestItem) ([]dto.MergedItem, error) {
	f.guest = items
	return f.merged, f.err
}

func TestGetTotals(t *testing.T) {
	cart, err := New(&fakeRepo{items: []dto.Item{
		{Quantity: 2, UnitPriceCents: 1000, AvailableCount: 2},
		{Quantity: 3, UnitPriceCents: 2000, AvailableCount: 1},
		{Quantity: 1, UnitPriceCents: 500, AvailableCount: 0},
	}}).Get(context.Background(), "user")
	if err != nil {
		t.Fatal(err)
	}
	if cart.TotalCents != 2000 || cart.Currency != "EUR" {
		t.Errorf("total = %d %s, want 2000 EUR", cart.TotalCents, cart.Currency)
	}
	if cart.Items[0].Unavailable || !cart.Items[1].Unavailable || !cart.Items[2].Unavailable {
		t.Errorf("unavailable flags are wrong: %+v", cart.Items)
	}
	if cart.Items[1].LineTotalCents != 6000 {
		t.Errorf("line total = %d, want 6000", cart.Items[1].LineTotalCents)
	}
}

func TestSetItem(t *testing.T) {
	dbErr := errors.New("db")
	eur := func(count int) dto.Stock { return dto.Stock{Currency: "EUR", AvailableCount: count} }
	tests := []struct {
		name     string
		quantity int
		repo     fakeRepo
		want     error
	}{
		{"exactly the stock", 3, fakeRepo{stock: eur(3)}, nil},
		{"exactly the limit", 10, fakeRepo{stock: eur(50)}, nil},
		{"over the stock", 4, fakeRepo{stock: eur(3)}, shared.NotEnoughStockError{Available: 3}},
		{"over the limit", 11, fakeRepo{stock: eur(50)}, shared.ErrInvalidQuantity},
		{"negative", -1, fakeRepo{stock: eur(50)}, shared.ErrInvalidQuantity},
		{"another currency", 1, fakeRepo{stock: dto.Stock{Currency: "USD", AvailableCount: 5}}, shared.ErrCartCurrency},
		{"no offer", 1, fakeRepo{stockErr: shared.ErrOfferNotFound}, shared.ErrOfferNotFound},
		{"db error", 1, fakeRepo{stockErr: dbErr}, dbErr},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(&tt.repo).SetItem(context.Background(), "user", offerA, tt.quantity)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if want := tt.quantity; tt.want == nil && tt.repo.saved != want {
				t.Errorf("saved = %d, want %d", tt.repo.saved, want)
			}
			if tt.want != nil && tt.repo.saved != 0 {
				t.Error("saved in spite of the error")
			}
		})
	}
}

func TestSetItemZeroRemovesWithoutLookingAtTheOffer(t *testing.T) {
	repo := &fakeRepo{stockErr: shared.ErrOfferNotFound}
	if _, err := New(repo).SetItem(context.Background(), "user", offerA, 0); err != nil || !repo.deleted {
		t.Errorf("err = %v, deleted = %v", err, repo.deleted)
	}
}

func TestMerge(t *testing.T) {
	repo := &fakeRepo{merged: []dto.MergedItem{
		{OfferID: offerA, Requested: 5, Quantity: 5},
		{OfferID: offerB, Requested: 4, Quantity: 1},
	}}
	cart, err := New(repo).Merge(context.Background(), "user", []dto.GuestItem{
		{OfferID: offerA, Quantity: 2},
		{OfferID: "broken", Quantity: 7},
		{OfferID: offerB, Quantity: 4},
		{OfferID: "AAAAAAAA-0000-4000-8000-000000000000", Quantity: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []dto.GuestItem{{OfferID: offerA, Quantity: 5}, {OfferID: offerB, Quantity: 4}}; !slices.Equal(repo.guest, want) {
		t.Errorf("repo got %+v, want %+v", repo.guest, want)
	}
	want := []dto.MergedItem{{OfferID: offerB, Requested: 4, Quantity: 1}, {OfferID: "broken", Requested: 7}}
	if !slices.Equal(cart.Adjusted, want) {
		t.Errorf("adjusted = %+v, want %+v", cart.Adjusted, want)
	}
}

func TestMergeQuantities(t *testing.T) {
	for _, quantity := range []int{0, -1} {
		repo := &fakeRepo{}
		_, err := New(repo).Merge(context.Background(), "user", []dto.GuestItem{{OfferID: offerA, Quantity: 1}, {OfferID: offerB, Quantity: quantity}})
		if !errors.Is(err, shared.ErrInvalidMergeQuantity) || repo.guest != nil {
			t.Errorf("%d: err = %v, repo got %v", quantity, err, repo.guest)
		}
	}

	repo := &fakeRepo{}
	huge := dto.GuestItem{OfferID: offerA, Quantity: math.MaxInt}
	if _, err := New(repo).Merge(context.Background(), "user", []dto.GuestItem{huge, huge}); err != nil || repo.guest[0].Quantity < 1 {
		t.Errorf("huge quantities overflowed: %v, %v", repo.guest, err)
	}
}
