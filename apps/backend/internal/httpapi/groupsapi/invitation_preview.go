package groupsapi

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

const (
	invitationPreviewPath = "/group-invitations/preview"
	tokenInvalidMessage   = "Open the invitation link again."
)

// previewResponse is the contract's preview response: the group name and
// member count, nothing else.
type previewResponse struct {
	GroupName   string `json:"groupName"`
	MemberCount int    `json:"memberCount"`
}

func registerPreviewInvitation(router *gin.Engine, auth accounts.Authorization, previewer InvitationPreviewer) {
	router.POST(invitationPreviewPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		token, valid := readInvitationToken(c)
		if !valid {
			return
		}
		preview, err := previewer.Preview(c.Request.Context(), actor, token)
		if writeGroupError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, previewResponse{GroupName: preview.GroupName, MemberCount: preview.MemberCount})
	})
}

// readInvitationToken decodes the request body and reports whether the
// operation may run. The token is read only from the JSON body, never from the
// URL, and must be a string of the published shape: a missing token is
// required, and anything else wrong with it, or with the body's fields, is
// invalid. This runs before any lookup, so a malformed token is a 422 and never
// reaches the resolver's single unusable answer.
func readInvitationToken(c *gin.Context) (string, bool) {
	request, ok := httpapi.ReadRequestObject(c)
	if !ok {
		return "", false
	}
	request.RejectUnknown("token")
	var token string
	raw, sent := request.Raw("token")
	switch {
	case !sent:
		// A body that is not an object already has its own issue.
		if !request.HasIssues() {
			request.AddIssue("/token", httpapi.FieldRequired, tokenInvalidMessage)
		}
	case json.Unmarshal(raw, &token) != nil || !groups.ValidInvitationToken(token):
		request.AddIssue("/token", httpapi.FieldInvalid, tokenInvalidMessage)
	}
	if request.WriteInvalidIfAny(c) {
		return "", false
	}
	return token, true
}
