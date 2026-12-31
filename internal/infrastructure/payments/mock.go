// Package payments holds the payment providers.
package payments

import (
	"context"

	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	genfuncs "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/gen-funcs"
)

// MockProvider accepts every payment and moves no money.
type MockProvider struct{}

func (MockProvider) Name() string { return "mock" }

func (MockProvider) Charge(context.Context, dto.Order) (string, error) {
	return "mock_" + genfuncs.GenerateToken(), nil
}
