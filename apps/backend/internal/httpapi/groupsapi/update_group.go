package groupsapi

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

const (
	budgetInvalidMessage = "Enter a whole amount from 1,000 to 1,000,000,000 VND."
	budgetClearMessage   = "A group budget cannot be removed. Enter a new amount instead."
)

func registerUpdateGroup(router *gin.Engine, auth accounts.Authorization, updater GroupUpdater) {
	router.PATCH(groupsPath+"/:groupId", requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		updates, valid := readGroupUpdate(c)
		if !valid {
			return
		}
		group, err := updater.Update(c.Request.Context(), actor, c.Param("groupId"), updates)
		if writeGroupError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, groupDetails(group))
	})
}

// readGroupUpdate decodes the request and reports whether the operation may
// run. Every sent field is validated before the operation is called, so a
// request with several bad fields lists all of them and changes nothing. The
// name is passed as sent for the operation to trim; the budget must be a JSON
// integer in the allowed range, and null is rejected because a budget cannot
// be cleared.
func readGroupUpdate(c *gin.Context) (groups.GroupUpdates, bool) {
	request, ok := httpapi.ReadRequestObject(c)
	if !ok {
		return groups.GroupUpdates{}, false
	}
	request.RejectUnknown("name", "groupBudgetVnd")
	var updates groups.GroupUpdates
	if _, sent := request.Raw("name"); sent {
		if name, ok := request.String("name", groupNameInputLimit, groupNameMessage); ok {
			if _, valid := groups.NormalizeName(name); valid {
				updates.Name = &name
			} else {
				request.AddIssue("/name", httpapi.FieldInvalid, groupNameMessage)
			}
		}
	}
	if raw, sent := request.Raw("groupBudgetVnd"); sent {
		if vnd, message := parseBudget(raw); message == "" {
			updates.BudgetVnd = &vnd
		} else {
			request.AddIssue("/groupBudgetVnd", httpapi.FieldInvalid, message)
		}
	}
	if updates.Name == nil && updates.BudgetVnd == nil && !request.HasIssues() {
		request.AddIssue("", httpapi.FieldRequired, "Send at least one field to change.")
	}
	if request.WriteInvalidIfAny(c) {
		return groups.GroupUpdates{}, false
	}
	return updates, true
}

// wholeNumber is a JSON number with no fraction or exponent.
var wholeNumber = regexp.MustCompile(`^-?[0-9]+$`)

// parseAmount reads a VND amount from its raw JSON value. It reports false
// unless the value is a whole number in the allowed range; null is not an
// amount, so callers that accept it check for it first.
func parseAmount(raw json.RawMessage) (int64, bool) {
	text := string(raw)
	if !wholeNumber.MatchString(text) {
		return 0, false
	}
	vnd, err := strconv.ParseInt(text, 10, 64)
	if err != nil || !groups.ValidBudget(vnd) {
		return 0, false
	}
	return vnd, true
}

// parseBudget reads a budget from its raw JSON value. It returns the problem
// message for the field when the value is not an allowed amount.
func parseBudget(raw json.RawMessage) (int64, string) {
	if string(raw) == "null" {
		return 0, budgetClearMessage
	}
	if vnd, ok := parseAmount(raw); ok {
		return vnd, ""
	}
	return 0, budgetInvalidMessage
}
