package planningapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func registerAgentConfirmation(router *gin.Engine, auth accounts.Authorization, confirmations planning.AgentConfirmations) {
	router.POST(sessionsPath+"/:sessionId/agent-runs/:runId/confirmation", requireActiveMember(auth), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		body.RejectUnknown("selectionRevision")
		revision := decodeSelectionRevision(body)
		if body.WriteInvalidIfAny(c) {
			return
		}
		run, err := confirmations.Confirm(c.Request.Context(), actor, c.Param("sessionId"), c.Param("runId"), revision)
		if err != nil {
			writeAgentConfirmationError(c, err)
			return
		}
		status := http.StatusOK
		if !run.Replayed {
			status = http.StatusAccepted
			c.Header("Location", sessionsPath+"/"+c.Param("sessionId")+"/agent-runs/"+run.RunID)
		}
		c.JSON(status, agentSnapshotBody(run, languageOf(c.GetHeader("Accept-Language"))))
	})
}

func writeAgentConfirmationError(c *gin.Context, err error) {
	conflict := func(problem, title, detail string) {
		httpapi.WriteProblemKind(c, http.StatusConflict, problem, title, detail)
	}
	switch {
	case errors.Is(err, planning.ErrAgentRunNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "agent-run-not-found", "Agent run not found", "The run does not belong to this session.")
	case errors.Is(err, planning.ErrAgentSelectionStale):
		conflict("agent-selection-stale", "Selection revision changed", "Read and review the current selection.")
	case errors.Is(err, planning.ErrAgentSelectionNotConfirmable):
		conflict("agent-selection-not-confirmable", "A complete selection is required", "Read the proposal and run status.")
	case errors.Is(err, planning.ErrAgentInputRevisionStale):
		conflict("agent-input-revision-stale", "Trip inputs have changed", "Start a new run for the changed inputs.")
	case errors.Is(err, planning.ErrAgentRunLimitReached):
		conflict("agent-run-limit-reached", "Run allowance exhausted", "Review the available result or edit the existing draft.")
	case errors.Is(err, planning.ErrAgentQueueFull):
		httpapi.WriteProblemKind(c, http.StatusServiceUnavailable, "agent-queue-unavailable", "Agent planning is busy", "Retry this confirmation when capacity returns.")
	default:
		writeSessionError(c, err)
	}
}
