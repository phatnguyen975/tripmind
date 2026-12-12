package bootstrap

import (
	"context"
	"time"
)

type agentRunOne func(context.Context, int, time.Duration) (bool, error)

func startPlanningExecutor(ctx context.Context, limit int, lease, poll time.Duration, run agentRunOne) (wake, stop func()) {
	return func() {}, func() {}
}
