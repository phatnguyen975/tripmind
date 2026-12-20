package planningapi

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// readCounts records what the routes report.
type readCounts struct {
	mu                         sync.Mutex
	opened, closed, reconnects int
	refused, reads             map[string]int
}

func (c *readCounts) metrics() AgentReadMetrics {
	c.refused, c.reads = map[string]int{}, map[string]int{}
	count := func(n *int) func() {
		return func() { c.mu.Lock(); *n++; c.mu.Unlock() }
	}
	label := func(m map[string]int) func(string) {
		return func(v string) { c.mu.Lock(); m[v]++; c.mu.Unlock() }
	}
	return AgentReadMetrics{StreamOpened: count(&c.opened), StreamClosed: count(&c.closed),
		StreamReconnected: count(&c.reconnects), StreamRefused: label(c.refused), SnapshotRead: label(c.reads)}
}

func (c *readCounts) require(t *testing.T, opened, closed int, refused map[string]int) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.opened != opened || c.closed != closed || !maps.Equal(c.refused, refused) {
		t.Errorf("streams opened %d, closed %d, refused %v; want %d, %d, %v", c.opened, c.closed, c.refused, opened, closed, refused)
	}
}

// FEAT-013-T02.5-AC-1
func TestAgentStreamMetricsFollowOpenStreams(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shutdown, stop := context.WithCancel(context.Background())
		defer stop()
		counts := &readCounts{}
		r := newMeteredStreamRig(AgentStreamBounds{Shutdown: shutdown, Capacity: 2}, counts.metrics())
		token := r.token(t, linhID, time.Now())
		first, second := r.stream(t, token), r.stream(t, token)
		requireStream(t, first)
		requireStream(t, second)
		counts.require(t, 2, 0, map[string]int{})

		requireUnavailable(t, r.stream(t, token))
		counts.require(t, 2, 0, map[string]int{"capacity": 1})

		first.cancel()
		synctest.Wait()
		counts.require(t, 2, 1, map[string]int{"capacity": 1})

		stop()
		synctest.Wait()
		counts.require(t, 2, 2, map[string]int{"capacity": 1})

		requireUnavailable(t, r.stream(t, token))
		counts.require(t, 2, 2, map[string]int{"capacity": 1, "shutdown": 1})
	})
}

// FEAT-013-T02.5-AC-1: shutdown before the first event refuses the stream.
func TestAgentStreamMetricsCountShutdownBeforeTheFirstEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shutdown, stop := context.WithCancel(context.Background())
		defer stop()
		counts := &readCounts{}
		r := newMeteredStreamRig(AgentStreamBounds{Shutdown: shutdown}, counts.metrics())
		r.state.change(func(s *streamState) { s.duringRead = stop })

		requireUnavailable(t, r.stream(t, r.token(t, linhID, time.Now())))
		counts.require(t, 0, 0, map[string]int{"shutdown": 1})
	})
}

// FEAT-013-T02.5-AC-2
func TestAgentStreamMetricsCountAReconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		counts := &readCounts{}
		r := newMeteredStreamRig(AgentStreamBounds{}, counts.metrics())
		token := r.token(t, linhID, time.Now())
		first := r.stream(t, token)
		requireStream(t, first)
		first.cancel()
		synctest.Wait()
		if counts.reconnects != 0 {
			t.Fatalf("reconnects after the first open = %d, want 0", counts.reconnects)
		}
		requireStream(t, r.stream(t, token))
		if counts.reconnects != 1 {
			t.Fatalf("reconnects after the second open = %d, want 1", counts.reconnects)
		}
	})
}

// FEAT-013-T02.5-AC-2: the bound forgets the least recent run.
func TestRecentRunsForgetTheLeastRecentRun(t *testing.T) {
	runs := newRecentRuns(2)
	for i, step := range []struct {
		run  string
		seen bool
	}{
		{"a", false}, {"b", false}, {"a", true},
		// c exceeds the bound; b is now the least recent and is forgotten.
		{"c", false}, {"a", true}, {"b", false},
	} {
		if got := runs.seen(step.run); got != step.seen {
			t.Errorf("step %d: seen(%s) = %v, want %v", i, step.run, got, step.seen)
		}
	}
}

// FEAT-013-T02.5-AC-3
func TestAgentSnapshotReadsAreCountedByResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		counts := &readCounts{}
		r := newMeteredStreamRig(AgentStreamBounds{}, counts.metrics())
		token := r.token(t, linhID, time.Now())
		if read := r.open(t, http.MethodGet, runPath, token, ""); read.response.status != http.StatusOK {
			t.Fatalf("read status = %d", read.response.status)
		}
		otherRun := sessionsPath + "/" + sessionID + "/agent-runs/0b0e8c6a-2f4a-4c8e-9b13-125c7e9b1d2f"
		if read := r.open(t, http.MethodGet, otherRun, token, ""); read.response.status != http.StatusNotFound {
			t.Fatalf("other run status = %d", read.response.status)
		}
		if read := r.open(t, http.MethodGet, runPath, "", ""); read.response.status != http.StatusUnauthorized {
			t.Fatalf("anonymous read status = %d", read.response.status)
		}
		r.state.change(func(s *streamState) { s.runErr = errors.New("store unavailable") })
		if read := r.open(t, http.MethodGet, runPath, token, ""); read.response.status != http.StatusInternalServerError {
			t.Fatalf("failed read status = %d", read.response.status)
		}
		want := map[string]int{"ok": 1, "not_found": 1, "denied": 1, "error": 1}
		if !maps.Equal(counts.reads, want) {
			t.Fatalf("snapshot reads = %v, want %v", counts.reads, want)
		}
	})
}
