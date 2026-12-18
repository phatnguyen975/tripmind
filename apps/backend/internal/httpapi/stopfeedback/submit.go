package stopfeedbackapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

func registerSubmitStopReport(router *gin.Engine, auth accounts.Authorization, submit ReportSubmitter) {
	router.POST(scheduleReportsPath, requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		body.RejectUnknown("revision", "stopId", "reason")

		var revision int64
		if rawRev, exists := body.Raw("revision"); !exists {
			body.AddIssue("/revision", "required", "Revision is required.")
		} else if err := json.Unmarshal(rawRev, &revision); err != nil || revision <= 0 {
			body.AddIssue("/revision", "invalid", "Revision must be a positive integer.")
		}

		stopID, hasStop := body.NonEmptyString("stopId", 64, "Stop ID is required.")
		if hasStop {
			if _, err := uuid.Parse(stopID); err != nil {
				body.AddIssue("/stopId", "invalid", "Stop ID must be a valid UUID.")
			}
		}

		reasonStr, hasReason := body.NonEmptyString("reason", 32, "Reason is required.")
		reason := stopfeedback.Reason(reasonStr)
		if hasReason && !stopfeedback.ValidReason(reason) {
			body.AddIssue("/reason", "invalid", "Reason must be one of closed, wrong_price, too_far, or poor_fit.")
		}

		if body.WriteInvalidIfAny(c) {
			return
		}

		report, err := submit.Submit(c.Request.Context(), actor, stopfeedback.SubmitInput{
			ScheduleID: c.Param("scheduleId"),
			Revision:   revision,
			StopID:     stopID,
			Reason:     reason,
		})
		if writeSubmitError(c, err) {
			return
		}

		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusCreated, travelerReportBody(report))
	})
}

func writeSubmitError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	var stale *stopfeedback.StaleRevisionError
	switch {
	case errors.Is(err, stopfeedback.ErrForbidden):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied",
			"Access denied", "An active member account is required to submit stop reports.")
	case errors.Is(err, stopfeedback.ErrScheduleNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "schedule-not-found",
			"Schedule not found", "The requested schedule could not be found.")
	case errors.As(err, &stale):
		httpapi.WriteProblem(c, http.StatusConflict, gin.H{
			"type":            "urn:tripmind:problem:stop-report-revision-stale",
			"title":           "This itinerary changed",
			"detail":          "Reload the latest itinerary revision before reporting this stop.",
			"currentRevision": stale.CurrentRevision,
		})
	case errors.Is(err, stopfeedback.ErrStopNotFound):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{
			Pointer: "/stopId",
			Code:    "invalid",
			Message: "The selected stop does not exist on the current schedule revision.",
		}})
	case errors.Is(err, stopfeedback.ErrDuplicateReport):
		httpapi.WriteProblemKind(c, http.StatusConflict, "stop-report-duplicate",
			"Stop already reported for this reason",
			"You already submitted this reason for the selected stop on this revision.")
	case errors.Is(err, stopfeedback.ErrInvalidInput):
		httpapi.WriteInvalidInput(c, []httpapi.RequestFieldIssue{{
			Pointer: "/",
			Code:    "invalid",
			Message: "The stop report request is invalid.",
		}})
	default:
		slog.Error("submit stop report failed", "error", err)
		httpapi.WriteInternalError(c)
	}
	return true
}
