package placesapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

const checkInsPath = "/places/:placeId/check-ins"

// PlaceCheckInRecorder records the actor's visit to a place of the active
// release.
type PlaceCheckInRecorder interface {
	CheckIn(ctx context.Context, actor places.Actor, placeID string) (places.CheckInResult, error)
}

type checkInBody struct {
	CheckedInAt string `json:"checkedInAt"`
	LocalDate   string `json:"localDate"`
}

type checkInResultBody struct {
	CheckIn    checkInBody `json:"checkIn"`
	NewVisit   bool        `json:"newVisit"`
	VisitCount int         `json:"visitCount"`
}

// registerCheckIn serves POST /places/{placeId}/check-ins: 201 when a visit is
// recorded, 200 with the unchanged visit when the day already has one. The
// request has no body, and none is read, so a client cannot set the time.
func registerCheckIn(router *gin.Engine, auth accounts.Authorization, recorder PlaceCheckInRecorder) {
	router.POST(checkInsPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := activityActor(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		result, err := recorder.CheckIn(c.Request.Context(), actor, c.Param("placeId"))
		if err != nil {
			writeActivityError(c, err)
			return
		}
		status := http.StatusOK
		if result.NewVisit {
			status = http.StatusCreated
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(status, checkInResultBody{
			CheckIn: checkInBody{
				CheckedInAt: result.Visit.CheckedInAt.UTC().Format(time.RFC3339Nano), LocalDate: result.Visit.LocalDate,
			},
			NewVisit: result.NewVisit, VisitCount: result.Visit.VisitCount,
		})
	})
}
