package planningapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func registerAgentAdoption(router *gin.Engine, auth accounts.Authorization, adoptions planning.AgentResultAdoptions) {
	router.POST(sessionsPath+"/:sessionId/agent-runs/:runId/result/adoption", requireActiveMember(auth), func(c *gin.Context) {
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
		body.RejectUnknown("inputRevision", "draftRevision", "resultRevision")
		request := planning.AgentResultAdoption{
			InputRevision:  decodeRequiredRevision(body, "inputRevision"),
			DraftRevision:  decodeRequiredRevision(body, "draftRevision"),
			ResultRevision: decodeRequiredRevision(body, "resultRevision"),
		}
		if body.WriteInvalidIfAny(c) {
			return
		}
		session, err := adoptions.Adopt(c.Request.Context(), actor, c.Param("sessionId"), c.Param("runId"),
			request, languageOf(c.GetHeader("Accept-Language")))
		switch {
		case errors.Is(err, planning.ErrAgentRunNotFound):
			httpapi.WriteProblemKind(c, http.StatusNotFound, "agent-run-not-found", "Agent run not found", "The run does not belong to this session.")
			return
		case errors.Is(err, planning.ErrAgentResultStale):
			httpapi.WriteProblemKind(c, http.StatusConflict, "agent-result-stale", "Itinerary result changed", "Review the latest available run result.")
			return
		case errors.Is(err, planning.ErrAgentResultNotEditable):
			httpapi.WriteProblemKind(c, http.StatusConflict, "agent-result-not-editable", "This result cannot become a draft", "Use an available checked result or edit the existing draft.")
			return
		}
		if writeSessionError(c, err) {
			return
		}
		c.JSON(http.StatusOK, sessionBody(session))
	})
}
