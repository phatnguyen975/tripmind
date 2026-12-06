package bootstrap

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type invitationCleanerFunc func(context.Context, time.Time, int) (int, error)

func (f invitationCleanerFunc) PurgeEndedInvitationAttemptWindows(ctx context.Context, now time.Time, batchSize int) (int, error) {
	return f(ctx, now, batchSize)
}

// TestInvitationAttemptCleanupCycleDrainsEndedWindows covers T04.5-AC-02.
func TestInvitationAttemptCleanupCycleDrainsEndedWindows(t *testing.T) {
	for _, test := range []struct {
		total, wantCalls, wantLeft int
	}{
		{0, 1, 0},
		{99, 1, 0},
		{100, 2, 0},
		{250, 3, 0},
		{1000, 10, 0},
		{1500, 10, 500},
	} {
		var calls int
		remaining := test.total
		cleaner := invitationCleanerFunc(func(_ context.Context, _ time.Time, batch int) (int, error) {
			calls++
			if batch != 100 {
				t.Fatalf("batch size = %d, want 100", batch)
			}
			deleted := min(remaining, batch)
			remaining -= deleted
			return deleted, nil
		})
		if err := runInvitationAttemptCleanupCycle(context.Background(), cleaner); err != nil {
			t.Fatalf("%d windows: %v", test.total, err)
		}
		if calls != test.wantCalls || remaining != test.wantLeft {
			t.Errorf("%d windows: %d batches, %d left; want %d batches, %d left", test.total, calls, remaining, test.wantCalls, test.wantLeft)
		}
	}
}

// TestInvitationAttemptCleanupCycleRejectsAnInvalidCount covers T04.5-AC-02.
func TestInvitationAttemptCleanupCycleRejectsAnInvalidCount(t *testing.T) {
	for _, count := range []int{-1, 101, 1 << 30} {
		var calls int
		cleaner := invitationCleanerFunc(func(context.Context, time.Time, int) (int, error) {
			calls++
			return count, nil
		})
		if err := runInvitationAttemptCleanupCycle(context.Background(), cleaner); err == nil || calls != 1 {
			t.Errorf("count %d: err = %v after %d batches, want an error after the first", count, err, calls)
		}
	}
	failure := errors.New("delete failed")
	if err := runInvitationAttemptCleanupCycle(context.Background(), invitationCleanerFunc(func(context.Context, time.Time, int) (int, error) {
		return 0, failure
	})); !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the cleaner's failure", err)
	}
}

// logBuffer is a slog destination safe for the worker goroutine.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// TestInvitationAttemptCleanupLogsOnlyTheOutcomeAndRetries covers T04.5-AC-02.
func TestInvitationAttemptCleanupLogsOnlyTheOutcomeAndRetries(t *testing.T) {
	logs := &logBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	var calls atomic.Int32
	called := make(chan struct{}, 4)
	cleaner := invitationCleanerFunc(func(context.Context, time.Time, int) (int, error) {
		call := calls.Add(1)
		called <- struct{}{}
		if call == 1 {
			return 0, errors.New("cannot delete windows of account 00000000-0000-0000-0000-0000000000d2")
		}
		return 0, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runInvitationAttemptCleanup(ctx, cleaner, 10*time.Millisecond)
	}()
	for range 2 {
		select {
		case <-called:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("the worker did not run its immediate and retry cycles")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the worker did not stop after cancellation")
	}
	logged := logs.String()
	if !strings.Contains(logged, "group invitation attempt cleanup failed") {
		t.Fatalf("the failure was not logged: %q", logged)
	}
	if strings.Contains(logged, "00000000-0000-0000-0000-0000000000d2") || strings.Contains(logged, "account") {
		t.Fatalf("the failure log names an account: %q", logged)
	}
}

// TestStartInvitationAttemptCleanupStopsCleanly covers T04.5-AC-03.
func TestStartInvitationAttemptCleanupStopsCleanly(t *testing.T) {
	started := make(chan struct{}, 1)
	cleaner := invitationCleanerFunc(func(context.Context, time.Time, int) (int, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		return 0, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	stop := startInvitationAttemptCleanup(ctx, cleaner)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("the worker did not run a cycle at startup")
	}
	cancel()
	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("the stop function did not return after the context was cancelled")
	}
}
