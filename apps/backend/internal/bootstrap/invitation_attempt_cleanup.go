package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	invitationAttemptCleanupInterval   = 15 * time.Minute
	invitationAttemptCleanupBatchSize  = 100
	invitationAttemptCleanupMaxBatches = 10
)

// invitationAttemptCleaner deletes invitation attempt windows that have ended.
type invitationAttemptCleaner interface {
	PurgeEndedInvitationAttemptWindows(ctx context.Context, now time.Time, batchSize int) (int, error)
}

// startInvitationAttemptCleanup runs the cleanup in the background, a cycle at
// startup and then one every interval, and returns the function that stops it
// and waits for it to finish.
func startInvitationAttemptCleanup(ctx context.Context, cleaner invitationAttemptCleaner) func() {
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runInvitationAttemptCleanup(workerCtx, cleaner, invitationAttemptCleanupInterval)
	}()
	return func() {
		cancel()
		<-done
	}
}

func runInvitationAttemptCleanup(ctx context.Context, cleaner invitationAttemptCleaner, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := runInvitationAttemptCleanupCycle(ctx, cleaner); err != nil && ctx.Err() == nil {
			// The error can carry account identifiers; log only the outcome.
			slog.Warn("group invitation attempt cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// runInvitationAttemptCleanupCycle deletes in batches of 100, at most 10
// batches, and stops at the first batch with fewer rows than the batch size.
// Anything left is found by the next cycle.
func runInvitationAttemptCleanupCycle(ctx context.Context, cleaner invitationAttemptCleaner) error {
	for range invitationAttemptCleanupMaxBatches {
		deleted, err := cleaner.PurgeEndedInvitationAttemptWindows(ctx, time.Now().UTC(), invitationAttemptCleanupBatchSize)
		if err != nil {
			return err
		}
		if deleted < 0 || deleted > invitationAttemptCleanupBatchSize {
			return errors.New("invitation attempt cleanup returned an invalid batch count")
		}
		if deleted < invitationAttemptCleanupBatchSize {
			return nil
		}
	}
	return nil
}
