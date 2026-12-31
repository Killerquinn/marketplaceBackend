// Package service holds the cart use cases. Nothing is reserved here: keys are reserved when an order is created.
package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/killerquinn/marketplaceBackend/internal/features/cart/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type CartRepo interface {
	ListItems(ctx context.Context, userID string) ([]dto.Item, error)
	FindStock(ctx context.Context, offerID string) (dto.Stock, error)
	SaveItem(ctx context.Context, userID, offerID string, quantity int) error
	DeleteItem(ctx context.Context, userID, offerID string) error
	MergeItems(ctx context.Context, userID string, items []dto.GuestItem) ([]dto.MergedItem, error)
}

type Cart struct {
	repo CartRepo
}

func New(repo CartRepo) *Cart {
	return &Cart{repo: repo}
}

func (c *Cart) Get(ctx context.Context, userID string) (dto.Cart, error) {
	items, err := c.repo.ListItems(ctx, userID)
	if err != nil {
		return dto.Cart{}, fmt.Errorf("cart.Get: %w", err)
	}

	cart := dto.Cart{Items: items, Currency: dto.Currency}
	for i := range items {
		item := &items[i]
		item.LineTotalCents = item.UnitPriceCents * item.Quantity
		item.Unavailable = item.AvailableCount < item.Quantity
		if !item.Unavailable {
			cart.TotalCents += item.LineTotalCents
		}
	}
	return cart, nil
}

// SetItem replaces the quantity. 0 removes the item, even if its offer is gone.
func (c *Cart) SetItem(ctx context.Context, userID, offerID string, quantity int) (dto.Cart, error) {
	const op = "cart.SetItem"

	if quantity < 0 || quantity > dto.MaxQuantity {
		return dto.Cart{}, shared.ErrInvalidQuantity
	}
	if quantity == 0 {
		return c.RemoveItem(ctx, userID, offerID)
	}

	stock, err := c.repo.FindStock(ctx, offerID)
	if errors.Is(err, shared.ErrOfferNotFound) {
		return dto.Cart{}, shared.ErrOfferNotFound
	}
	if err != nil {
		return dto.Cart{}, fmt.Errorf("%s: %w", op, err)
	}
	if stock.Currency != dto.Currency {
		return dto.Cart{}, shared.ErrCartCurrency
	}
	if quantity > stock.AvailableCount {
		return dto.Cart{}, shared.NotEnoughStockError{Available: stock.AvailableCount}
	}

	if err := c.repo.SaveItem(ctx, userID, offerID, quantity); err != nil {
		return dto.Cart{}, fmt.Errorf("%s: %w", op, err)
	}
	return c.Get(ctx, userID)
}

func (c *Cart) RemoveItem(ctx context.Context, userID, offerID string) (dto.Cart, error) {
	if err := c.repo.DeleteItem(ctx, userID, offerID); err != nil {
		return dto.Cart{}, fmt.Errorf("cart.RemoveItem: %w", err)
	}
	return c.Get(ctx, userID)
}
