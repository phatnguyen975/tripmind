package planningapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// registerAgentStream serves a run's saved progress as server-sent events. The
// middleware rejects an unauthenticated or ineligible request, and the follower
// checks access again before every event and heartbeat.
func registerAgentStream(router *gin.Engine, auth accounts.Authorization, follower planning.AgentProgressFollower) {
	router.GET(sessionsPath+"/:sessionId/agent-runs/:runId/events", requireActiveMember(auth), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		token := bearerToken(c)
		follow := follower
		follow.Access = func(ctx context.Context, now time.Time) (planning.Actor, error) {
			authority, err := auth.Authenticate(ctx, token, now)
			if err != nil {
				return planning.Actor{}, err
			}
			return planning.Actor{AccountID: authority.AccountID, Role: authority.Role, Status: authority.Status}, nil
		}

		language := languageOf(c.GetHeader("Accept-Language"))
		started := false
		err := follow.Follow(c.Request.Context(), c.Param("sessionId"), c.Param("runId"), func(event planning.AgentFollowEvent) error {
			message, err := agentStreamMessage(event, language)
			if err != nil {
				return err
			}
			if !started {
				c.Header("Content-Type", "text/event-stream")
				c.Status(http.StatusOK)
				started = true
			}
			if _, err := c.Writer.Write(message); err != nil {
				return err
			}
			c.Writer.Flush()
			return nil
		})
		switch {
		case err == nil || c.Request.Context().Err() != nil:
			// The stream ended as intended, or the client left.
		case !started:
			writeAgentStreamError(c, err)
		case !agentStreamAccessLost(err):
			// Events are already sent, so closing is the only answer.
			slog.Warn("agent progress stream failed", "error", err)
		}
	})
}

// bearerToken reads the token the middleware authenticated, which the stream
// keeps so that it can authenticate it again.
func bearerToken(c *gin.Context) string {
	scheme, raw, found := strings.Cut(c.GetHeader("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return raw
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
