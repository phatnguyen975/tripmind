package planningapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func registerAgentResult(router *gin.Engine, auth accounts.Authorization, results planning.AgentResults) {
	router.GET(sessionsPath+"/:sessionId/agent-runs/:runId/result", requireActiveMember(auth), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		view, err := results.Get(c.Request.Context(), actor, c.Param("sessionId"), c.Param("runId"),
			languageOf(c.GetHeader("Accept-Language")))
		switch {
		case errors.Is(err, planning.ErrAgentRunNotFound):
			httpapi.WriteProblemKind(c, http.StatusNotFound, "agent-run-not-found", "Agent run not found", "The run does not belong to this session.")
			return
		case errors.Is(err, planning.ErrAgentResultUnavailable):
			httpapi.WriteProblemKind(c, http.StatusConflict, "agent-result-unavailable", "Agent result unavailable", "Read the current run status for the available action.")
			return
		}
		if writeSessionError(c, err) {
			return
		}
		c.JSON(http.StatusOK, agentResultBody(view))
	})
}

// agentResult is the contract's agent result. It has no estimate digest: the
// run result alone never authorizes a Save.
type agentResult struct {
	RunID                string                 `json:"runId"`
	ResultRevision       int64                  `json:"resultRevision"`
	InputRevision        int64                  `json:"inputRevision"`
	SelectionRevision    int64                  `json:"selectionRevision"`
	AppliedDraftRevision *int64                 `json:"appliedDraftRevision"`
	Release              releaseRef             `json:"release"`
	Itinerary            []itineraryDayResponse `json:"itinerary"`
	Validation           agentResultValidation  `json:"validation"`
}

type agentResultValidation struct {
	State      string               `json:"state"`
	Spending   *agentResultSpending `json:"spending"`
	Violations []violationResponse  `json:"violations"`
	Warnings   []warningResponse    `json:"warnings"`
}

type agentResultSpending struct {
	Participants []participantEstimateBody `json:"participants"`
	Stops        []stopCostsResponse       `json:"stops"`
	TotalVnd     int64                     `json:"totalVnd"`
}

func agentResultBody(view planning.AgentResultView) agentResult {
	body := agentResult{
		RunID: view.RunID, ResultRevision: view.ResultRevision, InputRevision: view.InputRevision,
		SelectionRevision: view.SelectionRevision, AppliedDraftRevision: view.AppliedDraftRevision,
		Release: releaseRef{Version: view.ReleaseVersion}, Itinerary: itineraryBody(view.Itinerary),
		Validation: agentResultValidation{
			State: view.Validation, Violations: violationBodies(view.Violations), Warnings: warningBodies(view.Warnings),
		},
	}
	if spending := view.Spending; spending != nil {
		body.Validation.Spending = &agentResultSpending{
			Participants: participantEstimateBodies(spending.Participants), Stops: stopCostBodies(spending.Stops),
			TotalVnd: int64(spending.TotalVnd),
		}
	}
	return body
}
