// Package repo holds the homepage SQL queries.
package repo

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/features/homepage/dto"
)

type Banners struct {
	pool *pgxpool.Pool
}

func NewBanners(pool *pgxpool.Pool) *Banners {
	return &Banners{pool: pool}
}

// ListActive returns the banners to show now.
func (r *Banners) ListActive(ctx context.Context) ([]dto.Banner, error) {
	rows, err := r.pool.Query(ctx, listBannersQuery)
	if err != nil {
		return nil, fmt.Errorf("homepage.ListActive: %w", err)
	}
	banners, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dto.Banner])
	if err != nil {
		return nil, fmt.Errorf("homepage.ListActive: %w", err)
	}
	return banners, nil
}
