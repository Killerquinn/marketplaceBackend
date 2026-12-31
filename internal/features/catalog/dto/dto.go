// Package dto holds the data passed between the catalog layers.
package dto

const (
	SortPopular   = "popular"
	SortNewest    = "newest"
	SortPriceAsc  = "price_asc"
	SortPriceDesc = "price_desc"
	SortDiscount  = "discount"
	SortRelevance = "relevance"
)

const (
	PeriodAll   = "all"
	PeriodYear  = "year"
	PeriodMonth = "month"
	PeriodWeek  = "week"
)

type ListRequest struct {
	Types     []string
	Platforms []string
	Regions   []string
	MinPrice  *int
	MaxPrice  *int
	Search    string
	Sort      string
	Period    string
	Cursor    string
	Limit     int
}

// Filter decides which products match. Nil fields are not applied.
type Filter struct {
	Types     []string
	Platforms []string
	Regions   []string
	MinPrice  *int
	MaxPrice  *int
	Search    *string
}

type PageQuery struct {
	Filter     Filter
	Sort       string
	PeriodDays *int
	After      *Position
	Limit      int
}

// Position is a product's place in the sorted list.
type Position struct {
	SortValue int64
	TieValue  int64
	ID        string
}

type Product struct {
	Slug            string  `json:"slug"`
	Title           string  `json:"title"`
	CoverURL        *string `json:"cover_url"`
	Type            string  `json:"type"`
	Platform        string  `json:"platform"`
	Region          string  `json:"region"`
	PriceCents      int     `json:"price_cents"`
	ListPriceCents  *int    `json:"list_price_cents"`
	DiscountPercent *int    `json:"discount_percent"`
	Currency        string  `json:"currency"`

	Position Position `json:"-"`
}

type Page struct {
	Products   []Product `json:"products"`
	NextCursor *string   `json:"next_cursor"`
	Total      *int      `json:"total,omitempty"`
}

type Option struct {
	Value string `json:"value"`
	Name  string `json:"name"`
}

type Filters struct {
	Types         []Option `json:"types"`
	Platforms     []Option `json:"platforms"`
	Regions       []Option `json:"regions"`
	MinPriceCents int      `json:"min_price_cents"`
	MaxPriceCents int      `json:"max_price_cents"`
}

// ProductTypes must match the CHECK on products.product_type.
var ProductTypes = []Option{
	{Value: "game", Name: "Games"},
	{Value: "gift_card", Name: "Gift cards"},
	{Value: "egift_card", Name: "eGift cards"},
	{Value: "in_game_currency", Name: "In-game currency"},
	{Value: "subscription", Name: "Subscriptions"},
}

// ProductPage is a single product with every offer that can be bought now.
type ProductPage struct {
	ID            string  `json:"id"`
	Slug          string  `json:"slug"`
	Title         string  `json:"title"`
	Description   string  `json:"description"`
	Type          string  `json:"type"`
	CoverURL      *string `json:"cover_url"`
	Platform      string  `json:"platform"`
	Region        Region  `json:"region"`
	MinPriceCents *int    `json:"min_price_cents"`
	Currency      *string `json:"currency"`
	Offers        []Offer `json:"offers"`
}

type Region struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type Offer struct {
	ID              string `json:"offer_id"`
	Seller          Seller `json:"seller"`
	PriceCents      int    `json:"price_cents"`
	ListPriceCents  *int   `json:"list_price_cents"`
	DiscountPercent *int   `json:"discount_percent"`
	Currency        string `json:"currency"`
	AvailableCount  int    `json:"available_count"`
}

type Seller struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Rating *float64 `json:"rating"`
	Avatar *string  `json:"avatar"`
}
