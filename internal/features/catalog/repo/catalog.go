// Package repo holds the catalog SQL queries.
package repo

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
)

type Catalog struct {
	pool *pgxpool.Pool
}

func NewCatalog(pool *pgxpool.Pool) *Catalog {
	return &Catalog{pool: pool}
}

func (r *Catalog) ListProducts(ctx context.Context, q dto.PageQuery) ([]dto.Product, error) {
	var afterSort, afterTie int64
	var afterID *string
	if q.After != nil {
		afterSort, afterTie, afterID = q.After.SortValue, q.After.TieValue, &q.After.ID
	}

	rows, err := r.pool.Query(ctx, listProductsQuery,
		q.Filter.Types, q.Filter.Platforms, q.Filter.Regions,
		q.Filter.MinPrice, q.Filter.MaxPrice, q.Filter.Search,
		q.Sort, q.PeriodDays,
		afterSort, afterTie, afterID,
		q.Limit)
	if err != nil {
		return nil, fmt.Errorf("catalog.ListProducts: %w", err)
	}

	products, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (dto.Product, error) {
		var p dto.Product
		err := row.Scan(&p.Position.ID, &p.Slug, &p.Title, &p.CoverURL, &p.Type, &p.Platform, &p.Region,
			&p.PriceCents, &p.ListPriceCents, &p.DiscountPercent,
			&p.Currency, &p.Position.SortValue, &p.Position.TieValue)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog.ListProducts: %w", err)
	}
	return products, nil
}

func (r *Catalog) CountProducts(ctx context.Context, f dto.Filter) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, countProductsQuery,
		f.Types, f.Platforms, f.Regions, f.MinPrice, f.MaxPrice, f.Search).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("catalog.CountProducts: %w", err)
	}
	return total, nil
}

func (r *Catalog) PriceRange(ctx context.Context) (minCents, maxCents int, err error) {
	err = r.pool.QueryRow(ctx, priceRangeQuery, nil, nil, nil, nil, nil, nil).Scan(&minCents, &maxCents)
	if err != nil {
		return 0, 0, fmt.Errorf("catalog.PriceRange: %w", err)
	}
	return minCents, maxCents, nil
}

func (r *Catalog) ListPlatforms(ctx context.Context) ([]dto.Option, error) {
	rows, err := r.pool.Query(ctx, listPlatformsQuery)
	if err != nil {
		return nil, fmt.Errorf("catalog.ListPlatforms: %w", err)
	}
	platforms, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dto.Option])
	if err != nil {
		return nil, fmt.Errorf("catalog.ListPlatforms: %w", err)
	}
	return platforms, nil
}

func (r *Catalog) ListRegions(ctx context.Context) ([]dto.Option, error) {
	rows, err := r.pool.Query(ctx, listRegionsQuery)
	if err != nil {
		return nil, fmt.Errorf("catalog.ListRegions: %w", err)
	}
	regions, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dto.Option])
	if err != nil {
		return nil, fmt.Errorf("catalog.ListRegions: %w", err)
	}
	return regions, nil
}
