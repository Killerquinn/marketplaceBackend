// Package repo holds the cart SQL queries.
package repo

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/features/cart/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type Cart struct {
	pool *pgxpool.Pool
}

func NewCart(pool *pgxpool.Pool) *Cart {
	return &Cart{pool: pool}
}

func (r *Cart) ListItems(ctx context.Context, userID string) ([]dto.Item, error) {
	rows, err := r.pool.Query(ctx, listItemsQuery, userID, dto.Currency)
	if err != nil {
		return nil, fmt.Errorf("cart.ListItems: %w", err)
	}

	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (dto.Item, error) {
		var i dto.Item
		err := row.Scan(&i.OfferID, &i.Quantity, &i.UnitPriceCents, &i.AvailableCount,
			&i.Product.Slug, &i.Product.Title, &i.Product.CoverURL, &i.Product.Platform, &i.Product.Region,
			&i.Seller.ID, &i.Seller.Name)
		return i, err
	})
	if err != nil {
		return nil, fmt.Errorf("cart.ListItems: %w", err)
	}
	return items, nil
}

// FindStock returns ErrOfferNotFound for an unknown or inactive offer.
func (r *Cart) FindStock(ctx context.Context, offerID string) (dto.Stock, error) {
	var s dto.Stock
	err := r.pool.QueryRow(ctx, findStockQuery, offerID).Scan(&s.Currency, &s.AvailableCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.Stock{}, shared.ErrOfferNotFound
	}
	if err != nil {
		return dto.Stock{}, fmt.Errorf("cart.FindStock: %w", err)
	}
	return s, nil
}

func (r *Cart) SaveItem(ctx context.Context, userID, offerID string, quantity int) error {
	if _, err := r.pool.Exec(ctx, saveItemQuery, userID, offerID, quantity); err != nil {
		return fmt.Errorf("cart.SaveItem: %w", err)
	}
	return nil
}

func (r *Cart) DeleteItem(ctx context.Context, userID, offerID string) error {
	if _, err := r.pool.Exec(ctx, deleteItemQuery, userID, offerID); err != nil {
		return fmt.Errorf("cart.DeleteItem: %w", err)
	}
	return nil
}

// MergeItems adds the guest items to the saved ones. Each offer may appear only once.
func (r *Cart) MergeItems(ctx context.Context, userID string, items []dto.GuestItem) ([]dto.MergedItem, error) {
	offerIDs := make([]string, len(items))
	quantities := make([]int, len(items))
	for i, item := range items {
		offerIDs[i], quantities[i] = item.OfferID, item.Quantity
	}

	rows, err := r.pool.Query(ctx, mergeItemsQuery, userID, offerIDs, quantities, dto.Currency, dto.MaxQuantity)
	if err != nil {
		return nil, fmt.Errorf("cart.MergeItems: %w", err)
	}
	merged, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dto.MergedItem])
	if err != nil {
		return nil, fmt.Errorf("cart.MergeItems: %w", err)
	}
	return merged, nil
}
