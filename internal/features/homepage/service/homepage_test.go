package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	catalogdto "github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/features/homepage/dto"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

var errDB = errors.New("db is down")

// fakeBanners fails the first `failures` calls.
type fakeBanners struct {
	failures int32
	panics   bool
	calls    atomic.Int32
}

func (f *fakeBanners) ListActive(context.Context) ([]dto.Banner, error) {
	if f.panics {
		panic("boom")
	}
	if f.calls.Add(1) <= f.failures {
		return nil, errDB
	}
	return []dto.Banner{{ID: "banner"}}, nil
}

type fakeCatalog struct{ err error }

func (f fakeCatalog) List(context.Context, catalogdto.ListRequest) (catalogdto.Page, error) {
	return catalogdto.Page{Products: []catalogdto.Product{{Slug: "game"}}}, f.err
}

func TestFailedBlocks(t *testing.T) {
	tests := []struct {
		name        string
		banners     *fakeBanners
		wantBanners bool
		wantLogs    int
	}{
		{"second attempt works", &fakeBanners{failures: 1}, true, 0},
		{"both attempts fail", &fakeBanners{failures: 2}, false, 1},
		{"panic", &fakeBanners{panics: true}, false, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, logs := observer.New(zap.ErrorLevel)
			page, err := New(zap.New(core), tt.banners, fakeCatalog{}).Page(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]bool{}
			for _, block := range page.Blocks {
				got[block.Type] = true
			}
			if got[dto.BlockBanners] != tt.wantBanners || !got[dto.BlockBestSellers] || !got[dto.BlockLowestPrices] || !got[dto.BlockNew] {
				t.Errorf("blocks = %v", got)
			}
			if logs.Len() != tt.wantLogs {
				t.Errorf("logged %d errors, want %d", logs.Len(), tt.wantLogs)
			}
		})
	}
}

func TestEveryBlockFails(t *testing.T) {
	_, err := New(zap.NewNop(), &fakeBanners{failures: 99}, fakeCatalog{err: errDB}).Page(context.Background())
	if !errors.Is(err, errAllBlocksFailed) {
		t.Errorf("err = %v", err)
	}
}

func TestVisitorLeft(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	core, logs := observer.New(zap.ErrorLevel)
	_, err := New(zap.New(core), &fakeBanners{failures: 99}, fakeCatalog{err: errDB}).Page(ctx)
	if !errors.Is(err, context.Canceled) || logs.Len() != 0 {
		t.Errorf("err = %v, logs = %d", err, logs.Len())
	}
}
