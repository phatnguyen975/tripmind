package groupsapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// limitsOnlyResponse is the contract's response to a cap change: the
// requester's limits and nothing else, never another member's cap.
type limitsOnlyResponse struct {
	Limits limitsResponse `json:"limits"`
}

func registerReplaceMyCap(router *gin.Engine, auth accounts.Authorization, replacer MyCapReplacer) {
	router.PUT(groupsPath+"/:groupId/my-cap", requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		capVnd, valid := readMyCap(c)
		if !valid {
			return
		}
		// The cap owner is the signed-in actor; the body can carry no member.
		limits, err := replacer.Replace(c.Request.Context(), actor, c.Param("groupId"), capVnd)
		if writeGroupError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, limitsOnlyResponse{Limits: limitsResponse{
			GroupBudgetVnd: limits.GroupBudgetVnd, MyCapVnd: limits.MyCapVnd, EffectiveCapVnd: limits.EffectiveCapVnd,
		}})
	})
}

// readMyCap decodes the request and reports whether the operation may run.
// personalCapVnd is required: a whole amount in the allowed range, or null to
// clear the cap, which is returned as a nil pointer. Any other field is
// rejected, so a request can never name another member.
func readMyCap(c *gin.Context) (*int64, bool) {
	request, ok := httpapi.ReadRequestObject(c)
	if !ok {
		return nil, false
	}
	request.RejectUnknown("personalCapVnd")
	var capVnd *int64
	raw, sent := request.Raw("personalCapVnd")
	switch {
	case !sent:
		// A body that is not an object already has its own issue.
		if !request.HasIssues() {
			request.AddIssue("/personalCapVnd", httpapi.FieldRequired, budgetInvalidMessage)
		}
	case string(raw) == "null":
	default:
		if vnd, valid := parseAmount(raw); valid {
			capVnd = &vnd
		} else {
			request.AddIssue("/personalCapVnd", httpapi.FieldInvalid, budgetInvalidMessage)
		}
	}
	if request.WriteInvalidIfAny(c) {
		return nil, false
	}
	return capVnd, true
}
