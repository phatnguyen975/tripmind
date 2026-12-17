package planningapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	maxSharedEditDays       = 7
	maxSharedEditStops      = 12
	maxSharedEditSelections = 20
	maxSharedEditOptions    = 20
	maxSharedIdentifierLen  = 64
	maxReviewDigestLen      = 128
)

// SharedScheduleEvaluator evaluates proposed updates to saved group schedules.
type SharedScheduleEvaluator interface {
	EvaluateSharedEdit(ctx context.Context, actor planning.Actor, scheduleID string, request planning.SharedScheduleEditRequest, language planning.Language) (planning.SharedScheduleEvaluation, error)
}

// SharedScheduleUpdater atomically accepts reviewed updates to saved group schedules.
type SharedScheduleUpdater interface {
	UpdateSharedSchedule(ctx context.Context, actor planning.Actor, scheduleID string, request planning.SharedScheduleUpdateRequest) (planning.Schedule, error)
}

type sharedScheduleEvaluationResponse struct {
	Revision              int64                     `json:"revision"`
	EvaluatedAt           time.Time                 `json:"evaluatedAt"`
	Release               releaseResponse           `json:"release"`
	CurrentGroupBudgetVnd int64                     `json:"currentGroupBudgetVnd"`
	Participants          []participantEstimateBody `json:"participants"`
	Stops                 []stopCostsResponse       `json:"stops"`
	TotalVnd              int64                     `json:"totalVnd"`
	Violations            []violationResponse       `json:"violations"`
	Warnings              []warningResponse         `json:"warnings"`
	ReviewDigest          *string                   `json:"reviewDigest"`
}

func sharedEvaluationBody(eval planning.SharedScheduleEvaluation) sharedScheduleEvaluationResponse {
	return sharedScheduleEvaluationResponse{
		Revision:              eval.Revision,
		EvaluatedAt:           eval.Result.EvaluatedAt.UTC(),
		Release:               releaseResponse{Version: eval.Result.ReleaseVersion},
		CurrentGroupBudgetVnd: eval.CurrentGroupBudgetVnd,
		Participants:          participantEstimateBodies(eval.Result.Participants),
		Stops:                 stopCostBodies(eval.Result.Stops),
		TotalVnd:              int64(eval.Result.TotalVnd),
		Violations:            violationBodies(eval.Result.Violations),
		Warnings:              warningBodies(eval.Result.Warnings),
		ReviewDigest:          eval.ReviewDigest,
	}
}

func registerEvaluateSharedSchedule(router *gin.Engine, auth accounts.Authorization, evaluator SharedScheduleEvaluator) {
	router.POST(schedulesPath+"/:scheduleId/evaluation", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		request := decodeSharedScheduleEdit(body, false)
		if body.WriteInvalidIfAny(c) {
			return
		}
		eval, err := evaluator.EvaluateSharedEdit(
			c.Request.Context(), actor, c.Param("scheduleId"),
			request.SharedScheduleEditRequest, languageOf(c.GetHeader("Accept-Language")),
		)
		if writeSharedScheduleError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, sharedEvaluationBody(eval))
	})
}

func registerUpdateSharedSchedule(router *gin.Engine, auth accounts.Authorization, updater SharedScheduleUpdater) {
	router.PATCH(schedulesPath+"/:scheduleId", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		request := decodeSharedScheduleEdit(body, true)
		if body.WriteInvalidIfAny(c) {
			return
		}
		request.Language = languageOf(c.GetHeader("Accept-Language"))
		schedule, err := updater.UpdateSharedSchedule(c.Request.Context(), actor, c.Param("scheduleId"), request)
		if writeSharedScheduleError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, scheduleBody(schedule))
	})
}

func decodeSharedScheduleEdit(body *httpapi.RequestObject, requireDigest bool) planning.SharedScheduleUpdateRequest {
	var request planning.SharedScheduleUpdateRequest
	if body.HasIssues() {
		return request
	}
	if requireDigest {
		body.RejectUnknown("revision", "itinerary", "reviewDigest")
	} else {
		body.RejectUnknown("revision", "itinerary")
	}

	if raw, found := body.Raw("revision"); !found {
		body.AddIssue("/revision", httpapi.FieldRequired, "Send the saved revision you edited.")
	} else if rev, ok := decodeInteger(raw); ok && rev >= 1 {
		request.Revision = rev
	} else {
		body.AddIssue("/revision", httpapi.FieldInvalid, messageFor("/revision"))
	}

	if raw, found := body.Raw("itinerary"); !found {
		body.AddIssue("/itinerary", httpapi.FieldRequired, "Send the full proposed itinerary.")
	} else {
		request.Itinerary = decodeSharedItinerary(body, raw)
	}

	if requireDigest {
		if raw, found := body.Raw("reviewDigest"); !found {
			body.AddIssue("/reviewDigest", httpapi.FieldRequired, "Send the reviewDigest from the evaluation.")
		} else if digest := ""; decodeString(raw, &digest) && digest != "" && utf8.RuneCountInString(digest) <= maxReviewDigestLen {
			request.ReviewDigest = digest
		} else {
			body.AddIssue("/reviewDigest", httpapi.FieldInvalid, messageFor("/reviewDigest"))
		}
	}
	return request
}

func decodeSharedItinerary(body *httpapi.RequestObject, raw json.RawMessage) []planning.SharedScheduleDayInput {
	items, ok := decodeList(raw)
	if !ok || len(items) > maxSharedEditDays {
		body.AddIssue("/itinerary", httpapi.FieldInvalid, messageFor("/itinerary"))
		return nil
	}
	days := make([]planning.SharedScheduleDayInput, len(items))
	for i, item := range items {
		dayPtr := fmt.Sprintf("/itinerary/%d", i)
		fields, ok := decodeObject(body, dayPtr, item, "date", "stops")
		if !ok {
			continue
		}

		if dRaw, found := fields["date"]; !found {
			body.AddIssue(dayPtr+"/date", httpapi.FieldRequired, messageFor(dayPtr+"/date"))
		} else if parsed, ok := decodeDate(dRaw); ok {
			days[i].Date = parsed
		} else {
			body.AddIssue(dayPtr+"/date", httpapi.FieldInvalid, messageFor(dayPtr+"/date"))
		}

		if sRaw, found := fields["stops"]; !found {
			body.AddIssue(dayPtr+"/stops", httpapi.FieldRequired, messageFor(dayPtr+"/stops"))
		} else {
			days[i].Stops = decodeSharedStops(body, dayPtr+"/stops", sRaw)
		}
	}
	return days
}

func decodeSharedStops(body *httpapi.RequestObject, pointer string, raw json.RawMessage) []planning.SharedScheduleStopInput {
	items, ok := decodeList(raw)
	if !ok || len(items) < 1 || len(items) > maxSharedEditStops {
		body.AddIssue(pointer, httpapi.FieldInvalid, messageFor(pointer))
		return nil
	}
	stops := make([]planning.SharedScheduleStopInput, len(items))
	for j, item := range items {
		stopPtr := fmt.Sprintf("%s/%d", pointer, j)
		fields, ok := decodeObject(body, stopPtr, item, "stopId", "placeId", "startMinute", "endMinute", "selections")
		if !ok {
			continue
		}

		if rawID, found := fields["stopId"]; !found {
			body.AddIssue(stopPtr+"/stopId", httpapi.FieldRequired, messageFor(stopPtr+"/stopId"))
		} else if id := ""; decodeString(rawID, &id) && uuidShape.MatchString(id) {
			stops[j].StopID = strings.ToLower(id)
		} else {
			body.AddIssue(stopPtr+"/stopId", httpapi.FieldInvalid, messageFor(stopPtr+"/stopId"))
		}

		if rawPlace, found := fields["placeId"]; !found {
			body.AddIssue(stopPtr+"/placeId", httpapi.FieldRequired, messageFor(stopPtr+"/placeId"))
		} else if pid := ""; decodeString(rawPlace, &pid) && pid != "" && utf8.RuneCountInString(pid) <= maxSharedIdentifierLen {
			stops[j].PlaceID = pid
		} else {
			body.AddIssue(stopPtr+"/placeId", httpapi.FieldInvalid, messageFor(stopPtr+"/placeId"))
		}

		if rawStart, found := fields["startMinute"]; !found {
			body.AddIssue(stopPtr+"/startMinute", httpapi.FieldRequired, messageFor(stopPtr+"/startMinute"))
		} else if m, ok := decodeInteger(rawStart); ok && m >= 0 && m <= 2880 {
			stops[j].StartMinute = int(m)
		} else {
			body.AddIssue(stopPtr+"/startMinute", httpapi.FieldInvalid, messageFor(stopPtr+"/startMinute"))
		}

		if rawEnd, found := fields["endMinute"]; !found {
			body.AddIssue(stopPtr+"/endMinute", httpapi.FieldRequired, messageFor(stopPtr+"/endMinute"))
		} else if m, ok := decodeInteger(rawEnd); ok && m >= 0 && m <= 2880 {
			stops[j].EndMinute = int(m)
		} else {
			body.AddIssue(stopPtr+"/endMinute", httpapi.FieldInvalid, messageFor(stopPtr+"/endMinute"))
		}

		if rawSel, found := fields["selections"]; !found {
			body.AddIssue(stopPtr+"/selections", httpapi.FieldRequired, messageFor(stopPtr+"/selections"))
		} else {
			stops[j].Selections = decodeSharedSelections(body, stopPtr+"/selections", rawSel)
		}
	}
	return stops
}

func decodeSharedSelections(body *httpapi.RequestObject, pointer string, raw json.RawMessage) []planning.SharedScheduleSelectionInput {
	items, ok := decodeList(raw)
	if !ok || len(items) > maxSharedEditSelections {
		body.AddIssue(pointer, httpapi.FieldInvalid, messageFor(pointer))
		return nil
	}
	selections := make([]planning.SharedScheduleSelectionInput, len(items))
	for k, item := range items {
		selPtr := fmt.Sprintf("%s/%d", pointer, k)
		fields, ok := decodeObject(body, selPtr, item, "participantId", "options")
		if !ok {
			continue
		}

		if rawPart, found := fields["participantId"]; !found {
			body.AddIssue(selPtr+"/participantId", httpapi.FieldRequired, messageFor(selPtr+"/participantId"))
		} else if pid := ""; decodeString(rawPart, &pid) && uuidShape.MatchString(pid) {
			selections[k].ParticipantID = strings.ToLower(pid)
		} else {
			body.AddIssue(selPtr+"/participantId", httpapi.FieldInvalid, messageFor(selPtr+"/participantId"))
		}

		if rawOpts, found := fields["options"]; !found {
			body.AddIssue(selPtr+"/options", httpapi.FieldRequired, messageFor(selPtr+"/options"))
		} else {
			selections[k].Options = decodeSharedOptions(body, selPtr+"/options", rawOpts)
		}
	}
	return selections
}

func decodeSharedOptions(body *httpapi.RequestObject, pointer string, raw json.RawMessage) []planning.SharedScheduleOptionInput {
	items, ok := decodeList(raw)
	if !ok || len(items) < 1 || len(items) > maxSharedEditOptions {
		body.AddIssue(pointer, httpapi.FieldInvalid, messageFor(pointer))
		return nil
	}
	options := make([]planning.SharedScheduleOptionInput, len(items))
	for m, item := range items {
		optPtr := fmt.Sprintf("%s/%d", pointer, m)
		fields, ok := decodeObject(body, optPtr, item, "optionId", "quantity")
		if !ok {
			continue
		}

		if rawOpt, found := fields["optionId"]; !found {
			body.AddIssue(optPtr+"/optionId", httpapi.FieldRequired, messageFor(optPtr+"/optionId"))
		} else if oid := ""; decodeString(rawOpt, &oid) && oid != "" && utf8.RuneCountInString(oid) <= maxSharedIdentifierLen {
			options[m].OptionID = oid
		} else {
			body.AddIssue(optPtr+"/optionId", httpapi.FieldInvalid, messageFor(optPtr+"/optionId"))
		}

		if rawQty, found := fields["quantity"]; !found {
			body.AddIssue(optPtr+"/quantity", httpapi.FieldRequired, messageFor(optPtr+"/quantity"))
		} else if qty, ok := decodeInteger(rawQty); ok && qty >= 1 {
			options[m].Quantity = qty
		} else {
			body.AddIssue(optPtr+"/quantity", httpapi.FieldInvalid, messageFor(optPtr+"/quantity"))
		}
	}
	return options
}

func writeSharedScheduleError(c *gin.Context, err error) bool {
	var reviewRequired *planning.SharedScheduleReviewRequiredError
	var sharedInvalid *planning.SharedScheduleInvalidError
	switch {
	case err == nil:
		return false
	case errors.Is(err, planning.ErrSharedScheduleRequired):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "shared-schedule-required",
			"Shared editing requires a group itinerary", "This itinerary belongs to an individual trip.")
		return true
	case errors.Is(err, planning.ErrSharedScheduleRevisionStale):
		httpapi.WriteProblemKind(c, http.StatusConflict, "shared-schedule-revision-stale",
			"This itinerary changed", "Open the latest itinerary before applying your changes again.")
		return true
	case errors.As(err, &reviewRequired):
		httpapi.WriteProblem(c, http.StatusConflict, gin.H{
			"type":       "urn:tripmind:problem:shared-schedule-review-required",
			"title":      "Review the updated estimate",
			"detail":     "The itinerary or its calculated spending changed. Review the evaluation before updating.",
			"evaluation": sharedEvaluationBody(reviewRequired.Evaluation),
		})
		return true
	case errors.As(err, &sharedInvalid):
		httpapi.WriteProblem(c, http.StatusUnprocessableEntity, gin.H{
			"type":       "urn:tripmind:problem:schedule-invalid",
			"title":      "This itinerary cannot be updated yet",
			"detail":     "Fix the listed problems, then evaluate the itinerary again.",
			"evaluation": sharedEvaluationBody(sharedInvalid.Evaluation),
		})
		return true
	default:
		return writeSessionError(c, err)
	}
}
