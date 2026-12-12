package executor

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// StartPlanning starts the worker pool and returns its wake and shutdown functions.
func StartPlanning(ctx context.Context, limit int, lease, poll time.Duration,
	run func(context.Context, int, time.Duration) (bool, error),
) (wake, stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	signals := make([]chan struct{}, limit)
	for i := range signals {
		signal := make(chan struct{}, 1)
		signals[i] = signal
		workers.Go(func() {
			ticker := time.NewTicker(poll)
			defer ticker.Stop()
			for ctx.Err() == nil {
				found, err := run(ctx, limit, lease)
				if err == nil && found {
					continue
				}
				if err != nil && ctx.Err() == nil &&
					!errors.Is(err, planning.ErrAgentClaimStale) && !errors.Is(err, planning.ErrAgentStageInterrupted) {
					slog.WarnContext(ctx, "Agent executor scan failed")
				}
				select {
				case <-ctx.Done():
					return
				case <-signal:
				case <-ticker.C:
				}
			}
		})
	}
	return func() {
			for _, signal := range signals {
				select {
				case signal <- struct{}{}:
				default:
				}
			}
		}, func() {
			cancel()
			workers.Wait()
		}
}
