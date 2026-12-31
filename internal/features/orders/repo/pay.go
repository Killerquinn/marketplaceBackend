package repo

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

// Pay charges a pending order once. The order and its keys stay locked during the charge.
func (r *Orders) Pay(ctx context.Context, userID, orderID, provider string, charge dto.ChargeFunc) (dto.Order, error) {
	var order dto.Order
	// A refused payment still changes the order, so it is returned after the commit instead of rolling back.
	var refused error

	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var status string
		var overdue bool
		err := tx.QueryRow(ctx, lockOrderQuery, orderID, userID).Scan(&status, &overdue)
		if errors.Is(err, pgx.ErrNoRows) {
			return shared.ErrOrderNotFound
		}
		if err != nil {
			return fmt.Errorf("lock order: %w", err)
		}

		order, err = findOrder(ctx, tx, userID, orderID)
		if err != nil || status == dto.StatusPaid {
			return err
		}
		if status != dto.StatusPending {
			return shared.ErrOrderClosed
		}

		keys, complete, err := lockReservedKeys(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if overdue || !complete {
			refused = shared.ErrOrderExpired
			return closeOrder(ctx, tx, orderID, dto.StatusFailed)
		}

		ref, err := charge(ctx, order)
		if errors.Is(err, shared.ErrPaymentDeclined) {
			refused = shared.ErrPaymentDeclined
			if err := savePayment(ctx, tx, orderID, provider, ref, dto.StatusCancelled); err != nil {
				return err
			}
			return closeOrder(ctx, tx, orderID, dto.StatusCancelled)
		}
		if err != nil {
			return fmt.Errorf("charge: %w", err)
		}

		if err := savePayment(ctx, tx, orderID, provider, ref, dto.StatusPaid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sellKeysQuery, keys); err != nil {
			return fmt.Errorf("sell keys: %w", err)
		}
		if _, err := tx.Exec(ctx, setOrderStatusQuery, orderID, dto.StatusPaid); err != nil {
			return fmt.Errorf("set status: %w", err)
		}
		order, err = findOrder(ctx, tx, userID, orderID)
		return err
	})
	if err != nil {
		return dto.Order{}, fmt.Errorf("orders.Pay: %w", err)
	}
	if refused != nil {
		return dto.Order{}, refused
	}
	return order, nil
}

// lockReservedKeys also reports whether the order still holds every key it needs.
func lockReservedKeys(ctx context.Context, tx pgx.Tx, orderID string) (keys []string, complete bool, err error) {
	rows, err := tx.Query(ctx, lockReservedKeysQuery, orderID)
	if err != nil {
		return nil, false, fmt.Errorf("lock keys: %w", err)
	}
	keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, false, fmt.Errorf("lock keys: %w", err)
	}

	var needed int
	if err := tx.QueryRow(ctx, countOrderedKeysQuery, orderID).Scan(&needed); err != nil {
		return nil, false, fmt.Errorf("count keys: %w", err)
	}
	return keys, len(keys) == needed, nil
}

func savePayment(ctx context.Context, tx pgx.Tx, orderID, provider, ref, status string) error {
	if _, err := tx.Exec(ctx, createPaymentQuery, orderID, provider, ref, status); err != nil {
		return fmt.Errorf("save payment: %w", err)
	}
	return nil
}

// closeOrder ends an unpaid order and releases its keys.
func closeOrder(ctx context.Context, tx pgx.Tx, orderID, status string) error {
	if _, err := tx.Exec(ctx, releaseKeysQuery, orderID); err != nil {
		return fmt.Errorf("release keys: %w", err)
	}
	if _, err := tx.Exec(ctx, setOrderStatusQuery, orderID, status); err != nil {
		return fmt.Errorf("set status: %w", err)
	}
	return nil
}
