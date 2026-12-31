// Package shared holds the errors used across features and layers.
package shared

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidEmail  = errors.New("invalid email")
	ErrInvalidCode   = errors.New("invalid or expired code")
	ErrInvalidLink   = errors.New("invalid or expired link")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrNotFound      = errors.New("not found")
	ErrEmailTaken    = errors.New("email already taken")
	ErrUsernameTaken = errors.New("username already taken")

	ErrInvalidText          = errors.New("parameters contain invalid characters")
	ErrInvalidType          = errors.New("unknown type")
	ErrInvalidPrice         = errors.New("min_price and max_price must be whole numbers of cents, 0 or more")
	ErrInvalidPriceRange    = errors.New("min_price can't be higher than max_price")
	ErrInvalidLimit         = errors.New("limit must be between 1 and 60")
	ErrInvalidSort          = errors.New("sort must be popular, newest, price_asc, price_desc or relevance")
	ErrInvalidPeriod        = errors.New("period must be all, year, month or week")
	ErrInvalidCursor        = errors.New("cursor is invalid or belongs to another sort")
	ErrSearchTooLong        = errors.New("q can't be longer than 100 characters")
	ErrRelevanceNeedsSearch = errors.New("sort=relevance needs q")
	ErrProductNotFound      = errors.New("product not found")

	ErrOfferNotFound        = errors.New("offer not found")
	ErrInvalidQuantity      = errors.New("quantity must be between 0 and 10")
	ErrInvalidMergeQuantity = errors.New("every quantity must be 1 or more")
	ErrCartCurrency         = errors.New("only EUR offers can be added to the cart")

	ErrNoMailer = errors.New("no real mailer yet, and the log mailer would write login links to production logs")
)

// NotEnoughStockError tells how many keys can still be bought.
type NotEnoughStockError struct {
	Available int
}

func (e NotEnoughStockError) Error() string {
	if e.Available == 0 {
		return "out of stock"
	}
	return fmt.Sprintf("only %d available", e.Available)
}
