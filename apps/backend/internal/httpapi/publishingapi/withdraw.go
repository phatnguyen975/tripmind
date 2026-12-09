package publishingapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// registerWithdrawMoment registers DELETE /moments/{postId}. The signed-in
// account is the author and the identifier comes only from the path. The
// contract documents no body and no query, so the handler reads neither: they
// can name no other author or moment, and nothing in them is rejected. Checks
// run in the contract order inside the operation, after access.
func registerWithdrawMoment(router *gin.Engine, auth accounts.Authorization, withdraw MomentWithdrawer) {
	router.DELETE(momentsPath+"/:postId", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		if writeMomentError(c, withdraw.Withdraw(c.Request.Context(), actor, c.Param("postId")), "withdraw moment failed") {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusNoContent)
	})
}
