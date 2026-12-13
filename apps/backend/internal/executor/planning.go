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
					logScanFailure(ctx, err)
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

// logScanFailure records a failed scan. The text of an error can quote private
// data, so only a failed tool's own message, which holds none, is logged.
func logScanFailure(ctx context.Context, err error) {
	var failed *planning.AgentToolError
	if !errors.As(err, &failed) {
		slog.WarnContext(ctx, "Agent executor scan failed")
		return
	}
	slog.WarnContext(ctx, "Agent executor scan failed",
		"run_id", failed.RunID, "tool", failed.Tool, "cause", failed.Cause, "error", failed.Error())
}
