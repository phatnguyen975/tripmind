package stopfeedbackapi

import (
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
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
		rejected := rejectedParameters{}
		values := singleQueryValues(c.Request.URL.Query(), rejected, "reason", "limit", "cursor")
		query := parseCommonListQuery(values, rejected)
		if len(rejected) > 0 {
			writeInvalidQuery(c, rejected)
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
		rejected := rejectedParameters{}
		values := singleQueryValues(c.Request.URL.Query(), rejected, "reason", "stopId", "revision", "limit", "cursor")
		common := parseCommonListQuery(values, rejected)
		stopID := uuidParameter(values, rejected, "stopId")
		var revision *int64
		if rawRev, exists := values["revision"]; exists {
			parsed, err := strconv.ParseInt(rawRev, 10, 64)
			switch {
			case err != nil:
				rejected.add("revision", codeInvalidFormat, "Send a saved revision number.")
			case parsed <= 0:
				rejected.add("revision", codeOutOfRange, "Revision numbers start at 1.")
			default:
				revision = &parsed
			}
		}
		if len(rejected) > 0 {
			writeInvalidQuery(c, rejected)
			return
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

const (
	codeUnknownParameter = "unknownParameter"
	codeInvalidFormat    = "invalidFormat"
	codeOutOfRange       = "outOfRange"
	codeRepeated         = "repeated"
)

type invalidParameterBody struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// rejectedParameters collects the query parameters a list refuses, each once,
// so that one response names them all.
type rejectedParameters map[string]invalidParameterBody

func (r rejectedParameters) add(name, code, message string) {
	if _, seen := r[name]; !seen {
		r[name] = invalidParameterBody{Name: name, Code: code, Message: message}
	}
}

// singleQueryValues returns the parameters the list supports that were sent
// once and with a value, and rejects every other one.
func singleQueryValues(raw url.Values, rejected rejectedParameters, allowed ...string) map[string]string {
	out := make(map[string]string, len(raw))
	for name, values := range raw {
		switch {
		case !slices.Contains(allowed, name):
			rejected.add(name, codeUnknownParameter, "This parameter is not supported.")
		case len(values) > 1:
			rejected.add(name, codeRepeated, "Send this parameter once.")
		case values[0] == "":
			rejected.add(name, codeInvalidFormat, "Send a value or leave this parameter out.")
		default:
			out[name] = values[0]
		}
	}
	return out
}

func parseCommonListQuery(values map[string]string, rejected rejectedParameters) stopfeedback.ListMyQuery {
	var query stopfeedback.ListMyQuery
	if rawReason, exists := values["reason"]; exists {
		r := stopfeedback.Reason(rawReason)
		if !stopfeedback.ValidReason(r) {
			rejected.add("reason", codeInvalidFormat, "Choose one of closed, wrong_price, too_far, or poor_fit.")
		} else {
			query.Reason = &r
		}
	}
	if rawLimit, exists := values["limit"]; exists {
		parsed, err := strconv.Atoi(rawLimit)
		switch {
		case err != nil:
			rejected.add("limit", codeInvalidFormat, "Send a whole number from 1 to 50.")
		case parsed < 1 || parsed > 50:
			rejected.add("limit", codeOutOfRange, "Send a whole number from 1 to 50.")
		default:
			query.Limit = &parsed
		}
	}
	if rawCursor, exists := values["cursor"]; exists {
		query.Cursor = &rawCursor
	}
	return query
}

// uuidParameter returns the parameter when it was sent as a UUID in its 36
// character form. uuid.Parse also reads "urn:uuid:", braced and unhyphenated
// spellings, which the contract does not offer and storage does not all read.
func uuidParameter(values map[string]string, rejected rejectedParameters, name string) *string {
	value, exists := values[name]
	if !exists {
		return nil
	}
	if _, err := uuid.Parse(value); err != nil || len(value) != 36 {
		rejected.add(name, codeInvalidFormat, "Send a UUID.")
		return nil
	}
	return &value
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

func writeInvalidQuery(c *gin.Context, rejected rejectedParameters) {
	parameters := make([]invalidParameterBody, 0, len(rejected))
	for _, name := range slices.Sorted(maps.Keys(rejected)) {
		parameters = append(parameters, rejected[name])
	}
	httpapi.WriteProblem(c, http.StatusBadRequest, gin.H{
		"type":              "urn:tripmind:problem:invalid-stop-report-query",
		"title":             "Invalid stop report query",
		"detail":            "One or more filter or pagination parameters are unsupported or malformed.",
		"invalidParameters": parameters,
	})
}

// writeRefusedCursor answers a list that accepted every other parameter and
// could not read the cursor.
func writeRefusedCursor(c *gin.Context) {
	writeInvalidQuery(c, rejectedParameters{"cursor": {
		Name: "cursor", Code: codeInvalidFormat, Message: "Send the nextCursor of the same list unchanged.",
	}})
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
		writeRefusedCursor(c)
	default:
		slog.Error("list stop reports failed", "error", err)
		httpapi.WriteInternalError(c)
	}
	return true
}
