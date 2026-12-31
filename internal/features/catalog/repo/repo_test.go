package repo

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/killerquinn/marketplaceBackend/internal/features/catalog/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/database/dbtest"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

type fixture struct {
	t    *testing.T
	repo *Catalog
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, repo: NewCatalog(dbtest.Pool(t))}
	f.exec(`TRUNCATE products, platforms, regions, sellers, offers, digital_keys CASCADE`)
	f.exec(`INSERT INTO platforms (slug, name) VALUES ('steam', 'Steam'), ('xbox', 'Xbox')`)
	f.exec(`INSERT INTO regions (code, name) VALUES ('GLOBAL', 'Global'), ('EUROPE', 'Europe'), ('ASIA', 'Asia')`)
	return f
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.repo.pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) id(sql string, args ...any) string {
	f.t.Helper()
	var id string
	if err := f.repo.pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) product(slug, title, productType, platform, region string) string {
	f.t.Helper()
	return f.id(`
		INSERT INTO products (slug, title, product_type, platform_id, region_id)
		SELECT $1, $2, $3, pl.id, r.id FROM platforms pl, regions r WHERE pl.slug = $4 AND r.code = $5
		RETURNING id`, slug, title, productType, platform, region)
}

func (f *fixture) offer(productID string, price int, listPrice *int, active bool) string {
	f.t.Helper()
	seller := f.id(`INSERT INTO sellers (name) VALUES ('seller') RETURNING id`)
	return f.id(`
		INSERT INTO offers (product_id, seller_id, price_cents, list_price_cents, is_active)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, productID, seller, price, listPrice, active)
}

func (f *fixture) availableKey(offerID string) {
	f.t.Helper()
	f.exec(`INSERT INTO digital_keys (offer_id, code_hash, code_encrypted) VALUES ($1, gen_random_uuid(), '')`, offerID)
}

func (f *fixture) reservedKey(offerID string, untilSeconds int) {
	f.t.Helper()
	f.exec(`
		INSERT INTO digital_keys (offer_id, code_hash, code_encrypted, status, reserved_until)
		VALUES ($1, gen_random_uuid(), '', 'reserved', now() + make_interval(secs => $2))`, offerID, untilSeconds)
}

func (f *fixture) soldKeys(offerID string, count, daysAgo int) {
	f.t.Helper()
	f.exec(`
		INSERT INTO digital_keys (offer_id, code_hash, code_encrypted, status, sold_at)
		SELECT $1, gen_random_uuid(), '', 'sold', now() - make_interval(days => $3)
		FROM generate_series(1, $2)`, offerID, count, daysAgo)
}

// simple creates a Steam Global game with one available key.
func (f *fixture) simple(slug, title string, price int) (offerID string) {
	f.t.Helper()
	offerID = f.offer(f.product(slug, title, "game", "steam", "GLOBAL"), price, nil, true)
	f.availableKey(offerID)
	return offerID
}

func (f *fixture) list(q dto.PageQuery) []dto.Product {
	f.t.Helper()
	if q.Limit == 0 {
		q.Limit = 100
	}
	products, err := f.repo.ListProducts(context.Background(), q)
	if err != nil {
		f.t.Fatal(err)
	}
	return products
}

// assertSlugs also checks that the total agrees with the list.
func (f *fixture) assertSlugs(q dto.PageQuery, want ...string) {
	f.t.Helper()
	if got := slugs(f.list(q)); !slices.Equal(got, want) {
		f.t.Errorf("got %v, want %v", got, want)
	}
	total, err := f.repo.CountProducts(context.Background(), q.Filter)
	if err != nil {
		f.t.Fatal(err)
	}
	if total != len(want) {
		f.t.Errorf("total = %d, want %d", total, len(want))
	}
}

func slugs(products []dto.Product) []string {
	var out []string
	for _, p := range products {
		out = append(out, p.Slug)
	}
	return out
}

func ptr[T any](v T) *T { return &v }

func TestOnlyProductsWithAvailableKeysAreListed(t *testing.T) {
	f := newFixture(t)
	add := func(slug string, price int, active bool) string {
		return f.offer(f.product(slug, slug, "game", "steam", "GLOBAL"), price, nil, active)
	}

	f.product("no-offers", "x", "game", "steam", "GLOBAL")
	add("no-keys", 100, true)
	f.soldKeys(add("sold-out", 100, true), 1, 0)
	f.availableKey(add("inactive", 100, false))
	f.reservedKey(add("reserved", 100, true), 600)
	f.reservedKey(add("reservation-expired", 100, true), -1)
	f.availableKey(add("available", 200, true))

	f.assertSlugs(dto.PageQuery{Sort: dto.SortPriceAsc}, "reservation-expired", "available")
}

func TestCardUsesCheapestAvailableOffer(t *testing.T) {
	f := newFixture(t)
	id := f.product("elden", "Elden Ring", "game", "steam", "EUROPE")
	f.soldKeys(f.offer(id, 100, ptr(200), true), 1, 0)
	f.availableKey(f.offer(id, 200, ptr(400), false))
	f.availableKey(f.offer(id, 2399, ptr(5999), true))
	f.availableKey(f.offer(id, 3000, ptr(9999), true))

	products := f.list(dto.PageQuery{Sort: dto.SortPopular})
	if len(products) != 1 {
		t.Fatalf("got %d products, want 1", len(products))
	}
	p := products[0]
	if p.PriceCents != 2399 || p.ListPriceCents == nil || *p.ListPriceCents != 5999 || p.DiscountPercent == nil || *p.DiscountPercent != 60 {
		t.Errorf("price = %d, list = %v, discount = %v", p.PriceCents, p.ListPriceCents, p.DiscountPercent)
	}
	if p.Title != "Elden Ring" || p.Type != "game" || p.Platform != "Steam" || p.Region != "Europe" || p.Currency != "EUR" || p.CoverURL != nil {
		t.Errorf("product = %+v", p)
	}
}

func TestNoDiscount(t *testing.T) {
	f := newFixture(t)
	for slug, listPrice := range map[string]*int{"none": nil, "same-price": ptr(500)} {
		f.availableKey(f.offer(f.product(slug, slug, "game", "steam", "GLOBAL"), 500, listPrice, true))
	}

	products := f.list(dto.PageQuery{Sort: dto.SortNewest})
	if len(products) != 2 {
		t.Fatalf("got %d products, want 2", len(products))
	}
	for _, p := range products {
		if p.ListPriceCents != nil || p.DiscountPercent != nil {
			t.Errorf("%s: list = %v, discount = %v, want nil", p.Slug, p.ListPriceCents, p.DiscountPercent)
		}
	}
}

func TestFilters(t *testing.T) {
	f := newFixture(t)
	add := func(slug, productType, platform, region string, price int) {
		f.availableKey(f.offer(f.product(slug, slug, productType, platform, region), price, nil, true))
	}
	add("steam-global", "game", "steam", "GLOBAL", 100)
	add("steam-europe", "gift_card", "steam", "EUROPE", 200)
	add("xbox-asia", "game", "xbox", "ASIA", 300)

	tests := []struct {
		name   string
		filter dto.Filter
		want   []string
	}{
		{"none", dto.Filter{}, []string{"steam-global", "steam-europe", "xbox-asia"}},
		{"type", dto.Filter{Types: []string{"game"}}, []string{"steam-global", "xbox-asia"}},
		{"two types", dto.Filter{Types: []string{"game", "gift_card"}}, []string{"steam-global", "steam-europe", "xbox-asia"}},
		{"platform", dto.Filter{Platforms: []string{"xbox"}}, []string{"xbox-asia"}},
		{"unknown platform", dto.Filter{Platforms: []string{"sega"}}, nil},
		{"region includes global", dto.Filter{Regions: []string{"EUROPE"}}, []string{"steam-global", "steam-europe"}},
		{"only global", dto.Filter{Regions: []string{"GLOBAL"}}, []string{"steam-global"}},
		{"unknown region", dto.Filter{Regions: []string{"MARS"}}, nil},
		{"combined", dto.Filter{Types: []string{"game"}, Platforms: []string{"steam"}, Regions: []string{"EUROPE"}}, []string{"steam-global"}},
		{"price range includes both ends", dto.Filter{MinPrice: ptr(100), MaxPrice: ptr(200)}, []string{"steam-global", "steam-europe"}},
		{"min price", dto.Filter{MinPrice: ptr(201)}, []string{"xbox-asia"}},
		{"max price", dto.Filter{MaxPrice: ptr(199)}, []string{"steam-global"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f.t = t
			f.assertSlugs(dto.PageQuery{Filter: tt.filter, Sort: dto.SortPriceAsc}, tt.want...)
		})
	}
}

func TestPriceFilterChecksTheShownPrice(t *testing.T) {
	f := newFixture(t)
	id := f.product("elden", "Elden Ring", "game", "steam", "GLOBAL")
	f.availableKey(f.offer(id, 1174, nil, true))
	f.availableKey(f.offer(id, 2500, nil, true))

	f.assertSlugs(dto.PageQuery{Filter: dto.Filter{MinPrice: ptr(2000), MaxPrice: ptr(3000)}, Sort: dto.SortPriceAsc})
}

func TestSorts(t *testing.T) {
	f := newFixture(t)
	a, b, c := f.simple("a", "a", 300), f.simple("b", "b", 100), f.simple("c", "c", 200)
	f.exec(`UPDATE products SET created_at = now() - interval '3 days' WHERE slug = 'c'`)
	f.exec(`UPDATE products SET created_at = now() - interval '9 days' WHERE slug = 'a'`)

	f.soldKeys(a, 5, 400)
	f.soldKeys(a, 2, 3)
	f.soldKeys(b, 5, 100)
	f.soldKeys(b, 1, 3)
	f.soldKeys(c, 4, 20)

	tests := []struct {
		name string
		sort string
		days *int
		want []string
	}{
		{"price asc", dto.SortPriceAsc, nil, []string{"b", "c", "a"}},
		{"price desc", dto.SortPriceDesc, nil, []string{"a", "c", "b"}},
		{"newest", dto.SortNewest, nil, []string{"b", "c", "a"}},
		{"popular all time", dto.SortPopular, nil, []string{"a", "b", "c"}},
		{"popular year", dto.SortPopular, ptr(365), []string{"b", "c", "a"}},
		{"popular month", dto.SortPopular, ptr(30), []string{"c", "a", "b"}},
		{"popular week", dto.SortPopular, ptr(7), []string{"a", "b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f.t = t
			f.assertSlugs(dto.PageQuery{Sort: tt.sort, PeriodDays: tt.days}, tt.want...)
		})
	}
}

func TestPopularityCountsEveryOffer(t *testing.T) {
	f := newFixture(t)
	f.soldKeys(f.simple("one-offer", "x", 100), 3, 1)

	id := f.product("two-offers", "x", "game", "steam", "GLOBAL")
	first, second := f.offer(id, 100, nil, true), f.offer(id, 200, nil, false)
	f.availableKey(first)
	f.soldKeys(first, 2, 1)
	f.soldKeys(second, 2, 1)

	f.assertSlugs(dto.PageQuery{Sort: dto.SortPopular}, "two-offers", "one-offer")
}

func TestSearch(t *testing.T) {
	f := newFixture(t)
	f.simple("witcher", "The Witcher 3: Wild Hunt", 300)
	f.soldKeys(f.simple("witcher-goty", "The Witcher 3: Wild Hunt - Game of the Year Edition", 200), 5, 1)
	f.simple("hades", "Hades", 100)
	f.soldKeys(f.simple("hader", "Hader Knights", 100), 99, 1)
	f.simple("minecraft", "Minecraft 1720 Minecoins", 400)

	tests := []struct {
		name, search, sort string
		want               []string
	}{
		{"equal relevance goes by sales", "witcher", dto.SortRelevance, []string{"witcher-goty", "witcher"}},
		{"typo", "wicher", dto.SortRelevance, []string{"witcher-goty", "witcher"}},
		{"chosen sort is kept", "witcher", dto.SortPriceDesc, []string{"witcher", "witcher-goty"}},
		{"better match beats more sales", "hades", dto.SortRelevance, []string{"hades", "hader"}},
		{"part of a word", "craft", dto.SortRelevance, []string{"minecraft"}},
		{"no match", "zzzz", dto.SortRelevance, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f.t = t
			f.assertSlugs(dto.PageQuery{Filter: dto.Filter{Search: &tt.search}, Sort: tt.sort}, tt.want...)
		})
	}
}

func TestCursorVisitsEveryProductOnce(t *testing.T) {
	f := newFixture(t)
	for i := range 10 {
		// Prices and sales repeat, so ties cross page borders.
		f.soldKeys(f.simple(string(rune('a'+i)), "Elden Ring", 100*(1+i%3)), i%3, 1)
	}

	filter := dto.Filter{Search: ptr("elden")}
	for _, sort := range []string{dto.SortPopular, dto.SortNewest, dto.SortPriceAsc, dto.SortPriceDesc, dto.SortDiscount, dto.SortRelevance} {
		t.Run(sort, func(t *testing.T) {
			f.t = t
			want := slugs(f.list(dto.PageQuery{Filter: filter, Sort: sort}))
			if len(want) != 10 {
				t.Fatalf("got %d products, want 10", len(want))
			}

			var got []string
			var after *dto.Position
			for len(got) <= 10 {
				page := f.list(dto.PageQuery{Filter: filter, Sort: sort, After: after, Limit: 3})
				if len(page) == 0 {
					break
				}
				got = append(got, slugs(page)...)
				after = &page[len(page)-1].Position
			}
			if !slices.Equal(got, want) {
				t.Errorf("pages gave %v, want %v", got, want)
			}
		})
	}
}

func TestFilterOptions(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	if minCents, maxCents, err := f.repo.PriceRange(ctx); err != nil || minCents != 0 || maxCents != 0 {
		t.Errorf("empty catalog range = %d-%d, %v", minCents, maxCents, err)
	}
	f.simple("a", "a", 300)
	f.simple("b", "b", 100)
	f.offer(f.product("no-keys", "c", "game", "steam", "GLOBAL"), 5, nil, true)
	if minCents, maxCents, err := f.repo.PriceRange(ctx); err != nil || minCents != 100 || maxCents != 300 {
		t.Errorf("range = %d-%d, %v, want 100-300", minCents, maxCents, err)
	}

	platforms, err := f.repo.ListPlatforms(ctx)
	if err != nil || !slices.Equal(platforms, []dto.Option{{Value: "steam", Name: "Steam"}, {Value: "xbox", Name: "Xbox"}}) {
		t.Errorf("platforms = %v, %v", platforms, err)
	}
	regions, err := f.repo.ListRegions(ctx)
	if err != nil || len(regions) != 3 || regions[0] != (dto.Option{Value: "ASIA", Name: "Asia"}) {
		t.Errorf("regions = %v, %v", regions, err)
	}
}

func TestSoldKeyNeedsADate(t *testing.T) {
	f := newFixture(t)
	offerID := f.simple("a", "a", 100)
	_, err := f.repo.pool.Exec(context.Background(), `INSERT INTO digital_keys (offer_id, code_hash, code_encrypted, status) VALUES ($1, 'x', '', 'sold')`, offerID)
	if err == nil {
		t.Error("a sold key without sold_at was accepted")
	}
}
