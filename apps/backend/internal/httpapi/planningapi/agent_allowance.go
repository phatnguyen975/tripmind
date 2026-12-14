package planningapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// AgentAllowanceGetter reads the daily Agent Mode allowance for a session.
type AgentAllowanceGetter interface {
	Get(ctx context.Context, actor planning.Actor, sessionID string) (planning.AgentAllowance, error)
}

type agentAllowanceBody struct {
	Scope          string `json:"scope"`
	Status         string `json:"status"`
	DailyLimit     int    `json:"dailyLimit"`
	Used           int    `json:"used"`
	Remaining      int    `json:"remaining"`
	AccountingDate string `json:"accountingDate"`
	ResetAt        string `json:"resetAt"`
}

func registerAgentAllowance(router *gin.Engine, auth accounts.Authorization, getter AgentAllowanceGetter) {
	router.GET(sessionsPath+"/:sessionId/agent-allowance", requireActiveMember(auth), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		allowance, err := getter.Get(c.Request.Context(), actor, c.Param("sessionId"))
		if writeSessionError(c, err) {
			return
		}
		c.JSON(http.StatusOK, agentAllowanceBody{
			Scope:          string(allowance.Scope),
			Status:         string(allowance.Status),
			DailyLimit:     allowance.DailyLimit,
			Used:           allowance.Used,
			Remaining:      allowance.Remaining,
			AccountingDate: allowance.AccountingDate,
			ResetAt:        allowance.ResetAt.Format(time.RFC3339),
		})
	})
}
