package planningapi

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const schedulesPath = "/schedules"

// idempotencyKeyShape is the contract's Idempotency-Key: 16 to 128 letters,
// digits, hyphens or underscores.
var idempotencyKeyShape = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

// maxEstimateDigestLength is the contract's bound of an estimate digest.
const maxEstimateDigestLength = 128

// decodeSave reads the submission and reports each field that is missing, has
// the wrong shape or is not declared. Whether the session exists is for the
// operation, after these checks.
func decodeSave(body *httpapi.RequestObject) planning.SaveRequest {
	var request planning.SaveRequest
	if body.HasIssues() {
		// The body is not an object, so no field can be read from it.
		return request
	}
	body.RejectUnknown("sessionId", "inputRevision", "draftRevision", "estimateDigest")

	if raw, found := body.Raw("sessionId"); !found {
		body.AddIssue("/sessionId", httpapi.FieldRequired, messageFor("/sessionId"))
	} else if id := ""; decodeString(raw, &id) && uuidShape.MatchString(id) {
		request.SessionID = strings.ToLower(id)
	} else {
		body.AddIssue("/sessionId", httpapi.FieldInvalid, messageFor("/sessionId"))
	}
	for _, field := range []struct {
		name string
		into *int64
	}{{"inputRevision", &request.InputRevision}, {"draftRevision", &request.DraftRevision}} {
		pointer := "/" + field.name
		if raw, found := body.Raw(field.name); !found {
			body.AddIssue(pointer, httpapi.FieldRequired, messageFor(pointer))
		} else if revision, ok := decodeInteger(raw); ok && revision >= 1 {
			*field.into = revision
		} else {
			body.AddIssue(pointer, httpapi.FieldInvalid, messageFor(pointer))
		}
	}
	if raw, found := body.Raw("estimateDigest"); !found {
		body.AddIssue("/estimateDigest", httpapi.FieldRequired, messageFor("/estimateDigest"))
	} else if digest := ""; decodeString(raw, &digest) && digest != "" && utf8.RuneCountInString(digest) <= maxEstimateDigestLength {
		request.EstimateDigest = digest
	} else {
		body.AddIssue("/estimateDigest", httpapi.FieldInvalid, messageFor("/estimateDigest"))
	}
	return request
}

// ScheduleSaver saves a reviewed draft as a schedule.
type ScheduleSaver interface {
	Save(ctx context.Context, actor planning.Actor, request planning.SaveRequest) (planning.SaveOutcome, error)
}

// registerSaveSchedule registers POST /schedules. The signed-in account is the
// creator; nothing in the body can name another.
func registerSaveSchedule(router *gin.Engine, auth accounts.Authorization, saves ScheduleSaver) {
	router.POST(schedulesPath, requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		body, ok := httpapi.ReadRequestObject(c)
		if !ok {
			return
		}
		key := c.GetHeader("Idempotency-Key")
		if !idempotencyKeyShape.MatchString(key) {
			httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-idempotency-key", "A valid Idempotency-Key is required",
				"Send an Idempotency-Key of 16–128 letters, digits, hyphens or underscores.")
			return
		}
		request := decodeSave(body)
		if body.WriteInvalidIfAny(c) {
			return
		}
		request.IdempotencyKey, request.Language = key, languageOf(c.GetHeader("Accept-Language"))
		outcome, err := saves.Save(c.Request.Context(), actor, request)
		if writeSessionError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		if outcome.Replayed {
			// A repeated Save returns the original schedule and creates nothing.
			c.JSON(http.StatusOK, scheduleBody(outcome.Schedule))
			return
		}
		c.Header("Location", schedulesPath+"/"+outcome.Schedule.ID)
		c.JSON(http.StatusCreated, scheduleBody(outcome.Schedule))
	})
}

// ScheduleViewer reads a saved schedule for a viewer who may read it.
type ScheduleViewer interface {
	View(ctx context.Context, actor planning.Actor, scheduleID string, language planning.Language) (planning.Schedule, error)
}

// registerViewSchedule registers GET /schedules/{scheduleId}. Whether the
// schedule is readable is for the operation: an identifier that is malformed,
// unknown or not the viewer's is one 404.
func registerViewSchedule(router *gin.Engine, auth accounts.Authorization, views ScheduleViewer) {
	router.GET(schedulesPath+"/:scheduleId", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		schedule, err := views.View(c.Request.Context(), actor, c.Param("scheduleId"), languageOf(c.GetHeader("Accept-Language")))
		if writeSessionError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, scheduleBody(schedule))
	})
}

// ScheduleLister lists the saved schedules the requester can read.
type ScheduleLister interface {
	List(ctx context.Context, actor planning.Actor, query planning.ScheduleListQuery) (planning.SchedulePage, error)
}

// groupFormatMessage is what a rejected groupId filter is told.
const groupFormatMessage = "Send a group identifier."

// readScheduleListQuery reads the documented parameters of the saved schedule
// list: the pagination parameters and the optional groupId filter, which it
// passes on in lower case.
func readScheduleListQuery(raw string) (planning.ScheduleListQuery, []invalidParameterBody) {
	p := readListParameters(raw, "groupId")
	page := p.pagination()
	query := planning.ScheduleListQuery{Limit: page.Limit, After: page.After}
	if value, present := p.single("groupId"); present {
		if uuidShape.MatchString(value) {
			query.GroupID = strings.ToLower(value)
		} else {
			p.reject("groupId", codeInvalidFormat, groupFormatMessage)
		}
	}
	return query, p.problems()
}

// scheduleSummaryResponse is the contract's schedule-summary schema.
type scheduleSummaryResponse struct {
	ScheduleID         string                `json:"scheduleId"`
	Mode               string                `json:"mode"`
	Scope              string                `json:"scope"`
	Group              *groupRefResponse     `json:"group"`
	StartDate          string                `json:"startDate"`
	EndDate            string                `json:"endDate"`
	CreatorDisplayName string                `json:"creatorDisplayName"`
	SavedAt            time.Time             `json:"savedAt"`
	BudgetStatus       *budgetStatusResponse `json:"budgetStatus"`
}

// schedulePageResponse is the contract's list page. `nextCursor` is always
// present, null on the last page.
type schedulePageResponse struct {
	Items      []scheduleSummaryResponse `json:"items"`
	NextCursor *string                   `json:"nextCursor"`
}

func schedulePageBody(page planning.SchedulePage) schedulePageResponse {
	body := schedulePageResponse{Items: make([]scheduleSummaryResponse, len(page.Items))}
	for i, item := range page.Items {
		body.Items[i] = scheduleSummaryResponse{
			ScheduleID: item.ID, Mode: item.Mode, Scope: string(item.Scope), StartDate: item.StartDate.String(), EndDate: item.EndDate.String(),
			CreatorDisplayName: item.CreatorDisplayName, SavedAt: item.SavedAt.UTC(),
		}
		if item.Group != nil {
			body.Items[i].Group = &groupRefResponse{GroupID: item.Group.ID, Name: item.Group.Name}
		}
		if item.BudgetStatus != nil {
			body.Items[i].BudgetStatus = budgetStatusBody(*item.BudgetStatus)
		}
	}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	return body
}

// registerListSchedules registers GET /schedules. Which schedules the requester
// can read is for the operation.
func registerListSchedules(router *gin.Engine, auth accounts.Authorization, lists ScheduleLister) {
	router.GET(schedulesPath, requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		query, rejected := readScheduleListQuery(c.Request.URL.RawQuery)
		if len(rejected) > 0 {
			writeInvalidListQuery(c, rejected)
			return
		}
		page, err := lists.List(c.Request.Context(), actor, query)
		if writeSessionError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, schedulePageBody(page))
	})
}
