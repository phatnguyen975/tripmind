package groupsapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func registerGetTripParticipants(router *gin.Engine, auth accounts.Authorization, reader TripParticipantsReader) {
	router.GET(groupsPath+"/:groupId/trip-participants", requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		// The identifier goes to the operation as sent: a malformed one is
		// answered there exactly like a missing group.
		participants, err := reader.Read(c.Request.Context(), actor, c.Param("groupId"))
		if writeGroupError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, tripParticipants(participants))
	})
}
