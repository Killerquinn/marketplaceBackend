package service

import (
	"context"
	"time"

	"go.uber.org/zap"
)

const (
	cleanupInterval = time.Minute
	cleanupBatch    = 100
)

// RunCleanup fails overdue orders that nobody opens again. It returns when ctx is cancelled.
func (o *Orders) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()

	for {
		o.failOverdue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (o *Orders) failOverdue(ctx context.Context) {
	for ctx.Err() == nil {
		failed, err := o.repo.FailOverdue(ctx, cleanupBatch)
		if err != nil {
			if ctx.Err() == nil {
				o.log.Error("orders cleanup failed", zap.Error(err))
			}
			return
		}
		if failed > 0 {
			o.log.Info("overdue orders failed", zap.Int("count", failed))
		}
		if failed < cleanupBatch {
			return
		}
	}
}
