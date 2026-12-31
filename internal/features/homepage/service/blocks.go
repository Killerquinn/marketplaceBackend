package service

import (
	"context"
	"slices"

	catalogdto "github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
)

func (h *Homepage) loadBanners(ctx context.Context) ([]any, error) {
	banners, err := h.banners.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	return toItems(banners), nil
}

// loadBestSellers fills the places left by products without sales with the newest ones.
func (h *Homepage) loadBestSellers(ctx context.Context) ([]any, error) {
	products, err := h.list(ctx, catalogdto.SortPopular, catalogdto.PeriodMonth)
	if err != nil {
		return nil, err
	}
	// For the popular sort, SortValue is the number of sales.
	products = slices.DeleteFunc(products, func(p catalogdto.Product) bool { return p.Position.SortValue == 0 })
	if len(products) == blockSize {
		return toItems(products), nil
	}

	newest, err := h.list(ctx, catalogdto.SortNewest, "")
	if err != nil {
		return nil, err
	}
	for _, product := range newest {
		if len(products) == blockSize {
			break
		}
		if !slices.ContainsFunc(products, func(p catalogdto.Product) bool { return p.Slug == product.Slug }) {
			products = append(products, product)
		}
	}
	return toItems(products), nil
}

func (h *Homepage) loadDeals(ctx context.Context) ([]any, error) {
	products, err := h.list(ctx, catalogdto.SortDiscount, "")
	if err != nil {
		return nil, err
	}
	products = slices.DeleteFunc(products, func(p catalogdto.Product) bool { return p.ListPriceCents == nil })
	return toItems(products), nil
}

func (h *Homepage) loadLowestPrices(ctx context.Context) ([]any, error) {
	products, err := h.list(ctx, catalogdto.SortPriceAsc, "")
	if err != nil {
		return nil, err
	}
	return toItems(products), nil
}

func (h *Homepage) loadNew(ctx context.Context) ([]any, error) {
	products, err := h.list(ctx, catalogdto.SortNewest, "")
	if err != nil {
		return nil, err
	}
	return toItems(products), nil
}

func (h *Homepage) list(ctx context.Context, sort, period string) ([]catalogdto.Product, error) {
	page, err := h.catalog.List(ctx, catalogdto.ListRequest{Sort: sort, Period: period, Limit: blockSize})
	if err != nil {
		return nil, err
	}
	return page.Products, nil
}

func toItems[T any](list []T) []any {
	items := make([]any, len(list))
	for i, item := range list {
		items[i] = item
	}
	return items
}
