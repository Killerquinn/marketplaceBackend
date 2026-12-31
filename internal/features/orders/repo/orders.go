// Package repo holds the orders SQL queries and transactions.
package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type Orders struct {
	pool *pgxpool.Pool
}

func NewOrders(pool *pgxpool.Pool) *Orders {
	return &Orders{pool: pool}
}

// querier is the pool or a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// List returns orders without keys, newest first.
func (r *Orders) List(ctx context.Context, userID string, after *dto.Position, limit int) ([]dto.Order, error) {
	var afterTime *time.Time
	var afterID *string
	if after != nil {
		afterTime, afterID = &after.CreatedAt, &after.ID
	}

	orders, err := loadOrders(ctx, r.pool, listOrdersQuery, userID, afterTime, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("orders.List: %w", err)
	}
	return orders, nil
}

// Find returns the order with its encrypted keys if it is paid.
func (r *Orders) Find(ctx context.Context, userID, orderID string) (dto.Order, error) {
	order, err := findOrder(ctx, r.pool, userID, orderID)
	if errors.Is(err, shared.ErrOrderNotFound) {
		return dto.Order{}, err
	}
	if err != nil {
		return dto.Order{}, fmt.Errorf("orders.Find: %w", err)
	}
	return order, nil
}

// FailUserOverdue fails the user's order whose reservation has ended and releases its keys.
func (r *Orders) FailUserOverdue(ctx context.Context, userID string) error {
	if _, err := r.pool.Exec(ctx, failUserOverdueQuery, userID); err != nil {
		return fmt.Errorf("orders.FailUserOverdue: %w", err)
	}
	return nil
}

// FailOverdue does the same for up to limit orders of any user and returns how many it failed.
func (r *Orders) FailOverdue(ctx context.Context, limit int) (int, error) {
	var failed int
	if err := r.pool.QueryRow(ctx, failAllOverdueQuery, limit).Scan(&failed); err != nil {
		return 0, fmt.Errorf("orders.FailOverdue: %w", err)
	}
	return failed, nil
}

func findOrder(ctx context.Context, db querier, userID, orderID string) (dto.Order, error) {
	orders, err := loadOrders(ctx, db, findOrderQuery, orderID, userID)
	if err != nil {
		return dto.Order{}, err
	}
	if len(orders) == 0 {
		return dto.Order{}, shared.ErrOrderNotFound
	}
	order := orders[0]
	if order.Status != dto.StatusPaid {
		return order, nil
	}

	items := map[string]*dto.Item{}
	for i := range order.Items {
		items[order.Items[i].ID] = &order.Items[i]
	}
	rows, err := db.Query(ctx, listPaidKeysQuery, orderID)
	if err != nil {
		return dto.Order{}, fmt.Errorf("list keys: %w", err)
	}
	var itemID string
	var encrypted []byte
	_, err = pgx.ForEachRow(rows, []any{&itemID, &encrypted}, func() error {
		items[itemID].EncryptedKeys = append(items[itemID].EncryptedKeys, encrypted)
		return nil
	})
	if err != nil {
		return dto.Order{}, fmt.Errorf("list keys: %w", err)
	}
	return order, nil
}

// loadOrders runs a query that selects orderColumns and adds the items with one more query.
func loadOrders(ctx context.Context, db querier, query string, args ...any) ([]dto.Order, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (dto.Order, error) {
		var o dto.Order
		err := row.Scan(&o.ID, &o.Status, &o.TotalCents, &o.Currency, &o.CreatedAt, &o.ExpiresAt)
		o.CreatedAt, o.ExpiresAt = o.CreatedAt.UTC(), o.ExpiresAt.UTC()
		return o, err
	})
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}

	ids := make([]string, len(orders))
	position := map[string]int{}
	for i, order := range orders {
		ids[i], position[order.ID] = order.ID, i
	}
	rows, err = db.Query(ctx, listOrderItemsQuery, ids)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var orderID string
		var i dto.Item
		err := rows.Scan(&orderID, &i.ID, &i.OfferID, &i.Quantity, &i.UnitPriceCents, &i.LineTotalCents,
			&i.Product.Slug, &i.Product.Title, &i.Product.CoverURL, &i.Product.Platform, &i.Product.Region,
			&i.Seller.ID, &i.Seller.Name)
		if err != nil {
			return nil, fmt.Errorf("list items: %w", err)
		}
		order := &orders[position[orderID]]
		order.Items = append(order.Items, i)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	return orders, nil
}
