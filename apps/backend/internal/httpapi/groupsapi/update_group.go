package groupsapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const budgetUnavailableMessage = "Group budgets cannot be changed yet."

func registerUpdateGroup(router *gin.Engine, auth accounts.Authorization, renamer GroupRenamer) {
	router.PATCH(groupsPath+"/:groupId", requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		name, valid := readGroupUpdate(c)
		if !valid {
			return
		}
		group, err := renamer.Rename(c.Request.Context(), actor, c.Param("groupId"), name)
		if writeGroupError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, groupDetails(group))
	})
}

// readGroupUpdate decodes the request and reports whether the operation may
// run. The trimmed 1-60 character rule belongs to the operation; this rejects
// a missing, mistyped or unknown field. The group budget is part of the
// contract but not yet supported, so sending it is rejected whole, never
// ignored.
func readGroupUpdate(c *gin.Context) (string, bool) {
	request, ok := httpapi.ReadRequestObject(c)
	if !ok {
		return "", false
	}
	request.RejectUnknown("name", "groupBudgetVnd")
	_, hasName := request.Raw("name")
	_, hasBudget := request.Raw("groupBudgetVnd")
	var name string
	if hasName {
		name, _ = request.String("name", groupNameInputLimit, groupNameMessage)
	}
	if hasBudget {
		request.AddIssue("/groupBudgetVnd", httpapi.FieldInvalid, budgetUnavailableMessage)
	}
	if !hasName && !hasBudget && !request.HasIssues() {
		request.AddIssue("", httpapi.FieldRequired, "Send at least one field to change.")
	}
	if request.WriteInvalidIfAny(c) {
		return "", false
	}
	return name, true
}
