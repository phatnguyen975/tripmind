package planningapi

import (
	"container/list"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
)

// agentReconnectMemory is how many recent runs a process remembers by default.
const agentReconnectMemory = 1024

// AgentReadMetrics receives counts from the progress stream and the snapshot
// read. Run IDs never reach it. A nil function records nothing.
type AgentReadMetrics struct {
	// StreamOpened and StreamClosed bracket a stream that sent its first event.
	StreamOpened, StreamClosed func()
	// StreamRefused reports a refused stream: capacity or shutdown.
	StreamRefused func(reason string)
	// StreamReconnected reports a stream opened again for a run that already
	// had one in this process.
	StreamReconnected func()
	// SnapshotRead reports each snapshot read: ok, not_found, denied or error.
	SnapshotRead func(result string)
}

func (m AgentReadMetrics) opened()    { call(m.StreamOpened) }
func (m AgentReadMetrics) closed()    { call(m.StreamClosed) }
func (m AgentReadMetrics) reconnect() { call(m.StreamReconnected) }
func (m AgentReadMetrics) refused(reason string) {
	if m.StreamRefused != nil {
		m.StreamRefused(reason)
	}
}

func call(f func()) {
	if f != nil {
		f()
	}
}

// countSnapshotRead reports every snapshot read by its answer, including one
// that the authorization middleware rejects.
func countSnapshotRead(metrics AgentReadMetrics) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if metrics.SnapshotRead == nil {
			return
		}
		result := "error"
		switch c.Writer.Status() {
		case http.StatusOK:
			result = "ok"
		case http.StatusNotFound:
			result = "not_found"
		case http.StatusUnauthorized, http.StatusForbidden:
			result = "denied"
		}
		metrics.SnapshotRead(result)
	}
}

// recentRuns remembers the most recent run IDs that had a stream, up to a
// bound, and forgets the least recent one beyond it.
type recentRuns struct {
	mu    sync.Mutex
	bound int
	order *list.List
	runs  map[string]*list.Element
}

func newRecentRuns(bound int) *recentRuns {
	return &recentRuns{bound: max(bound, 1), order: list.New(), runs: map[string]*list.Element{}}
}

// seen records the run as the most recent and reports whether it was already
// remembered.
func (r *recentRuns) seen(runID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if element, ok := r.runs[runID]; ok {
		r.order.MoveToFront(element)
		return true
	}
	r.runs[runID] = r.order.PushFront(runID)
	if r.order.Len() > r.bound {
		oldest := r.order.Back()
		r.order.Remove(oldest)
		delete(r.runs, oldest.Value.(string))
	}
	return false
}
