// Package service builds the homepage out of independent blocks.
package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	catalogdto "github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/features/homepage/dto"
	"go.uber.org/zap"
)

const (
	blockSize      = 8
	attempts       = 2
	attemptTimeout = 2 * time.Second
	retryDelay     = 100 * time.Millisecond
)

var errAllBlocksFailed = errors.New("all blocks failed")

type BannersRepo interface {
	ListActive(ctx context.Context) ([]dto.Banner, error)
}

// Catalog is the part of the catalog service the homepage needs.
type Catalog interface {
	List(ctx context.Context, req catalogdto.ListRequest) (catalogdto.Page, error)
}

type Homepage struct {
	log     *zap.Logger
	banners BannersRepo
	catalog Catalog
}

func New(log *zap.Logger, banners BannersRepo, catalog Catalog) *Homepage {
	return &Homepage{log: log, banners: banners, catalog: catalog}
}

type loader func(ctx context.Context) ([]any, error)

// Page loads the blocks in parallel. Empty and failed blocks are left out.
func (h *Homepage) Page(ctx context.Context) (dto.Page, error) {
	blocks := []struct {
		kind, title string
		load        loader
	}{
		{dto.BlockBanners, "", h.loadBanners},
		{dto.BlockBestSellers, "Best sellers", h.loadBestSellers},
		{dto.BlockDeals, "Best deals", h.loadDeals},
		{dto.BlockLowestPrices, "Lowest prices", h.loadLowestPrices},
		{dto.BlockNew, "New arrivals", h.loadNew},
	}

	items := make([][]any, len(blocks))
	errs := make([]error, len(blocks))
	var wg sync.WaitGroup
	for i, block := range blocks {
		wg.Go(func() {
			items[i], errs[i] = withRetry(ctx, block.load)
		})
	}
	wg.Wait()

	// The visitor has left, so the errors say nothing about the blocks.
	if err := ctx.Err(); err != nil {
		return dto.Page{}, fmt.Errorf("homepage.Page: %w", err)
	}

	page := dto.Page{Blocks: []dto.Block{}}
	failed := 0
	for i, block := range blocks {
		if errs[i] != nil {
			failed++
			h.log.Error("homepage block failed", zap.String("block", block.kind), zap.Error(errs[i]))
			continue
		}
		if len(items[i]) > 0 {
			page.Blocks = append(page.Blocks, dto.Block{Type: block.kind, Title: block.title, Items: items[i]})
		}
	}
	if failed == len(blocks) {
		return dto.Page{}, fmt.Errorf("homepage.Page: %w", errAllBlocksFailed)
	}
	return page, nil
}

func withRetry(ctx context.Context, load loader) ([]any, error) {
	var err error
	for attempt := range attempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(retryDelay):
			}
		}
		var items []any
		if items, err = tryLoad(ctx, load); err == nil {
			return items, nil
		}
	}
	return nil, err
}

// tryLoad turns a panic into an error: the router's Recoverer doesn't cover other goroutines.
func tryLoad(ctx context.Context, load loader) (items []any, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	return load(ctx)
}
