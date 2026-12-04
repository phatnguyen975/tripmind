package bootstrap

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestPasswordRecoveryCleanupCycleStopsAtBatchBound(t *testing.T) {
	var calls int
	cleaner := recoveryChallengeCleanerFunc(func(_ context.Context, _ time.Time, limit int) (int, error) {
		calls++
		return limit, nil
	})
	if err := runPasswordRecoveryCleanupCycle(context.Background(), cleaner); err != nil {
		t.Fatal(err)
	}
	if calls != passwordRecoveryCleanupMaxBatches {
		t.Fatalf("cleanup batches=%d, want bound %d", calls, passwordRecoveryCleanupMaxBatches)
	}
}

func TestPasswordRecoveryCleanupCycleStopsWhenNoExpiredRowsRemain(t *testing.T) {
	var calls int
	cleaner := recoveryChallengeCleanerFunc(func(context.Context, time.Time, int) (int, error) {
		calls++
		if calls == 1 {
			return passwordRecoveryCleanupBatchSize, nil
		}
		return 0, nil
	})
	if err := runPasswordRecoveryCleanupCycle(context.Background(), cleaner); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("cleanup batches=%d, want first batch and empty batch", calls)
	}
}

func TestPasswordRecoveryCleanupRetriesOnNextTickAndStopsOnCancellation(t *testing.T) {
	var calls atomic.Int32
	called := make(chan struct{}, 3)
	cleaner := recoveryChallengeCleanerFunc(func(context.Context, time.Time, int) (int, error) {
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
		runPasswordRecoveryCleanup(ctx, cleaner, 10*time.Millisecond)
	}()
	for range 2 {
		select {
		case <-called:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("cleanup worker did not run its immediate and retry cycles")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleanup worker did not stop after cancellation")
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("cleanup calls after cancellation=%d, want 2", got)
	}
}

type recoveryChallengeCleanerFunc func(context.Context, time.Time, int) (int, error)

func (f recoveryChallengeCleanerFunc) PurgeExpiredPasswordRecoveryChallenges(ctx context.Context, cutoff time.Time, batchSize int) (int, error) {
	return f(ctx, cutoff, batchSize)
}
