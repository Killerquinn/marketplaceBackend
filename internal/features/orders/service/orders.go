// Package service holds the orders use cases.
package service

import (
	"context"
	"fmt"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

const (
	reservation   = 15 * time.Minute
	chargeTimeout = 5 * time.Second
	defaultLimit  = 20
	maxLimit      = 50
)

type OrdersRepo interface {
	Create(ctx context.Context, userID string, reservation time.Duration) (dto.Order, error)
	Pay(ctx context.Context, userID, orderID, provider string, charge dto.ChargeFunc) (dto.Order, error)
	List(ctx context.Context, userID string, after *dto.Position, limit int) ([]dto.Order, error)
	Find(ctx context.Context, userID, orderID string) (dto.Order, error)
	FailUserOverdue(ctx context.Context, userID string) error
	FailOverdue(ctx context.Context, limit int) (int, error)
}

// PaymentProvider charges for an order. Charge returns shared.ErrPaymentDeclined if the customer can't pay,
// any other error leaves the order pending. The order ID can serve as the idempotency key.
type PaymentProvider interface {
	Name() string
	Charge(ctx context.Context, order dto.Order) (ref string, err error)
}

type Decrypter interface {
	Decrypt(encrypted []byte) (string, error)
}

type Orders struct {
	log      *zap.Logger
	repo     OrdersRepo
	payments PaymentProvider
	keys     Decrypter
}

func New(log *zap.Logger, repo OrdersRepo, payments PaymentProvider, keys Decrypter) *Orders {
	return &Orders{log: log, repo: repo, payments: payments, keys: keys}
}

func (o *Orders) Create(ctx context.Context, userID string) (dto.Order, error) {
	order, err := o.repo.Create(ctx, userID, reservation)
	if err != nil {
		return dto.Order{}, fmt.Errorf("orders.Create: %w", err)
	}
	return order, nil
}

// Pay returns a paid order unchanged, so repeating it is safe.
func (o *Orders) Pay(ctx context.Context, userID, orderID string) (dto.Order, error) {
	charge := func(ctx context.Context, order dto.Order) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, chargeTimeout)
		defer cancel()
		return o.payments.Charge(ctx, order)
	}

	order, err := o.repo.Pay(ctx, userID, orderID, o.payments.Name(), charge)
	if err != nil {
		return dto.Order{}, fmt.Errorf("orders.Pay: %w", err)
	}
	return o.withKeys(order)
}

func (o *Orders) Get(ctx context.Context, userID, orderID string) (dto.Order, error) {
	const op = "orders.Get"

	if err := o.repo.FailUserOverdue(ctx, userID); err != nil {
		return dto.Order{}, fmt.Errorf("%s: %w", op, err)
	}
	order, err := o.repo.Find(ctx, userID, orderID)
	if err != nil {
		return dto.Order{}, fmt.Errorf("%s: %w", op, err)
	}
	return o.withKeys(order)
}

// List returns the history without keys. A limit of 0 means the default.
func (o *Orders) List(ctx context.Context, userID, cursor string, limit int) (dto.Page, error) {
	const op = "orders.List"

	if limit == 0 {
		limit = defaultLimit
	}
	if limit < 1 || limit > maxLimit {
		return dto.Page{}, shared.ErrInvalidOrdersLimit
	}
	var after *dto.Position
	if cursor != "" {
		position, err := decodeCursor(cursor)
		if err != nil {
			return dto.Page{}, err
		}
		after = &position
	}

	if err := o.repo.FailUserOverdue(ctx, userID); err != nil {
		return dto.Page{}, fmt.Errorf("%s: %w", op, err)
	}
	orders, err := o.repo.List(ctx, userID, after, limit+1) // one extra row tells us if there is a next page
	if err != nil {
		return dto.Page{}, fmt.Errorf("%s: %w", op, err)
	}

	page := dto.Page{Orders: orders}
	if len(orders) > limit {
		page.Orders = orders[:limit]
		last := page.Orders[limit-1]
		next := encodeCursor(dto.Position{CreatedAt: last.CreatedAt, ID: last.ID})
		page.NextCursor = &next
	}
	return page, nil
}

func (o *Orders) withKeys(order dto.Order) (dto.Order, error) {
	if order.Status != dto.StatusPaid {
		return order, nil
	}
	for i := range order.Items {
		item := &order.Items[i]
		for _, encrypted := range item.EncryptedKeys {
			code, err := o.keys.Decrypt(encrypted)
			if err != nil {
				return dto.Order{}, fmt.Errorf("orders.withKeys: order %s: %w", order.ID, err)
			}
			item.Keys = append(item.Keys, code)
		}
	}
	return order, nil
}
