package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

var errInvalidCleanupCount = errors.New("cleanup returned an invalid batch count")

const (
	googleAttemptCleanupInterval   = 15 * time.Minute
	googleAttemptCleanupBatchSize  = 100
	googleAttemptCleanupMaxBatches = 10
)

type googleAttemptCleaner interface {
	PurgeExpiredGoogleAttempts(context.Context, time.Time, int) (int, error)
}

func startGoogleAttemptCleanup(ctx context.Context, cleaner googleAttemptCleaner) func() {
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runGoogleAttemptCleanup(workerCtx, cleaner, googleAttemptCleanupInterval)
	}()
	return func() {
		cancel()
		<-done
	}
}

func runGoogleAttemptCleanup(ctx context.Context, cleaner googleAttemptCleaner, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := runGoogleAttemptCleanupCycle(ctx, cleaner); err != nil && ctx.Err() == nil {
			// Cleanup errors can include provider-independent storage details; log only the outcome.
			slog.Warn("Google attempt cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runGoogleAttemptCleanupCycle(ctx context.Context, cleaner googleAttemptCleaner) error {
	for range googleAttemptCleanupMaxBatches {
		deleted, err := cleaner.PurgeExpiredGoogleAttempts(ctx, time.Now().UTC(), googleAttemptCleanupBatchSize)
		if err != nil {
			return err
		}
		if deleted < 0 || deleted > googleAttemptCleanupBatchSize {
			return errInvalidCleanupCount
		}
		if deleted < googleAttemptCleanupBatchSize {
			return nil
		}
	}
	return nil
}
