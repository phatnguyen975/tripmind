package planningapi

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const schedulesPath = "/schedules"

// ScheduleSaver saves a reviewed draft as a schedule.
type ScheduleSaver interface {
	Save(ctx context.Context, actor planning.Actor, request planning.SaveRequest) (planning.SaveOutcome, error)
}

// registerSaveSchedule registers POST /schedules. The signed-in account is the
// creator; nothing in the body can name another.
func registerSaveSchedule(router *gin.Engine, auth accounts.Authorization, saves ScheduleSaver) {
	router.POST(schedulesPath, requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		request := planning.SaveRequest{IdempotencyKey: c.GetHeader("Idempotency-Key"), Language: languageOf(c.GetHeader("Accept-Language"))}
		if raw, found := body.Raw("sessionId"); found {
			decodeString(raw, &request.SessionID)
		}
		if raw, found := body.Raw("inputRevision"); found {
			request.InputRevision, _ = decodeInteger(raw)
		}
		if raw, found := body.Raw("draftRevision"); found {
			request.DraftRevision, _ = decodeInteger(raw)
		}
		if raw, found := body.Raw("estimateDigest"); found {
			decodeString(raw, &request.EstimateDigest)
		}
		outcome, err := saves.Save(c.Request.Context(), actor, request)
		if writeSessionError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("Location", schedulesPath+"/"+outcome.Schedule.ID)
		c.JSON(http.StatusCreated, scheduleBody(outcome.Schedule))
	})
}
