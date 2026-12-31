package service

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/features/orders/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"go.uber.org/zap"
)

type fakeRepo struct {
	OrdersRepo
	order   dto.Order
	limit   int
	batches []int
	err     error
	called  chan struct{}
}

func (f *fakeRepo) Pay(ctx context.Context, _, _, _ string, charge dto.ChargeFunc) (dto.Order, error) {
	_, err := charge(ctx, f.order)
	return f.order, err
}

func (f *fakeRepo) Find(context.Context, string, string) (dto.Order, error) { return f.order, f.err }

func (f *fakeRepo) FailUserOverdue(context.Context, string) error { return nil }

func (f *fakeRepo) List(_ context.Context, _ string, _ *dto.Position, limit int) ([]dto.Order, error) {
	f.limit = limit
	return []dto.Order{}, f.err
}

func (f *fakeRepo) FailOverdue(context.Context, int) (int, error) {
	if f.called != nil {
		f.called <- struct{}{}
	}
	if len(f.batches) == 0 {
		return 0, f.err
	}
	failed := f.batches[0]
	f.batches = f.batches[1:]
	return failed, nil
}

type fakeProvider struct{ deadline time.Duration }

func (*fakeProvider) Name() string { return "fake" }

func (f *fakeProvider) Charge(ctx context.Context, _ dto.Order) (string, error) {
	if end, ok := ctx.Deadline(); ok {
		f.deadline = time.Until(end)
	}
	return "ref", nil
}

type fakeKeys struct{ err error }

func (f fakeKeys) Decrypt(encrypted []byte) (string, error) {
	return "code " + string(encrypted), f.err
}

func TestChargeHasATimeout(t *testing.T) {
	provider := &fakeProvider{}
	if _, err := New(zap.NewNop(), &fakeRepo{}, provider, fakeKeys{}).Pay(context.Background(), "user", "order"); err != nil {
		t.Fatal(err)
	}
	if provider.deadline <= 0 || provider.deadline > chargeTimeout {
		t.Errorf("deadline in %s, want up to %s", provider.deadline, chargeTimeout)
	}
}

func TestKeysNeedAPaidOrder(t *testing.T) {
	for status, want := range map[string]int{dto.StatusPaid: 1, dto.StatusPending: 0, dto.StatusFailed: 0, dto.StatusCancelled: 0} {
		repo := &fakeRepo{order: dto.Order{Status: status, Items: []dto.Item{{EncryptedKeys: [][]byte{[]byte("1")}}}}}
		order, err := New(zap.NewNop(), repo, nil, fakeKeys{}).Get(context.Background(), "user", "order")
		if err != nil || len(order.Items[0].Keys) != want {
			t.Errorf("%s: keys = %v, %v", status, order.Items[0].Keys, err)
		}
	}

	broken := errors.New("broken")
	repo := &fakeRepo{order: dto.Order{Status: dto.StatusPaid, Items: []dto.Item{{EncryptedKeys: [][]byte{nil}}}}}
	if _, err := New(zap.NewNop(), repo, nil, fakeKeys{broken}).Get(context.Background(), "user", "order"); !errors.Is(err, broken) {
		t.Errorf("err = %v", err)
	}
}

func TestListLimits(t *testing.T) {
	for limit, want := range map[int]int{0: 21, 1: 2, 50: 51} {
		repo := &fakeRepo{}
		if _, err := New(zap.NewNop(), repo, nil, nil).List(context.Background(), "user", "", limit); err != nil || repo.limit != want {
			t.Errorf("%d: repo limit = %d, want %d, %v", limit, repo.limit, want, err)
		}
	}
	for _, limit := range []int{-1, 51} {
		if _, err := New(zap.NewNop(), &fakeRepo{}, nil, nil).List(context.Background(), "user", "", limit); !errors.Is(err, shared.ErrInvalidOrdersLimit) {
			t.Errorf("%d: err = %v", limit, err)
		}
	}
}

func TestInvalidCursors(t *testing.T) {
	encode := base64.RawURLEncoding.EncodeToString
	for _, cursor := range []string{"%", encode([]byte("{")), encode([]byte(`{"t":"2026-01-01T00:00:00Z","id":"1"}`)), encode([]byte(`{"t":"yesterday"}`))} {
		if _, err := New(zap.NewNop(), &fakeRepo{}, nil, nil).List(context.Background(), "user", cursor, 0); !errors.Is(err, shared.ErrInvalidOrdersCursor) {
			t.Errorf("%q: err = %v", cursor, err)
		}
	}
}

func TestCleanupEmptiesTheBacklog(t *testing.T) {
	repo := &fakeRepo{batches: []int{cleanupBatch, cleanupBatch, 3, 7}}
	New(zap.NewNop(), repo, nil, nil).failOverdue(context.Background())
	if len(repo.batches) != 1 {
		t.Errorf("%d batches left, want 1: it stops after a batch that isn't full", len(repo.batches))
	}
}

func TestCleanupRunsAtStartAndStops(t *testing.T) {
	// An error must not end the job.
	repo := &fakeRepo{err: errors.New("db"), called: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		New(zap.NewNop(), repo, nil, nil).RunCleanup(ctx)
	}()
	<-repo.called
	select {
	case <-done:
		t.Fatal("the job ended after an error")
	case <-time.After(20 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the job didn't stop")
	}
}
