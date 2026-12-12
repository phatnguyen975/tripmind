package planningapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func registerStartSession(router *gin.Engine, auth accounts.Authorization, starter SessionStarter) {
	router.POST(sessionsPath, requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		request := decodeStart(body)
		request.Language = languageOf(c.GetHeader("Accept-Language"))
		started, err := starter.Start(c.Request.Context(), actor, request)
		if writeStartError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("Location", sessionsPath+"/"+started.ID)
		c.JSON(http.StatusCreated, sessionBody(started))
	})
}

// decodeStart reads the fields of a start request and reports what cannot be
// decoded as field issues. It checks shapes only: every rule about values
// belongs to the operation, which also decides the order of the checks.
func decodeStart(body *httpapi.RequestObject) planning.StartRequest {
	var request planning.StartRequest
	body.RejectUnknown("mode", "scope", "groupId", "days", "startingPlaceId", "individualBudgetVnd")

	if raw, found := body.Raw("mode"); found {
		if !decodeString(raw, &request.Mode) || request.Mode == "" {
			body.AddIssue("/mode", httpapi.FieldInvalid, messageFor("/mode"))
		}
	}

	if raw, found := body.Raw("scope"); !found {
		body.AddIssue("/scope", httpapi.FieldRequired, messageFor("/scope"))
	} else if !decodeString(raw, &request.Scope) {
		body.AddIssue("/scope", httpapi.FieldInvalid, messageFor("/scope"))
	}
	if raw, found := body.Raw("groupId"); found {
		var groupID string
		if decodeString(raw, &groupID) {
			request.GroupID = &groupID
		} else {
			body.AddIssue("/groupId", httpapi.FieldInvalid, messageFor("/groupId"))
		}
	}
	if days, present := decodeDayInputs(body); present {
		request.Days = days
	} else {
		body.AddIssue("/days", httpapi.FieldRequired, messageFor("/days"))
	}
	if raw, found := body.Raw("startingPlaceId"); !found {
		body.AddIssue("/startingPlaceId", httpapi.FieldRequired, messageFor("/startingPlaceId"))
	} else {
		var place string
		if decodeString(raw, &place) {
			request.StartPlaceID = planning.PlaceID(place)
		} else {
			body.AddIssue("/startingPlaceId", httpapi.FieldInvalid, messageFor("/startingPlaceId"))
		}
	}
	if raw, found := body.Raw("individualBudgetVnd"); found {
		if budget, ok := decodeInteger(raw); ok {
			request.IndividualBudgetVnd = &budget
		} else {
			body.AddIssue("/individualBudgetVnd", httpapi.FieldInvalid, messageFor("/individualBudgetVnd"))
		}
	}

	for _, issue := range body.Issues() {
		request.Issues = append(request.Issues, planning.FieldIssue{Pointer: issue.Pointer, Code: issue.Code})
	}
	return request
}

// decodeDayInputs reads the trip days and reports whether the body has them. A
// part of a day that cannot be decoded stays nil and is reported, and days that
// are not a list are reported and come back empty.
func decodeDayInputs(body *httpapi.RequestObject) ([]planning.DayInput, bool) {
	raw, found := body.Raw("days")
	if !found {
		return nil, false
	}
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil || entries == nil {
		body.AddIssue("/days", httpapi.FieldInvalid, messageFor("/days"))
		return nil, true
	}
	days := make([]planning.DayInput, len(entries))
	for i, entry := range entries {
		at := fmt.Sprintf("/days/%d", i)
		var fields map[string]json.RawMessage
		if json.Unmarshal(entry, &fields) != nil || fields == nil {
			body.AddIssue(at, httpapi.FieldInvalid, messageFor(at))
			continue
		}
		for name := range fields {
			switch name {
			case "date", "opensAtMinute", "closesAtMinute":
			default:
				body.AddIssue(at+"/"+name, httpapi.FieldInvalid, "Remove this unsupported field.")
			}
		}
		day := &days[i]
		if value, ok := fields["date"]; !ok {
			body.AddIssue(at+"/date", httpapi.FieldRequired, messageFor(at+"/date"))
		} else if date, ok := decodeDate(value); ok {
			day.Date = &date
		} else {
			body.AddIssue(at+"/date", httpapi.FieldInvalid, messageFor(at+"/date"))
		}
		day.OpensAtMinute = decodeMinute(body, fields, at, "opensAtMinute")
		day.ClosesAtMinute = decodeMinute(body, fields, at, "closesAtMinute")
	}
	return days, true
}

func decodeMinute(body *httpapi.RequestObject, fields map[string]json.RawMessage, at, name string) *int {
	value, ok := fields[name]
	if !ok {
		body.AddIssue(at+"/"+name, httpapi.FieldRequired, messageFor(at+"/"+name))
		return nil
	}
	minute, ok := decodeInteger(value)
	if !ok || minute < math.MinInt32 || minute > math.MaxInt32 {
		body.AddIssue(at+"/"+name, httpapi.FieldInvalid, messageFor(at+"/"+name))
		return nil
	}
	out := int(minute)
	return &out
}

func decodeString(raw json.RawMessage, out *string) bool {
	return json.Unmarshal(raw, out) == nil && string(raw) != "null"
}

// decodeInteger reads a JSON number with no fractional part, such as 480 or
// 480.0. A string, null or a fraction is rejected.
func decodeInteger(raw json.RawMessage) (int64, bool) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return 0, false
	}
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	if whole, err := number.Int64(); err == nil {
		return whole, true
	}
	fraction, err := strconv.ParseFloat(number.String(), 64)
	if err != nil || fraction != math.Trunc(fraction) || math.Abs(fraction) > 1<<53 {
		return 0, false
	}
	return int64(fraction), true
}

func decodeDate(raw json.RawMessage) (planning.LocalDate, bool) {
	var text string
	if !decodeString(raw, &text) {
		return planning.LocalDate{}, false
	}
	date, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return planning.LocalDate{}, false
	}
	return planning.NewLocalDate(date.Year(), date.Month(), date.Day()), true
}

// writeStartError writes the response of a failed start and reports whether
// it did.
func writeStartError(c *gin.Context, err error) bool {
	var invalid *planning.InvalidInputError
	switch {
	case err == nil:
		return false
	case errors.Is(err, planning.ErrReleaseUnavailable):
		writeUnavailable(c)
	case errors.As(err, &invalid):
		issues := make([]httpapi.RequestFieldIssue, len(invalid.Issues))
		for i, issue := range invalid.Issues {
			issues[i] = httpapi.RequestFieldIssue{Pointer: issue.Pointer, Code: issue.Code, Message: messageFor(issue.Pointer)}
		}
		httpapi.WriteInvalidInput(c, issues)
	case errors.Is(err, planning.ErrGroupNotFound):
		// One fixed response for a missing group and a group the requester
		// does not belong to, the same as the group routes give.
		httpapi.WriteProblemKind(c, http.StatusNotFound, "group-not-found", "Group not found", "This group does not exist or you are not a member.")
	case errors.Is(err, planning.ErrGroupBudgetRequired):
		httpapi.WriteProblemKind(c, http.StatusConflict, "group-budget-required", "The group needs a budget first",
			"Ask the group organizer to set a group budget before planning.")
	case errors.Is(err, planning.ErrOpenSessionLimit):
		httpapi.WriteProblemKind(c, http.StatusConflict, "open-session-limit", "Too many open plans",
			fmt.Sprintf("You have %d open plans. Save or cancel one to start another.", planning.OpenSessionLimit))
	case errors.Is(err, planning.ErrAccessDenied):
		// Same wording as the shared authorization middleware.
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "You cannot access this resource.")
	default:
		slog.Error("planning session start failed", "error", err)
		httpapi.WriteInternalError(c)
	}
	return true
}

// writeUnavailable answers a planning write while no checked release is
// active.
func writeUnavailable(c *gin.Context) {
	httpapi.WriteProblemKind(c, http.StatusServiceUnavailable, "places-unavailable", "Places are temporarily unavailable", "Try again later.")
}
