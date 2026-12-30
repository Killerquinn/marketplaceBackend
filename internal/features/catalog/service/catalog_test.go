package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type fakeRepo struct {
	products []dto.Product
	query    dto.PageQuery
	counted  bool
	err      error

	offers    []dto.Offer
	offersOf  string
	offersErr error
}

func (f *fakeRepo) ListProducts(_ context.Context, q dto.PageQuery) ([]dto.Product, error) {
	f.query = q
	return f.products[:min(q.Limit, len(f.products))], f.err
}

func (f *fakeRepo) CountProducts(context.Context, dto.Filter) (int, error) {
	f.counted = true
	return len(f.products), f.err
}

func (f *fakeRepo) PriceRange(context.Context) (int, int, error) { return 199, 5699, f.err }

func (f *fakeRepo) ListPlatforms(context.Context) ([]dto.Option, error) {
	return []dto.Option{{Value: "steam", Name: "Steam"}}, f.err
}

func (f *fakeRepo) ListRegions(context.Context) ([]dto.Option, error) {
	return []dto.Option{{Value: "GLOBAL", Name: "Global"}}, f.err
}

func newRepo(products int) *fakeRepo {
	repo := &fakeRepo{products: []dto.Product{}}
	for i := range products {
		repo.products = append(repo.products, dto.Product{Position: dto.Position{
			SortValue: int64(-i),
			TieValue:  int64(i),
			ID:        fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
		}})
	}
	return repo
}

func ptr(n int) *int { return &n }

func TestListDefaults(t *testing.T) {
	repo := newRepo(0)
	page, err := New(repo).List(context.Background(), dto.ListRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if repo.query.Sort != dto.SortPopular || repo.query.PeriodDays != nil || repo.query.Limit != 25 || repo.query.After != nil {
		t.Errorf("query = %+v", repo.query)
	}
	if page.Products == nil || page.NextCursor != nil || page.Total == nil || *page.Total != 0 {
		t.Errorf("page = %+v", page)
	}
}

func TestListSortAndPeriod(t *testing.T) {
	tests := []struct {
		name     string
		req      dto.ListRequest
		wantSort string
		wantDays int
	}{
		{"search defaults to relevance", dto.ListRequest{Search: "elden"}, dto.SortRelevance, 0},
		{"chosen sort wins over relevance", dto.ListRequest{Search: "elden", Sort: dto.SortPriceAsc}, dto.SortPriceAsc, 0},
		{"year", dto.ListRequest{Period: dto.PeriodYear}, dto.SortPopular, 365},
		{"month", dto.ListRequest{Period: dto.PeriodMonth}, dto.SortPopular, 30},
		{"week", dto.ListRequest{Period: dto.PeriodWeek}, dto.SortPopular, 7},
		{"other sorts ignore the period", dto.ListRequest{Sort: dto.SortNewest, Period: dto.PeriodWeek}, dto.SortNewest, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(0)
			if _, err := New(repo).List(context.Background(), tt.req); err != nil {
				t.Fatal(err)
			}
			days := 0
			if repo.query.PeriodDays != nil {
				days = *repo.query.PeriodDays
			}
			if repo.query.Sort != tt.wantSort || days != tt.wantDays {
				t.Errorf("sort = %s, days = %d", repo.query.Sort, days)
			}
		})
	}
}

func TestListValidation(t *testing.T) {
	tests := []struct {
		name string
		req  dto.ListRequest
		want error
	}{
		{"unknown type", dto.ListRequest{Types: []string{"game", "car"}}, shared.ErrInvalidType},
		{"negative min", dto.ListRequest{MinPrice: ptr(-1)}, shared.ErrInvalidPrice},
		{"negative max", dto.ListRequest{MaxPrice: ptr(-1)}, shared.ErrInvalidPrice},
		{"min above max", dto.ListRequest{MinPrice: ptr(2), MaxPrice: ptr(1)}, shared.ErrInvalidPriceRange},
		{"min equals max", dto.ListRequest{MinPrice: ptr(2), MaxPrice: ptr(2)}, nil},
		{"limit 60", dto.ListRequest{Limit: 60}, nil},
		{"limit 61", dto.ListRequest{Limit: 61}, shared.ErrInvalidLimit},
		{"unknown sort", dto.ListRequest{Sort: "abc"}, shared.ErrInvalidSort},
		{"unknown period", dto.ListRequest{Period: "day"}, shared.ErrInvalidPeriod},
		{"relevance without search", dto.ListRequest{Sort: dto.SortRelevance}, shared.ErrRelevanceNeedsSearch},
		{"longest search", dto.ListRequest{Search: strings.Repeat("ž", 100)}, nil},
		{"search too long", dto.ListRequest{Search: strings.Repeat("a", 101)}, shared.ErrSearchTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(newRepo(0)).List(context.Background(), tt.req); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestListNextPage(t *testing.T) {
	repo := newRepo(5)
	service := New(repo)

	first, err := service.List(context.Background(), dto.ListRequest{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Products) != 3 || first.NextCursor == nil || first.Total == nil || *first.Total != 5 {
		t.Fatalf("first page = %+v", first)
	}

	repo.counted = false
	second, err := service.List(context.Background(), dto.ListRequest{Limit: 3, Cursor: *first.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if repo.query.After == nil || *repo.query.After != repo.products[2].Position {
		t.Errorf("after = %+v, want the last product of page one", repo.query.After)
	}
	if second.Total != nil || repo.counted {
		t.Error("total must only be counted on the first page")
	}
}

func TestListExactlyOnePageHasNoCursor(t *testing.T) {
	page, err := New(newRepo(3)).List(context.Background(), dto.ListRequest{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Products) != 3 || page.NextCursor != nil {
		t.Errorf("page = %+v", page)
	}
}

func TestListRejectsWrongCursor(t *testing.T) {
	position := newRepo(1).products[0].Position
	badID := position
	badID.ID = "not-a-uuid"

	for name, cursor := range map[string]string{
		"not base64":   "%%%",
		"not json":     "YWJj",
		"other sort":   encodeCursor(position, dto.SortNewest, dto.PeriodAll),
		"other period": encodeCursor(position, dto.SortPopular, dto.PeriodWeek),
		"bad id":       encodeCursor(badID, dto.SortPopular, dto.PeriodAll),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := New(newRepo(0)).List(context.Background(), dto.ListRequest{Cursor: cursor})
			if !errors.Is(err, shared.ErrInvalidCursor) {
				t.Errorf("err = %v, want ErrInvalidCursor", err)
			}
		})
	}
}

func TestFilters(t *testing.T) {
	filters, err := New(newRepo(0)).Filters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(filters.Types) != 5 || len(filters.Platforms) != 1 || len(filters.Regions) != 1 ||
		filters.MinPriceCents != 199 || filters.MaxPriceCents != 5699 {
		t.Errorf("filters = %+v", filters)
	}
}

func TestRepoErrorsAreReturned(t *testing.T) {
	repo := newRepo(0)
	repo.err = errors.New("db is down")

	if _, err := New(repo).Filters(context.Background()); !errors.Is(err, repo.err) {
		t.Errorf("Filters: err = %v", err)
	}
	if _, err := New(repo).List(context.Background(), dto.ListRequest{}); !errors.Is(err, repo.err) {
		t.Errorf("List: err = %v", err)
	}
}
