// Package dto holds the data passed between the cart layers.
package dto

import "github.com/jackc/pgx/v5/pgtype"

// Currency is the only one a cart can hold. Prices in different currencies can't be summed,
// so offers in any other currency are refused.
const Currency = "EUR"

// MaxQuantity is the limit per offer, not per product.
const MaxQuantity = 10

// SetItemRequest uses a pointer to tell a missing quantity from 0, which removes the item.
type SetItemRequest struct {
	Quantity *int `json:"quantity"`
}

type MergeRequest struct {
	Items []GuestItem `json:"items"`
}

type GuestItem struct {
	OfferID  string `json:"offer_id"`
	Quantity int    `json:"quantity"`
}

type Cart struct {
	Items      []Item `json:"items"`
	TotalCents int    `json:"total_cents"`
	Currency   string `json:"currency"`
}

type Item struct {
	OfferID        string  `json:"offer_id"`
	Quantity       int     `json:"quantity"`
	UnitPriceCents int     `json:"unit_price_cents"`
	LineTotalCents int     `json:"line_total_cents"`
	AvailableCount int     `json:"available_count"`
	Unavailable    bool    `json:"unavailable"`
	Product        Product `json:"product"`
	Seller         Seller  `json:"seller"`
}

type Product struct {
	Slug     string  `json:"slug"`
	Title    string  `json:"title"`
	CoverURL *string `json:"cover_url"`
	Platform string  `json:"platform"`
	Region   string  `json:"region"`
}

type Seller struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type MergedCart struct {
	Cart
	Adjusted []MergedItem `json:"adjusted"`
}

// MergedItem compares the summed quantity with the one the cart holds after the merge.
type MergedItem struct {
	OfferID   string `json:"offer_id"`
	Requested int    `json:"requested"`
	Quantity  int    `json:"quantity"`
}

// Stock describes an active offer.
type Stock struct {
	Currency       string
	AvailableCount int
}

// NormalizeOfferID returns the ID the way Postgres writes it, or false if it isn't a UUID.
func NormalizeOfferID(raw string) (string, bool) {
	var id pgtype.UUID
	if err := id.Scan(raw); err != nil {
		return "", false
	}
	return id.String(), true
}
