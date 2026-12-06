package groupsapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

const (
	groupsPath = "/groups"

	// groupNameInputLimit is the contract's maxLength for the raw name, which
	// allows padding that trimming removes before the 1-60 character rule.
	groupNameInputLimit = 200
	groupNameMessage    = "Enter a group name of 1 to 60 characters."
)

func registerCreateGroup(router *gin.Engine, auth accounts.Authorization, creator GroupCreator) {
	router.POST(groupsPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		name, valid := readGroupName(c)
		if !valid {
			return
		}
		group, err := creator.Create(c.Request.Context(), actor, name)
		if writeGroupError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("Location", groupsPath+"/"+group.ID)
		c.JSON(http.StatusCreated, groupDetails(group))
	})
}

// readGroupName decodes the request. The trimmed 1-60 character rule belongs
// to the operation; this only rejects a missing, mistyped or unknown field.
func readGroupName(c *gin.Context) (string, bool) {
	request, ok := httpapi.ReadRequestObject(c)
	if !ok {
		return "", false
	}
	request.RejectUnknown("name")
	name, _ := request.String("name", groupNameInputLimit, groupNameMessage)
	if request.WriteInvalidIfAny(c) {
		return "", false
	}
	return name, true
}

// writeGroupError maps an operation failure to its documented problem and
// reports whether it wrote a response.
func writeGroupError(c *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, groups.ErrAccessDenied):
		// Same wording as the shared authorization middleware, so every group
		// 403 reads the same whichever layer rejects the account.
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "You cannot access this resource.")
	case errors.Is(err, groups.ErrOrganizerRequired):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "organizer-required", "Only the group organizer can do this", "Ask the group organizer to make this change.")
	case errors.Is(err, groups.ErrGroupNotFound):
		// One fixed response for a missing group, a malformed identifier and a
		// group the requester does not belong to.
		httpapi.WriteProblemKind(c, http.StatusNotFound, "group-not-found", "Group not found", "This group does not exist or you are not a member.")
	case errors.Is(err, groups.ErrInvitationUnusable):
		// One fixed response for every link that cannot admit anyone, so none
		// of the cases can be told apart and no group detail leaks.
		httpapi.WriteProblemKind(c, http.StatusNotFound, "invitation-unusable", "This invitation link cannot be used", "Ask the group organizer for a new invitation link.")
	case errors.Is(err, groups.ErrRateLimited):
		// Retry-After is the time left in the account's attempt window.
		httpapi.WriteRetryAfter(c, err)
	case errors.Is(err, groups.ErrGroupFull):
		httpapi.WriteProblemKind(c, http.StatusConflict, "group-full", "This group is full", "A group can have at most 20 members.")
	case errors.Is(err, groups.ErrInvalidName):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{
			Pointer: "/name", Code: httpapi.FieldInvalid, Message: groupNameMessage,
		}})
	case errors.Is(err, groups.ErrInvalidBudget):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{
			Pointer: "/groupBudgetVnd", Code: httpapi.FieldInvalid, Message: budgetInvalidMessage,
		}})
	case errors.Is(err, groups.ErrInvalidCap):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{
			Pointer: "/personalCapVnd", Code: httpapi.FieldInvalid, Message: budgetInvalidMessage,
		}})
	case errors.Is(err, groups.ErrInvalidExpiry):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{
			Pointer: "/expiresInDays", Code: httpapi.FieldInvalid, Message: expiryInvalidMessage,
		}})
	default:
		slog.Error("groups request failed", "error", err)
		httpapi.WriteInternalError(c)
	}
	return true
}
