package service

import (
	"context"
	"fmt"
	"math"

	"github.com/killerquinn/marketplaceBackend/internal/features/cart/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

// Merge adds the guest cart to the saved one and reports every item that was capped or skipped.
func (c *Cart) Merge(ctx context.Context, userID string, guest []dto.GuestItem) (dto.MergedCart, error) {
	const op = "cart.Merge"

	valid, malformed, err := sumByOffer(guest)
	if err != nil {
		return dto.MergedCart{}, err
	}

	adjusted := []dto.MergedItem{}
	if len(valid) > 0 {
		merged, err := c.repo.MergeItems(ctx, userID, valid)
		if err != nil {
			return dto.MergedCart{}, fmt.Errorf("%s: %w", op, err)
		}
		for _, item := range merged {
			if item.Quantity != item.Requested {
				adjusted = append(adjusted, item)
			}
		}
	}
	for _, item := range malformed {
		adjusted = append(adjusted, dto.MergedItem{OfferID: item.OfferID, Requested: item.Quantity})
	}

	cart, err := c.Get(ctx, userID)
	if err != nil {
		return dto.MergedCart{}, fmt.Errorf("%s: %w", op, err)
	}
	return dto.MergedCart{Cart: cart, Adjusted: adjusted}, nil
}

// sumByOffer joins repeated offers. Items whose offer ID isn't a UUID are returned separately.
func sumByOffer(guest []dto.GuestItem) (valid, malformed []dto.GuestItem, err error) {
	position := map[string]int{}
	for _, item := range guest {
		if item.Quantity < 1 {
			return nil, nil, shared.ErrInvalidMergeQuantity
		}
		item.Quantity = min(item.Quantity, math.MaxInt32) // the sums can't overflow

		id, ok := dto.NormalizeOfferID(item.OfferID)
		if !ok {
			malformed = append(malformed, item)
			continue
		}
		if i, seen := position[id]; seen {
			valid[i].Quantity += item.Quantity
			continue
		}
		position[id] = len(valid)
		valid = append(valid, dto.GuestItem{OfferID: id, Quantity: item.Quantity})
	}
	return valid, malformed, nil
}
