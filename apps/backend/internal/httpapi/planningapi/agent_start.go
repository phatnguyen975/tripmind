package planningapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type AgentStarter interface {
	StartWithResult(context.Context, planning.Actor, planning.AgentStartRequest) (planning.AgentAdmissionResult, error)
}

func registerAgentStart(router *gin.Engine, auth accounts.Authorization, start AgentStarter, sessions SessionReader) {
	router.POST(sessionsPath+"/:sessionId/agent-runs", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		key := c.GetHeader("Idempotency-Key")
		if !idempotencyKeyShape.MatchString(key) {
			httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-idempotency-key", "A valid Idempotency-Key is required",
				"Send a key of 16–128 letters, digits, hyphens or underscores.")
			return
		}
		request := decodeAgentStart(body)
		if body.WriteInvalidIfAny(c) {
			return
		}
		request.SessionID, request.IdempotencyKey = c.Param("sessionId"), key
		language := languageOf(c.GetHeader("Accept-Language"))
		run, err := start.StartWithResult(c.Request.Context(), actor, request)
		if err != nil {
			writeAgentStartError(c, err, sessions, actor, request.SessionID, language)
			return
		}
		status := http.StatusAccepted
		if run.Replayed {
			status = http.StatusOK
		}
		c.Header("Location", sessionsPath+"/"+request.SessionID+"/agent-runs/"+run.RunID)
		c.JSON(status, agentSnapshotBody(run, language))
	})
}

func decodeAgentStart(body *httpapi.RequestObject) planning.AgentStartRequest {
	var request planning.AgentStartRequest
	body.RejectUnknown("inputRevision", "language")
	raw, found := body.Raw("inputRevision")
	if !found {
		body.AddIssue("/inputRevision", httpapi.FieldRequired, messageFor("/inputRevision"))
	} else if revision, ok := decodeInteger(raw); ok && revision > 0 {
		request.InputRevision = revision
	} else {
		body.AddIssue("/inputRevision", httpapi.FieldInvalid, messageFor("/inputRevision"))
	}
	if raw, found := body.Raw("language"); found {
		var language string
		if !decodeString(raw, &language) || (language != "vi" && language != "en") {
			body.AddIssue("/language", httpapi.FieldInvalid, "Choose vi or en.")
		} else {
			request.Language = planning.Language(language)
		}
	}
	return request
}

func writeAgentStartError(c *gin.Context, err error, sessions SessionReader, actor planning.Actor, sessionID string, language planning.Language) {
	switch {
	case errors.Is(err, planning.ErrGroupNotFound):
		writeSessionError(c, planning.ErrSessionNotFound)
	case errors.Is(err, planning.ErrRevisionStale):
		session, err := sessions.Get(c.Request.Context(), actor, sessionID, language)
		if errors.Is(err, planning.ErrGroupNotFound) {
			err = planning.ErrSessionNotFound
		}
		if writeSessionError(c, err) {
			return
		}
		httpapi.WriteProblem(c, http.StatusConflict, staleBody(&planning.StaleRevisionError{
			InputRevision: session.InputRevision, DraftRevision: session.DraftRevision, Itinerary: session.Itinerary,
		}))
	case errors.Is(err, planning.ErrAgentModeRequired):
		httpapi.WriteProblemKind(c, http.StatusConflict, "planning-mode-conflict", "Agent Mode required", "Open an Agent Mode session before starting a run.")
	case errors.Is(err, planning.ErrGroupBudgetRequired):
		httpapi.WriteProblemKind(c, http.StatusConflict, "group-budget-required", "Group budget required", "Set the group budget before starting a run.")
	case errors.Is(err, planning.ErrAgentStartKeyBound):
		httpapi.WriteProblemKind(c, http.StatusConflict, "idempotency-key-reused", "This start key was already used", "Send a new key for a different start.")
	case errors.Is(err, planning.ErrAgentTripInputs):
		httpapi.WriteProblemKind(c, http.StatusConflict, "agent-trip-inputs-invalid", "Trip inputs cannot be used for a new run",
			"Read the session and correct its dates, budget or selected participants.")
	case errors.Is(err, planning.ErrAgentQueueFull):
		httpapi.WriteProblemKind(c, http.StatusServiceUnavailable, "agent-queue-unavailable", "Agent planning is busy", "Keep your draft and retry the same start later.")
	default:
		var rejected *planning.DailyAllowanceRejectedError
		if errors.As(err, &rejected) {
			writeDailyAllowanceRejected(c, rejected)
			return
		}
		writeSessionError(c, err)
	}
}

func writeDailyAllowanceRejected(c *gin.Context, rejected *planning.DailyAllowanceRejectedError) {
	c.Header("Cache-Control", "no-store")
	problemType := "urn:tripmind:problem:agent-daily-allowance-exhausted"
	title := "Daily Agent Mode runs used up"
	detail := "Your " + string(rejected.Scope) + " Agent Mode runs for today are used up. Keep planning in Manual Mode or start a new run after midnight."
	if rejected.Disabled() {
		problemType = "urn:tripmind:problem:agent-daily-allowance-disabled"
		title = "Agent Mode starts are unavailable"
		detail = "New " + string(rejected.Scope) + " Agent Mode runs are currently unavailable. Keep planning in Manual Mode."
	} else {
		c.Header("Retry-After", strconv.Itoa(rejected.RetryAfterSeconds))
	}
	httpapi.WriteProblem(c, http.StatusTooManyRequests, map[string]any{
		"type":           problemType,
		"title":          title,
		"status":         http.StatusTooManyRequests,
		"detail":         detail,
		"scope":          string(rejected.Scope),
		"dailyLimit":     rejected.DailyLimit,
		"accountingDate": rejected.AccountingDate,
		"resetAt":        rejected.ResetAt.Format(time.RFC3339),
	})
}
