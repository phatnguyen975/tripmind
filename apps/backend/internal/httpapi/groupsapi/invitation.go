package groupsapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

const (
	invitationPath       = groupsPath + "/:groupId/invitation"
	expiryInvalidMessage = "Choose 1, 7 or 30 days."
)

// invitationIssuedResponse is the contract's issue response, the only one that
// carries a usable token.
type invitationIssuedResponse struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
}

// invitationStatusResponse is the contract's status response. ExpiresAt is
// null, never omitted, while no link is live; it carries no token or digest.
type invitationStatusResponse struct {
	Live      bool    `json:"live"`
	ExpiresAt *string `json:"expiresAt"`
}

func registerIssueInvitation(router *gin.Engine, auth accounts.Authorization, issuer InvitationIssuer) {
	router.POST(invitationPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		expiresInDays, valid := readInvitationExpiry(c)
		if !valid {
			return
		}
		invitation, err := issuer.Issue(c.Request.Context(), actor, c.Param("groupId"), expiresInDays)
		if writeGroupError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, invitationIssuedResponse{
			Token: invitation.Token, ExpiresAt: formatInstant(invitation.ExpiresAt),
		})
	})
}

// readInvitationExpiry decodes the optional request and reports whether the
// operation may run. No body, or an object without expiresInDays, means the
// default expiry, returned as nil. A sent expiresInDays must be the JSON
// integer 1, 7 or 30; anything else, including a string, null, a fraction or
// an exponent form, is invalid, and so is any unknown field.
func readInvitationExpiry(c *gin.Context) (*int, bool) {
	request, ok := httpapi.ReadOptionalRequestObject(c)
	if !ok {
		return nil, false
	}
	request.RejectUnknown("expiresInDays")
	var days *int
	if raw, sent := request.Raw("expiresInDays"); sent {
		if value, valid := parseExpiryDays(string(raw)); valid {
			days = &value
		} else {
			request.AddIssue("/expiresInDays", httpapi.FieldInvalid, expiryInvalidMessage)
		}
	}
	if request.WriteInvalidIfAny(c) {
		return nil, false
	}
	return days, true
}

// parseExpiryDays reads a JSON number that is a whole 1, 7 or 30.
func parseExpiryDays(text string) (int, bool) {
	if !wholeNumber.MatchString(text) {
		return 0, false
	}
	days, err := strconv.Atoi(text)
	if err != nil || !groups.ValidInvitationDays(days) {
		return 0, false
	}
	return days, true
}

// formatInstant writes an instant the way the contract's date-time examples
// do: UTC, in whole seconds.
func formatInstant(at time.Time) string { return at.UTC().Format(time.RFC3339) }

func registerInvitationStatus(router *gin.Engine, auth accounts.Authorization, reader InvitationStatusReader) {
	router.GET(invitationPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		status, err := reader.Status(c.Request.Context(), actor, c.Param("groupId"))
		if writeGroupError(c, err) {
			return
		}
		response := invitationStatusResponse{Live: status.Live}
		if status.Live {
			expiresAt := formatInstant(status.ExpiresAt)
			response.ExpiresAt = &expiresAt
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, response)
	})
}

func registerRevokeInvitation(router *gin.Engine, auth accounts.Authorization, revoker InvitationRevoker) {
	router.DELETE(invitationPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		if writeGroupError(c, revoker.Revoke(c.Request.Context(), actor, c.Param("groupId"))) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusNoContent)
	})
}
