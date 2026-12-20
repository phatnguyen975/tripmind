package planningapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	agentStreamCapacity     = 64
	agentStreamWriteTimeout = 10 * time.Second
	// agentStreamRetryAfter is the wait in seconds suggested to a refused
	// stream.
	agentStreamRetryAfter = "5"
)

// AgentStreamBounds limits the progress streams of one server.
type AgentStreamBounds struct {
	// Shutdown ends open streams, and refuses new ones, once it is cancelled;
	// nil never does.
	Shutdown context.Context
	// Capacity is the most streams open at once; zero means 64.
	Capacity int
	// WriteTimeout is the longest a write waits for the reader; zero means 10
	// seconds.
	WriteTimeout time.Duration
	// ReconnectMemory is how many recent runs are remembered to count
	// reconnects; zero means 1024.
	ReconnectMemory int
}

// registerAgentStream serves a run's saved progress as server-sent events. The
// middleware rejects an unauthenticated or ineligible request, and the follower
// checks access again before every event and heartbeat. A refused or broken
// stream leaves the snapshot read available.
func registerAgentStream(router *gin.Engine, auth accounts.Authorization, follower planning.AgentProgressFollower,
	bounds AgentStreamBounds, metrics AgentReadMetrics,
) {
	slots := make(chan struct{}, cmp.Or(bounds.Capacity, agentStreamCapacity))
	writeTimeout := cmp.Or(bounds.WriteTimeout, agentStreamWriteTimeout)
	shutdown := bounds.Shutdown
	if shutdown == nil {
		shutdown = context.Background()
	}
	recent := newRecentRuns(cmp.Or(bounds.ReconnectMemory, agentReconnectMemory))
	router.GET(sessionsPath+"/:sessionId/agent-runs/:runId/events", requireActiveMember(auth), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if shutdown.Err() != nil {
			metrics.refused("shutdown")
			writeAgentStreamUnavailable(c)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			metrics.refused("capacity")
			writeAgentStreamUnavailable(c)
			return
		}
		// The request context ends when the client leaves, but not when the
		// server stops.
		ctx, cancel := context.WithCancel(c.Request.Context())
		defer cancel()
		stopWatching := context.AfterFunc(shutdown, cancel)
		defer stopWatching()

		// The token the middleware authenticated, kept to authenticate it again.
		token := httpapi.BearerToken(c)
		follow := follower
		follow.Access = func(ctx context.Context, now time.Time) (planning.Actor, error) {
			authority, err := auth.Authenticate(ctx, token, now)
			if err != nil {
				return planning.Actor{}, err
			}
			return actorOf(authority), nil
		}

		language := languageOf(c.GetHeader("Accept-Language"))
		started := false
		// runID is the stored identifier of the run, known once it is streaming.
		var runID string
		defer func() {
			if started {
				metrics.closed()
			}
		}()
		err := follow.Follow(ctx, c.Param("sessionId"), c.Param("runId"), func(event planning.AgentFollowEvent) error {
			message, err := agentStreamMessage(event, language)
			if err != nil {
				return err
			}
			if !started {
				c.Header("Content-Type", "text/event-stream")
				c.Status(http.StatusOK)
				// The first event of a follower is always a snapshot.
				started, runID = true, event.Snapshot.RunID
				metrics.opened()
				if recent.seen(runID) {
					metrics.reconnect()
				}
			}
			return sendAgentStreamMessage(c.Writer, message, writeTimeout)
		})
		if started {
			// The server ends the response after the handler returns, under
			// the last deadline set, which may have passed while idle.
			_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(writeTimeout))
		}
		switch {
		case !started && shutdown.Err() != nil:
			metrics.refused("shutdown")
			writeAgentStreamUnavailable(c)
		case err == nil || ctx.Err() != nil:
			// The stream ended as intended, the client left or the server is
			// stopping.
		case !started:
			writeAgentStreamError(c, err)
		case !agentStreamAccessLost(err):
			// Events are already sent, so closing is the only answer.
			slog.Warn("agent progress stream failed", "run_id", runID, "error", err)
		}
	})
}

// sendAgentStreamMessage writes and flushes one message, giving the reader
// timeout to take it.
func sendAgentStreamMessage(w gin.ResponseWriter, message []byte, timeout time.Duration) error {
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	if _, err := w.Write(message); err != nil {
		return err
	}
	// Gin's own Flush drops the error, so flush the writer beneath it.
	var beneath http.ResponseWriter = w
	if wrapper, ok := beneath.(interface{ Unwrap() http.ResponseWriter }); ok {
		beneath = wrapper.Unwrap()
	}
	return http.NewResponseController(beneath).Flush()
}

func writeAgentStreamUnavailable(c *gin.Context) {
	c.Header("Retry-After", agentStreamRetryAfter)
	httpapi.WriteProblemKind(c, http.StatusServiceUnavailable, "agent-stream-unavailable",
		"Progress stream unavailable", "Read the latest run status and try streaming again later.")
}

// agentStreamMessage is one blank-line-terminated event or heartbeat comment.
func agentStreamMessage(event planning.AgentFollowEvent, language planning.Language) ([]byte, error) {
	if event.Snapshot == nil {
		return []byte(": heartbeat\n\n"), nil
	}
	// Marshalled JSON holds no line break, so it fits one data line.
	data, err := json.Marshal(agentSnapshotBody(*event.Snapshot, language))
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "id: %d\nevent: progress\ndata: %s\n\n", event.Snapshot.ProgressRevision, data), nil
}

// agentStreamAccessLost reports whether the error is a current access rule
// closing the stream, which is expected and not a failure.
func agentStreamAccessLost(err error) bool {
	return errors.Is(err, accounts.ErrInvalidAccessToken) || errors.Is(err, accounts.ErrAccessDenied) ||
		errors.Is(err, planning.ErrAccessDenied) || errors.Is(err, planning.ErrSessionNotFound) ||
		errors.Is(err, planning.ErrAgentRunNotFound)
}

// writeAgentStreamError answers a stream that ended before its first event.
func writeAgentStreamError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, accounts.ErrInvalidAccessToken):
		c.Header("WWW-Authenticate", "Bearer")
		httpapi.WriteProblemKind(c, http.StatusUnauthorized, "invalid-access-token", "Sign in again", "A valid access token is required.")
	case errors.Is(err, accounts.ErrAccessDenied):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "You cannot access this resource.")
	case errors.Is(err, planning.ErrAgentRunNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "agent-run-not-found", "Agent run not found", "The run does not belong to this session.")
	default:
		writeSessionError(c, err)
	}
}
