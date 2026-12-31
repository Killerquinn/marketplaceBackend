// Package dto holds the data passed between the orders layers.
package dto

import (
	"context"
	"time"
)

// Currency is the only one an order can have, see the cart.
const Currency = "EUR"

const (
	StatusPending   = "pending"
	StatusPaid      = "paid"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

type Order struct {
	ID         string    `json:"id"`
	Status     string    `json:"status"`
	TotalCents int       `json:"total_cents"`
	Currency   string    `json:"currency"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Items      []Item    `json:"items"`
}

type Item struct {
	OfferID        string  `json:"offer_id"`
	Quantity       int     `json:"quantity"`
	UnitPriceCents int     `json:"unit_price_cents"`
	LineTotalCents int     `json:"line_total_cents"`
	Product        Product `json:"product"`
	Seller         Seller  `json:"seller"`
	// Keys are filled only for a single paid order.
	Keys []string `json:"keys,omitempty"`

	ID            string   `json:"-"`
	EncryptedKeys [][]byte `json:"-"`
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

type Page struct {
	Orders     []Order `json:"orders"`
	NextCursor *string `json:"next_cursor"`
}

// Position is an order's place in the history.
type Position struct {
	CreatedAt time.Time
	ID        string
}

type ChargeFunc func(ctx context.Context, order Order) (ref string, err error)
