package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type cartLine struct {
	OfferID    string
	Quantity   int
	PriceCents int
	Title      string
	CanBuy     bool
}

// Create turns the cart into a pending order and reserves its keys. Any error rolls everything back.
func (r *Orders) Create(ctx context.Context, userID string, reservation time.Duration) (dto.Order, error) {
	var order dto.Order
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		lines, err := lockCart(ctx, tx, userID)
		if err != nil {
			return err
		}
		if err := checkNoPendingOrder(ctx, tx, userID); err != nil {
			return err
		}
		keys, err := pickKeys(ctx, tx, lines)
		if err != nil {
			return err
		}

		orderID, err := saveOrder(ctx, tx, userID, lines, keys, reservation)
		if err != nil {
			return err
		}
		order, err = findOrder(ctx, tx, userID, orderID)
		return err
	})
	if err != nil {
		return dto.Order{}, fmt.Errorf("orders.Create: %w", err)
	}
	return order, nil
}

func lockCart(ctx context.Context, tx pgx.Tx, userID string) ([]cartLine, error) {
	rows, err := tx.Query(ctx, lockCartQuery, userID, dto.Currency)
	if err != nil {
		return nil, fmt.Errorf("lock cart: %w", err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowToStructByPos[cartLine])
	if err != nil {
		return nil, fmt.Errorf("lock cart: %w", err)
	}
	if len(lines) == 0 {
		return nil, shared.ErrEmptyCart
	}
	return lines, nil
}

func checkNoPendingOrder(ctx context.Context, tx pgx.Tx, userID string) error {
	if _, err := tx.Exec(ctx, failUserOverdueQuery, userID); err != nil {
		return fmt.Errorf("fail overdue: %w", err)
	}

	var pendingID string
	err := tx.QueryRow(ctx, findPendingOrderQuery, userID).Scan(&pendingID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find pending order: %w", err)
	}
	return shared.PendingOrderError{OrderID: pendingID}
}

// pickKeys locks the keys for every line, or returns all lines that can't be fulfilled.
func pickKeys(ctx context.Context, tx pgx.Tx, lines []cartLine) (map[string][]string, error) {
	keys := map[string][]string{}
	var unavailable []shared.UnavailableItem
	for _, line := range lines {
		if line.CanBuy {
			rows, err := tx.Query(ctx, pickKeysQuery, line.OfferID, line.Quantity)
			if err != nil {
				return nil, fmt.Errorf("pick keys: %w", err)
			}
			keys[line.OfferID], err = pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return nil, fmt.Errorf("pick keys: %w", err)
			}
		}
		if picked := len(keys[line.OfferID]); picked < line.Quantity {
			unavailable = append(unavailable, shared.UnavailableItem{
				OfferID: line.OfferID, Title: line.Title, Requested: line.Quantity, AvailableCount: picked,
			})
		}
	}
	if len(unavailable) > 0 {
		return nil, shared.UnavailableItemsError{Items: unavailable}
	}
	return keys, nil
}

func saveOrder(ctx context.Context, tx pgx.Tx, userID string, lines []cartLine, keys map[string][]string, reservation time.Duration) (string, error) {
	total := 0
	offerIDs := make([]string, len(lines))
	for i, line := range lines {
		total += line.PriceCents * line.Quantity
		offerIDs[i] = line.OfferID
	}

	var orderID string
	err := tx.QueryRow(ctx, createOrderQuery, userID, total, dto.Currency, reservation.Seconds()).Scan(&orderID)
	if err != nil {
		return "", fmt.Errorf("create order: %w", err)
	}
	for _, line := range lines {
		_, err := tx.Exec(ctx, createOrderItemQuery, orderID, line.OfferID, line.PriceCents, line.Quantity, keys[line.OfferID])
		if err != nil {
			return "", fmt.Errorf("create item: %w", err)
		}
	}
	// Only the ordered items: another tab may have just added something new.
	if _, err := tx.Exec(ctx, clearCartQuery, userID, offerIDs); err != nil {
		return "", fmt.Errorf("clear cart: %w", err)
	}
	return orderID, nil
}
