package stopfeedbackapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

type adminReportListResponse struct {
	Items      []adminStopReportSummaryResponse `json:"items"`
	NextCursor *string                          `json:"nextCursor"`
}

func registerListAdminStopReports(router *gin.Engine, auth accounts.Authorization, admin AdminReportReader) {
	router.GET(adminReportsPath, requireActiveAdmin(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		values, ok := singleQueryValues(c.Request.URL.Query(), "reason", "mode", "scheduleId", "runId", "limit", "cursor")
		if !ok {
			writeInvalidQuery(c)
			return
		}
		common, ok := parseCommonListQuery(values)
		if !ok {
			writeInvalidQuery(c)
			return
		}
		var mode *string
		if rawMode, exists := values["mode"]; exists {
			if rawMode != "manual" && rawMode != "agent" {
				writeInvalidQuery(c)
				return
			}
			mode = &rawMode
		}
		var scheduleID *string
		if rawSchedule, exists := values["scheduleId"]; exists {
			if _, err := uuid.Parse(rawSchedule); err != nil {
				writeInvalidQuery(c)
				return
			}
			scheduleID = &rawSchedule
		}
		var runID *string
		if rawRun, exists := values["runId"]; exists {
			if _, err := uuid.Parse(rawRun); err != nil {
				writeInvalidQuery(c)
				return
			}
			runID = &rawRun
		}
		page, err := admin.List(c.Request.Context(), actor, stopfeedback.AdminListQuery{
			Reason:     common.Reason,
			Mode:       mode,
			ScheduleID: scheduleID,
			RunID:      runID,
			Limit:      common.Limit,
			Cursor:     common.Cursor,
		})
		if writeAdminError(c, err) {
			return
		}
		items := make([]adminStopReportSummaryResponse, len(page.Items))
		for i, item := range page.Items {
			items[i] = adminReportSummaryBody(item)
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, adminReportListResponse{
			Items:      items,
			NextCursor: page.NextCursor,
		})
	})
}

func registerGetAdminStopReport(router *gin.Engine, auth accounts.Authorization, admin AdminReportReader) {
	router.GET(adminReportPath, requireActiveAdmin(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		detail, err := admin.Get(c.Request.Context(), actor, c.Param("reportId"))
		if writeAdminError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, adminReportDetailBody(detail))
	})
}

func writeAdminError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, stopfeedback.ErrAdminForbidden):
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied",
			"Access denied", "An active administrator account is required to inspect stop reports.")
	case errors.Is(err, stopfeedback.ErrReportNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "stop-report-not-found",
			"Stop report not found", "The requested stop report could not be found.")
	case errors.Is(err, stopfeedback.ErrInvalidQuery):
		writeInvalidQuery(c)
	default:
		slog.Error("admin stop feedback operation failed", "error", err)
		httpapi.WriteInternalError(c)
	}
	return true
}
