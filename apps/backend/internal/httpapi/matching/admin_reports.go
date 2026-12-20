package matchingapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

func registerAdminReportRoutes(router *gin.Engine, auth accounts.Authorization, svc AdminReportReader) {
	router.GET(adminReportsListPath, requireRole(auth, "admin"), handleListAdminReports(svc))
}

func handleListAdminReports(svc AdminReportReader) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		query, ok := parseAdminReportsQuery(c)
		if !ok {
			writeInvalidAdminReportQuery(c)
			return
		}
		page, err := svc.List(c.Request.Context(), actor, query)
		if err != nil {
			if errors.Is(err, matching.ErrInvalidQuery) {
				writeInvalidAdminReportQuery(c)
				return
			}
			writeMatchingError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, adminMemberReportPageBody(page))
	}
}

func parseAdminReportsQuery(c *gin.Context) (matching.AdminReportQuery, bool) {
	values, unreadable := readQuery(c.Request.URL.RawQuery)
	var query matching.AdminReportQuery
	if len(unreadable) > 0 {
		return query, false
	}
	for key, list := range values {
		if len(list) != 1 {
			return matching.AdminReportQuery{}, false
		}
		switch key {
		case "reporterId":
			v := list[0]
			query.ReporterID = &v
		case "reportedMemberId":
			v := list[0]
			query.ReportedMemberID = &v
		case "limit":
			n, err := strconv.Atoi(list[0])
			if err != nil {
				return matching.AdminReportQuery{}, false
			}
			query.Limit = &n
		case "cursor":
			v := list[0]
			query.Cursor = &v
		default:
			return matching.AdminReportQuery{}, false
		}
	}
	return query, true
}

func writeInvalidAdminReportQuery(c *gin.Context) {
	httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-member-report-query",
		"Invalid member report query", "Provide valid reporterId, reportedMemberId, limit, and cursor parameters.")
}
