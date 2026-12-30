package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

func (c *Catalog) Product(ctx context.Context, slug string) (dto.ProductPage, error) {
	const op = "catalog.Product"

	product, err := c.repo.FindProduct(ctx, slug)
	if errors.Is(err, shared.ErrProductNotFound) {
		return dto.ProductPage{}, shared.ErrProductNotFound
	}
	if err != nil {
		return dto.ProductPage{}, fmt.Errorf("%s: %w", op, err)
	}

	product.Offers, err = c.repo.ListOffers(ctx, product.ID)
	if err != nil {
		return dto.ProductPage{}, fmt.Errorf("%s: %w", op, err)
	}

	// Offers are sorted by price, so the first one is the cheapest.
	if len(product.Offers) > 0 {
		product.MinPriceCents = &product.Offers[0].PriceCents
		product.Currency = &product.Offers[0].Currency
	}
	return product, nil
}
