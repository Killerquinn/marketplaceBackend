// Package dto holds the data passed between the homepage layers.
package dto

const (
	BlockBanners      = "banners"
	BlockBestSellers  = "best_sellers"
	BlockDeals        = "deals"
	BlockLowestPrices = "lowest_prices"
	BlockNew          = "new"
)

type Page struct {
	Blocks []Block `json:"blocks"`
}

// Block items are banners or catalog products, depending on the type.
type Block struct {
	Type  string `json:"type"`
	Title string `json:"title,omitempty"`
	Items []any  `json:"items"`
}

type Banner struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	ImageURL string `json:"image_url"`
	LinkURL  string `json:"link_url"`
	Size     string `json:"size"`
}
