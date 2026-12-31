// Package service holds the catalog use cases: product list, filter options and product page.
package service

import (
	"context"
	"fmt"
	"slices"

	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

const (
	defaultLimit    = 24
	maxLimit        = 60
	maxSearchLength = 100
)

var periodDays = map[string]int{
	dto.PeriodYear:  365,
	dto.PeriodMonth: 30,
	dto.PeriodWeek:  7,
}

type CatalogRepo interface {
	ListProducts(ctx context.Context, q dto.PageQuery) ([]dto.Product, error)
	CountProducts(ctx context.Context, f dto.Filter) (int, error)
	PriceRange(ctx context.Context) (minCents, maxCents int, err error)
	ListPlatforms(ctx context.Context) ([]dto.Option, error)
	ListRegions(ctx context.Context) ([]dto.Option, error)
	FindProduct(ctx context.Context, slug string) (dto.ProductPage, error)
	ListOffers(ctx context.Context, productID string) ([]dto.Offer, error)
}

type Catalog struct {
	repo CatalogRepo
}

func New(repo CatalogRepo) *Catalog {
	return &Catalog{repo: repo}
}

func (c *Catalog) List(ctx context.Context, req dto.ListRequest) (dto.Page, error) {
	const op = "catalog.List"

	req, err := withDefaults(req)
	if err != nil {
		return dto.Page{}, err
	}

	query := dto.PageQuery{
		Filter: dto.Filter{
			Types:     req.Types,
			Platforms: req.Platforms,
			Regions:   req.Regions,
			MinPrice:  req.MinPrice,
			MaxPrice:  req.MaxPrice,
		},
		Sort:  req.Sort,
		Limit: req.Limit + 1, // one extra row tells us if there is a next page
	}
	if req.Search != "" {
		query.Filter.Search = &req.Search
	}
	if days, ok := periodDays[req.Period]; ok {
		query.PeriodDays = &days
	}
	if req.Cursor != "" {
		position, err := decodeCursor(req.Cursor, req.Sort, req.Period)
		if err != nil {
			return dto.Page{}, err
		}
		query.After = &position
	}

	products, err := c.repo.ListProducts(ctx, query)
	if err != nil {
		return dto.Page{}, fmt.Errorf("%s: %w", op, err)
	}

	page := dto.Page{Products: products}
	if len(products) > req.Limit {
		page.Products = products[:req.Limit]
		next := encodeCursor(page.Products[req.Limit-1].Position, req.Sort, req.Period)
		page.NextCursor = &next
	}

	if req.Cursor == "" {
		total, err := c.repo.CountProducts(ctx, query.Filter)
		if err != nil {
			return dto.Page{}, fmt.Errorf("%s: %w", op, err)
		}
		page.Total = &total
	}
	return page, nil
}

func (c *Catalog) Filters(ctx context.Context) (dto.Filters, error) {
	const op = "catalog.Filters"

	platforms, err := c.repo.ListPlatforms(ctx)
	if err != nil {
		return dto.Filters{}, fmt.Errorf("%s: %w", op, err)
	}
	regions, err := c.repo.ListRegions(ctx)
	if err != nil {
		return dto.Filters{}, fmt.Errorf("%s: %w", op, err)
	}
	minCents, maxCents, err := c.repo.PriceRange(ctx)
	if err != nil {
		return dto.Filters{}, fmt.Errorf("%s: %w", op, err)
	}

	return dto.Filters{
		Types:         dto.ProductTypes,
		Platforms:     platforms,
		Regions:       regions,
		MinPriceCents: minCents,
		MaxPriceCents: maxCents,
	}, nil
}

func withDefaults(req dto.ListRequest) (dto.ListRequest, error) {
	if len([]rune(req.Search)) > maxSearchLength {
		return req, shared.ErrSearchTooLong
	}

	for _, t := range req.Types {
		if !slices.ContainsFunc(dto.ProductTypes, func(o dto.Option) bool { return o.Value == t }) {
			return req, shared.ErrInvalidType
		}
	}

	if req.MinPrice != nil && *req.MinPrice < 0 || req.MaxPrice != nil && *req.MaxPrice < 0 {
		return req, shared.ErrInvalidPrice
	}
	if req.MinPrice != nil && req.MaxPrice != nil && *req.MinPrice > *req.MaxPrice {
		return req, shared.ErrInvalidPriceRange
	}

	if req.Limit == 0 {
		req.Limit = defaultLimit
	}
	if req.Limit < 1 || req.Limit > maxLimit {
		return req, shared.ErrInvalidLimit
	}

	if req.Sort == "" {
		req.Sort = dto.SortPopular
		if req.Search != "" {
			req.Sort = dto.SortRelevance
		}
	}
	switch req.Sort {
	case dto.SortPopular, dto.SortNewest, dto.SortPriceAsc, dto.SortPriceDesc, dto.SortDiscount:
	case dto.SortRelevance:
		if req.Search == "" {
			return req, shared.ErrRelevanceNeedsSearch
		}
	default:
		return req, shared.ErrInvalidSort
	}

	// Only the popular sort has periods.
	if req.Sort != dto.SortPopular || req.Period == "" {
		req.Period = dto.PeriodAll
	}
	if _, ok := periodDays[req.Period]; !ok && req.Period != dto.PeriodAll {
		return req, shared.ErrInvalidPeriod
	}
	return req, nil
}
