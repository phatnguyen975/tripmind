package stopfeedbackapi

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

type travelerReportListResponse struct {
	Items      []travelerStopReportResponse `json:"items"`
	NextCursor *string                      `json:"nextCursor"`
}

func registerListMyStopReports(router *gin.Engine, auth accounts.Authorization, list ReportLister) {
	router.GET(myReportsPath, requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		values, ok := singleQueryValues(c.Request.URL.Query(), "reason", "limit", "cursor")
		if !ok {
			writeInvalidQuery(c)
			return
		}
		query, ok := parseCommonListQuery(values)
		if !ok {
			writeInvalidQuery(c)
			return
		}
		page, err := list.ListMy(c.Request.Context(), actor, query)
		if writeListError(c, err) {
			return
		}
		writeReportListResponse(c, page)
	})
}

func registerListScheduleStopReports(router *gin.Engine, auth accounts.Authorization, list ReportLister) {
	router.GET(scheduleReportsPath, requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		values, ok := singleQueryValues(c.Request.URL.Query(), "reason", "stopId", "revision", "limit", "cursor")
		if !ok {
			writeInvalidQuery(c)
			return
		}
		common, ok := parseCommonListQuery(values)
		if !ok {
			writeInvalidQuery(c)
			return
		}
		var stopID *string
		if rawStop, exists := values["stopId"]; exists {
			stopID = &rawStop
		}
		var revision *int64
		if rawRev, exists := values["revision"]; exists {
			parsed, err := strconv.ParseInt(rawRev, 10, 64)
			if err != nil || parsed <= 0 {
				writeInvalidQuery(c)
				return
			}
			revision = &parsed
		}
		page, err := list.ListForSchedule(c.Request.Context(), actor, stopfeedback.ListScheduleQuery{
			ScheduleID: c.Param("scheduleId"),
			Reason:     common.Reason,
			StopID:     stopID,
			Revision:   revision,
			Limit:      common.Limit,
			Cursor:     common.Cursor,
		})
		if writeListError(c, err) {
			return
		}
		writeReportListResponse(c, page)
	})
}

func singleQueryValues(raw url.Values, allowed ...string) (map[string]string, bool) {
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = struct{}{}
	}
	out := make(map[string]string, len(raw))
	for key, vals := range raw {
		if _, ok := allowedSet[key]; !ok || len(vals) != 1 || vals[0] == "" {
			return nil, false
		}
		out[key] = vals[0]
	}
	return out, true
}

func parseCommonListQuery(values map[string]string) (stopfeedback.ListMyQuery, bool) {
	var query stopfeedback.ListMyQuery
	if rawReason, exists := values["reason"]; exists {
		r := stopfeedback.Reason(rawReason)
		if !stopfeedback.ValidReason(r) {
			return stopfeedback.ListMyQuery{}, false
		}
		query.Reason = &r
	}
	if rawLimit, exists := values["limit"]; exists {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 || parsed > 50 {
			return stopfeedback.ListMyQuery{}, false
		}
		query.Limit = &parsed
	}
	if rawCursor, exists := values["cursor"]; exists {
		query.Cursor = &rawCursor
	}
	return query, true
}

func writeReportListResponse(c *gin.Context, page stopfeedback.ReportPage) {
	items := make([]travelerStopReportResponse, len(page.Items))
	for i, item := range page.Items {
		items[i] = travelerReportBody(item)
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, travelerReportListResponse{
		Items:      items,
		NextCursor: page.NextCursor,
	})
}

func writeInvalidQuery(c *gin.Context) {
	httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-stop-report-query",
		"Invalid stop report query", "One or more filter or pagination parameters are unsupported or malformed.")
}

func writeListError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, stopfeedback.ErrForbidden):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied",
			"Access denied", "An active member account is required to view stop reports.")
	case errors.Is(err, stopfeedback.ErrScheduleNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "schedule-not-found",
			"Schedule not found", "The requested schedule could not be found.")
	case errors.Is(err, stopfeedback.ErrInvalidQuery):
		writeInvalidQuery(c)
	default:
		slog.Error("list stop reports failed", "error", err)
		httpapi.WriteInternalError(c)
	}
	return true
}
