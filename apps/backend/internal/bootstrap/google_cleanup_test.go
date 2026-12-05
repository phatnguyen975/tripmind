package bootstrap

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestGoogleAttemptCleanupStopsAtBatchBound(t *testing.T) {
	var calls int
	cleaner := googleAttemptCleanerFunc(func(_ context.Context, _ time.Time, limit int) (int, error) {
		calls++
		return limit, nil
	})
	if err := runGoogleAttemptCleanupCycle(context.Background(), cleaner); err != nil {
		t.Fatal(err)
	}
	if calls != googleAttemptCleanupMaxBatches {
		t.Fatalf("cleanup batches = %d, want %d", calls, googleAttemptCleanupMaxBatches)
	}
}

func TestGoogleAttemptCleanupRejectsInvalidCounts(t *testing.T) {
	cleaner := googleAttemptCleanerFunc(func(context.Context, time.Time, int) (int, error) {
		return googleAttemptCleanupBatchSize + 1, nil
	})
	if err := runGoogleAttemptCleanupCycle(context.Background(), cleaner); !errors.Is(err, errInvalidCleanupCount) {
		t.Fatalf("cleanup error = %v", err)
	}
}

func TestGoogleAttemptCleanupRetriesOnNextTickAndStopsOnCancellation(t *testing.T) {
	var calls atomic.Int32
	called := make(chan struct{}, 3)
	cleaner := googleAttemptCleanerFunc(func(context.Context, time.Time, int) (int, error) {
		call := calls.Add(1)
		called <- struct{}{}
		if call == 1 {
			return 0, errors.New("synthetic cleanup failure")
		}
		return 0, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runGoogleAttemptCleanup(ctx, cleaner, 10*time.Millisecond)
	}()
	for range 2 {
		select {
		case <-called:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("cleanup worker did not retry after failure")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleanup worker did not stop after cancellation")
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("cleanup calls after cancellation = %d, want 2", got)
	}
}

type googleAttemptCleanerFunc func(context.Context, time.Time, int) (int, error)

func (f googleAttemptCleanerFunc) PurgeExpiredGoogleAttempts(ctx context.Context, now time.Time, batchSize int) (int, error) {
	return f(ctx, now, batchSize)
}
