package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	passwordRecoveryCleanupInterval   = 15 * time.Minute
	passwordRecoveryCleanupBatchSize  = 100
	passwordRecoveryCleanupMaxBatches = 10
)

type passwordRecoveryChallengeCleaner interface {
	PurgeExpiredPasswordRecoveryChallenges(context.Context, time.Time, int) (int, error)
}

func startPasswordRecoveryCleanup(ctx context.Context, cleaner passwordRecoveryChallengeCleaner) func() {
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runPasswordRecoveryCleanup(workerCtx, cleaner, passwordRecoveryCleanupInterval)
	}()
	return func() {
		cancel()
		<-done
	}
}

func runPasswordRecoveryCleanup(ctx context.Context, cleaner passwordRecoveryChallengeCleaner, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := runPasswordRecoveryCleanupCycle(ctx, cleaner); err != nil && ctx.Err() == nil {
			// Provider-independent operation errors may include account details; log only the outcome.
			slog.Warn("password recovery challenge cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runPasswordRecoveryCleanupCycle(ctx context.Context, cleaner passwordRecoveryChallengeCleaner) error {
	for range passwordRecoveryCleanupMaxBatches {
		deleted, err := cleaner.PurgeExpiredPasswordRecoveryChallenges(ctx, time.Now().UTC(), passwordRecoveryCleanupBatchSize)
		if err != nil {
			return err
		}
		if deleted < 0 || deleted > passwordRecoveryCleanupBatchSize {
			return errors.New("password recovery cleanup returned an invalid batch count")
		}
		if deleted < passwordRecoveryCleanupBatchSize {
			return nil
		}
	}
	return nil
}
