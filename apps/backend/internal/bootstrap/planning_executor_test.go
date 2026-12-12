package bootstrap

import (
	"context"
	"testing"
	"time"
)

func TestPlanningExecutorStartsTwoWorkersAndJoinsOnShutdown(t *testing.T) {
	entered := make(chan int, 2)
	exited := make(chan struct{}, 2)
	wake, stop := startPlanningExecutor(t.Context(), 2, time.Minute, time.Hour,
		func(ctx context.Context, limit int, _ time.Duration) (bool, error) {
			entered <- limit
			<-ctx.Done()
			exited <- struct{}{}
			return false, ctx.Err()
		})
	defer stop()
	for range 2 {
		select {
		case got := <-entered:
			if got != 2 {
				t.Fatalf("claim limit = %d", got)
			}
		case <-time.After(time.Second):
			t.Fatal("startup did not start both workers")
		}
	}
	for range 100 {
		wake()
	}
	stop()
	if len(exited) != 2 {
		t.Fatal("shutdown returned before workers exited")
	}
}

func TestPlanningExecutorWakesAndPolls(t *testing.T) {
	for _, useWake := range []bool{true, false} {
		poll := 15 * time.Millisecond
		if useWake {
			poll = time.Hour
		}
		calls := make(chan int, 10)
		wake, stop := startPlanningExecutor(t.Context(), 1, time.Minute, poll,
			func(_ context.Context, limit int, _ time.Duration) (bool, error) {
				select {
				case calls <- limit:
				default:
				}
				return false, nil
			})
		defer stop()
		for i := range 2 {
			if i == 1 && useWake {
				wake()
			}
			select {
			case got := <-calls:
				if got != 1 {
					t.Fatalf("override = %d", got)
				}
			case <-time.After(time.Second):
				t.Fatalf("missing scan %d with wake=%t", i, useWake)
			}
		}
		stop()
	}
}
