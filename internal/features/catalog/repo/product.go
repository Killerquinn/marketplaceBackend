package repo

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

func (r *Catalog) FindProduct(ctx context.Context, slug string) (dto.ProductPage, error) {
	var p dto.ProductPage
	err := r.pool.QueryRow(ctx, findProductQuery, slug).Scan(
		&p.ID, &p.Slug, &p.Title, &p.Description, &p.Type, &p.CoverURL,
		&p.Platform, &p.Region.Code, &p.Region.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.ProductPage{}, shared.ErrProductNotFound
	}
	if err != nil {
		return dto.ProductPage{}, fmt.Errorf("catalog.FindProduct: %w", err)
	}
	return p, nil
}

// ListOffers returns the offers that can be bought now, cheapest first.
func (r *Catalog) ListOffers(ctx context.Context, productID string) ([]dto.Offer, error) {
	rows, err := r.pool.Query(ctx, listOffersQuery, productID)
	if err != nil {
		return nil, fmt.Errorf("catalog.ListOffers: %w", err)
	}

	offers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (dto.Offer, error) {
		var o dto.Offer
		err := row.Scan(&o.ID, &o.Seller.ID, &o.Seller.Name, &o.Seller.Rating, &o.Seller.Avatar,
			&o.PriceCents, &o.ListPriceCents, &o.DiscountPercent, &o.Currency, &o.AvailableCount)
		return o, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog.ListOffers: %w", err)
	}
	return offers, nil
}
