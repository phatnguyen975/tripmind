package groupsapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const invitationAcceptancePath = "/group-invitations/acceptance"

// registerAcceptInvitation answers 201 with the group for a new member and 200
// with the same details for a current member. Both carry the group's Location;
// the token is read from the body only, by the same validation as preview.
func registerAcceptInvitation(router *gin.Engine, auth accounts.Authorization, joiner InvitationJoiner) {
	router.POST(invitationAcceptancePath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		token, valid := readInvitationToken(c)
		if !valid {
			return
		}
		joined, err := joiner.Join(c.Request.Context(), actor, token)
		if writeGroupError(c, err) {
			return
		}
		status := http.StatusOK
		if joined.Created {
			status = http.StatusCreated
		}
		c.Header("Cache-Control", "no-store")
		c.Header("Location", groupsPath+"/"+joined.Group.ID)
		c.JSON(status, groupDetails(joined.Group))
	})
}
