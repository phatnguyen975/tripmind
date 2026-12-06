package groupsapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func registerGetGroup(router *gin.Engine, auth accounts.Authorization, viewer GroupViewer) {
	router.GET(groupsPath+"/:groupId", requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		// The identifier goes to the operation as sent: a malformed one is
		// answered there exactly like a missing group.
		group, err := viewer.View(c.Request.Context(), actor, c.Param("groupId"))
		if writeGroupError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, groupDetails(group))
	})
}
