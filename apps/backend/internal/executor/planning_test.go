package executor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestPlanningExecutorStartsTwoWorkersAndJoinsOnShutdown(t *testing.T) {
	entered := make(chan int, 2)
	exited := make(chan struct{}, 2)
	wake, stop := StartPlanning(t.Context(), 2, time.Minute, time.Hour,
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
		wake, stop := StartPlanning(t.Context(), 1, time.Minute, poll,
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

// FEAT-006-T03 review CMP-02: a failed tool can be diagnosed from the log. No
// other error text is logged, because it can quote private data.
func TestPlanningExecutorLogsOnlyTheSafeCauseOfAFailedScan(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want []string
	}{
		"a failed tool": {fmt.Errorf("run the stage for PRIVATE-TEXT: %w", &planning.AgentToolError{
			RunID: "run-7", Tool: "get_menu", Cause: planning.AgentToolInvalidResult,
			Violations: []planning.AgentSchemaViolation{{Path: "/menus/0", Rule: "required"}},
		}), []string{`"run_id":"run-7"`, `"tool":"get_menu"`, `"cause":"invalidResult"`, `/menus/0 required`}},
		"another failure": {errors.New("PRIVATE-TEXT"), nil},
	} {
		t.Run(name, func(t *testing.T) {
			logs := &lockedBuffer{}
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
			defer slog.SetDefault(previous)
			_, stop := StartPlanning(t.Context(), 1, time.Minute, time.Hour,
				func(context.Context, int, time.Duration) (bool, error) { return false, tc.err })
			defer stop()
			for deadline := time.Now().Add(time.Second); logs.String() == "" && time.Now().Before(deadline); {
				time.Sleep(time.Millisecond)
			}
			got := logs.String()
			if !strings.Contains(got, "Agent executor scan failed") || strings.Contains(got, "PRIVATE-TEXT") {
				t.Errorf("log = %q", got)
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("log lacks %s: %s", want, got)
				}
			}
		})
	}
}

type lockedBuffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.String()
}
