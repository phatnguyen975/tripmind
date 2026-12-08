package planningapi

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func registerChangeInputs(router *gin.Engine, auth accounts.Authorization, sessions SessionReader) {
	router.PATCH(sessionsPath+"/:sessionId", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		change := decodeInputsChange(body)
		change.Language = languageOf(c.GetHeader("Accept-Language"))
		session, err := sessions.ChangeInputs(c.Request.Context(), actor, c.Param("sessionId"), change)
		if writeInputsError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, sessionBody(session))
	})
}

// decodeInputsChange reads the revision and the fields to change, and reports
// each part that cannot be read as an issue. It checks shapes only: every rule
// about values belongs to the operation, which reports its own issues after the
// checks of the session. A field that is left out stays unchanged.
func decodeInputsChange(body *httpapi.RequestObject) planning.InputsChange {
	if len(body.Issues()) > 0 {
		// The body is not an object, so no field can be read from it.
		return planning.InputsChange{Issues: issuesOf(body)}
	}
	var change planning.InputsChange
	fields := []string{"days", "startingPlaceId", "individualBudgetVnd", "participantIds"}
	body.RejectUnknown(append([]string{"inputRevision"}, fields...)...)
	unknown := len(body.Issues())

	if raw, found := body.Raw("inputRevision"); !found {
		body.AddIssue("/inputRevision", httpapi.FieldRequired, inputsMessageFor("/inputRevision", httpapi.FieldRequired))
	} else if revision, ok := decodeInteger(raw); ok && revision >= 1 {
		change.InputRevision = revision
	} else {
		body.AddIssue("/inputRevision", httpapi.FieldInvalid, inputsMessageFor("/inputRevision", httpapi.FieldInvalid))
	}
	change.Days, change.HasDays = decodeDayInputs(body)
	if raw, found := body.Raw("startingPlaceId"); found {
		change.HasStartPlace = true
		var place string
		if decodeString(raw, &place) {
			change.StartPlaceID = planning.PlaceID(place)
		} else {
			body.AddIssue("/startingPlaceId", httpapi.FieldInvalid, messageFor("/startingPlaceId"))
		}
	}
	if raw, found := body.Raw("individualBudgetVnd"); found {
		if budget, ok := decodeInteger(raw); ok {
			change.IndividualBudgetVnd = &budget
		} else {
			body.AddIssue("/individualBudgetVnd", httpapi.FieldInvalid, inputsMessageFor("/individualBudgetVnd", httpapi.FieldInvalid))
		}
	}
	if raw, found := body.Raw("participantIds"); found {
		change.HasParticipants = true
		change.ParticipantIDs = decodeParticipantIDs(body, raw)
	}

	// An object with the revision and nothing else is not a change. Unknown fields
	// are reported already.
	changes := false
	for _, name := range fields {
		if _, found := body.Raw(name); found {
			changes = true
		}
	}
	if !changes && unknown == 0 {
		body.AddIssue("", httpapi.FieldRequired, inputsMessageFor("", httpapi.FieldRequired))
	}
	change.Issues = issuesOf(body)
	return change
}

// decodeParticipantIDs reads the selected participants as canonical identifiers.
// An entry that cannot be read is reported and kept as an empty identifier, so
// the entries after it keep their position.
func decodeParticipantIDs(body *httpapi.RequestObject, raw []byte) []string {
	entries, ok := decodeList(raw)
	if !ok {
		body.AddIssue("/participantIds", httpapi.FieldInvalid, inputsMessageFor("/participantIds", httpapi.FieldInvalid))
		return nil
	}
	ids := make([]string, len(entries))
	for i, entry := range entries {
		var id string
		if decodeString(entry, &id) && uuidShape.MatchString(id) {
			ids[i] = strings.ToLower(id)
			continue
		}
		at := fmt.Sprintf("/participantIds/%d", i)
		body.AddIssue(at, httpapi.FieldInvalid, inputsMessageFor(at, httpapi.FieldInvalid))
	}
	return ids
}

var participantPointer = regexp.MustCompile(`^/participantIds/[0-9]+$`)

// inputsMessageFor is the displayable feedback of a rejected field of an inputs
// change. A field that every other operation rejects for another reason has its
// own wording here.
func inputsMessageFor(pointer, code string) string {
	switch {
	case pointer == "" && code == httpapi.FieldRequired:
		return "Send at least one field to change."
	case pointer == "/inputRevision":
		return "Send the input revision you are changing."
	case pointer == "/scope":
		return "Remove this field. The scope of a session cannot change."
	case pointer == "/groupId":
		return "Remove this field. The group of a session cannot change."
	case pointer == "/individualBudgetVnd":
		return "Enter a budget from 1,000 to 1,000,000,000 VND. A group trip has no individual budget."
	case pointer == "/participantIds":
		return "Send 1 to 20 different members of the group."
	case participantPointer.MatchString(pointer):
		return "This member cannot join the trip right now."
	}
	return messageFor(pointer)
}

// writeInputsError writes the response of a failed inputs change and reports
// whether it did. Its field feedback is that of inputsMessageFor.
func writeInputsError(c *gin.Context, err error) bool {
	var invalid *planning.InvalidInputError
	if !errors.As(err, &invalid) {
		return writeSessionError(c, err)
	}
	issues := make([]httpapi.RequestFieldIssue, len(invalid.Issues))
	for i, issue := range invalid.Issues {
		issues[i] = httpapi.RequestFieldIssue{Pointer: issue.Pointer, Code: issue.Code, Message: inputsMessageFor(issue.Pointer, issue.Code)}
	}
	httpapi.WriteInvalidInput(c, issues)
	return true
}
