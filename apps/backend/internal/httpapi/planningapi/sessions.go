package planningapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// Stable reason codes of the contract's invalid-planning-query problem.
const (
	codeUnknownParameter = "unknownParameter"
	codeInvalidFormat    = "invalidFormat"
	codeOutOfRange       = "outOfRange"
	codeRepeated         = "repeated"
)

const (
	// maxCursorLength is the contract's maxLength for `cursor`, in characters.
	maxCursorLength = 512
	// maxQueryPairs bounds how many name=value pairs are read, so the work and
	// the problem stay proportional to the cap and not to the request length.
	maxQueryPairs = 1000

	limitFormatMessage  = "Send a whole number from 1 to 50."
	limitRangeMessage   = "Choose a page size from 1 to 50."
	cursorFormatMessage = "Send the nextCursor from the previous page unchanged."
)

var limitPattern = regexp.MustCompile(`^-?[0-9]+$`)

// registerSessionReads registers the list, read, evaluation and cancellation
// of a creator's sessions. Every response, success or problem, prevents
// caching.
func registerSessionReads(router *gin.Engine, auth accounts.Authorization, sessions SessionReader) {
	router.GET(sessionsPath, requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		query, rejected := readListQuery(c.Request.URL.RawQuery)
		if len(rejected) > 0 {
			writeInvalidListQuery(c, rejected)
			return
		}
		page, err := sessions.List(c.Request.Context(), actor, query)
		if writeSessionError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, pageBody(page))
	})
	router.GET(sessionsPath+"/:sessionId", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		session, err := sessions.Get(c.Request.Context(), actor, c.Param("sessionId"), languageOf(c.GetHeader("Accept-Language")))
		if writeSessionError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, sessionBody(session))
	})
	router.GET(sessionsPath+"/:sessionId/evaluation", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		evaluated, err := sessions.Evaluate(c.Request.Context(), actor, c.Param("sessionId"), languageOf(c.GetHeader("Accept-Language")))
		if writeSessionError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, evaluationBody(evaluated.Result, evaluated.InputRevision, evaluated.DraftRevision))
	})
	registerReplaceDraft(router, auth, sessions)
	registerChangeInputs(router, auth, sessions)
	router.POST(sessionsPath+"/:sessionId/cancellation", requireActiveMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		session, err := sessions.Cancel(c.Request.Context(), actor, c.Param("sessionId"), languageOf(c.GetHeader("Accept-Language")))
		if writeSessionError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, sessionBody(session))
	})
}

// sessionSummaryResponse is the contract's session-summary schema.
type sessionSummaryResponse struct {
	SessionID string            `json:"sessionId"`
	Mode      string            `json:"mode"`
	Scope     string            `json:"scope"`
	Group     *groupRefResponse `json:"group"`
	StartDate string            `json:"startDate"`
	EndDate   string            `json:"endDate"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

// sessionPageResponse is the contract's list page. `nextCursor` is always
// present, null on the last page.
type sessionPageResponse struct {
	Items      []sessionSummaryResponse `json:"items"`
	NextCursor *string                  `json:"nextCursor"`
}

func pageBody(page planning.SessionPage) sessionPageResponse {
	body := sessionPageResponse{Items: make([]sessionSummaryResponse, len(page.Items))}
	for i, item := range page.Items {
		body.Items[i] = sessionSummaryResponse{
			SessionID: item.ID, Mode: item.Mode, Scope: string(item.Scope),
			StartDate: item.StartDate.String(), EndDate: item.EndDate.String(), UpdatedAt: item.UpdatedAt.UTC(),
		}
		if item.Group != nil {
			body.Items[i].Group = &groupRefResponse{GroupID: item.Group.ID, Name: item.Group.Name}
		}
	}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	return body
}

type invalidParameterBody struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeInvalidListQuery(c *gin.Context, parameters []invalidParameterBody) {
	httpapi.WriteProblem(c, http.StatusBadRequest, gin.H{
		"type": "urn:tripmind:problem:invalid-planning-query", "title": "List parameters could not be accepted",
		"detail": "Correct the listed parameters and try again.", "invalidParameters": parameters,
	})
}

// listParameters reads the query string of a list: the pagination parameters
// every list accepts and the filters one list adds. It reports every parameter
// it rejects, so one response names them all.
type listParameters struct {
	values   url.Values
	rejected map[string]invalidParameterBody
}

// readListParameters splits the raw query string and rejects any parameter that
// is neither a pagination parameter nor one of the filters.
func readListParameters(raw string, filters ...string) *listParameters {
	p := &listParameters{rejected: map[string]invalidParameterBody{}}
	p.values = splitRawQuery(raw, p.reject)
	for name := range p.values {
		if name != "limit" && name != "cursor" && !slices.Contains(filters, name) {
			p.reject(name, codeUnknownParameter, "This parameter is not supported.")
		}
	}
	return p
}

func (p *listParameters) reject(name, code, message string) {
	if _, seen := p.rejected[name]; !seen {
		p.rejected[name] = invalidParameterBody{Name: name, Code: code, Message: message}
	}
}

// single returns the one value of a parameter, or false when it is absent or
// was rejected for being sent more than once.
func (p *listParameters) single(name string) (string, bool) {
	given := p.values[name]
	switch {
	case len(given) == 0:
		return "", false
	case len(given) > 1:
		p.reject(name, codeRepeated, "Send this parameter once.")
		return "", false
	}
	return given[0], true
}

// pagination reads `limit` and `cursor`.
func (p *listParameters) pagination() planning.ListQuery {
	query := planning.ListQuery{Limit: planning.DefaultListLimit}
	if value, present := p.single("limit"); present {
		if limit, valid := readLimit(value, p.reject); valid {
			query.Limit = limit
		}
	}
	if value, present := p.single("cursor"); present {
		switch position, err := planning.DecodeListCursor(value); {
		case utf8.RuneCountInString(value) > maxCursorLength:
			p.reject("cursor", codeOutOfRange, fmt.Sprintf("The cursor is longer than %d characters. %s", maxCursorLength, cursorFormatMessage))
		case err != nil:
			p.reject("cursor", codeInvalidFormat, cursorFormatMessage)
		default:
			query.After = &position
		}
	}
	return query
}

// problems lists the rejected parameters by name.
func (p *listParameters) problems() []invalidParameterBody {
	problems := make([]invalidParameterBody, 0, len(p.rejected))
	for _, problem := range p.rejected {
		problems = append(problems, problem)
	}
	slices.SortFunc(problems, func(a, b invalidParameterBody) int { return strings.Compare(a.Name, b.Name) })
	return problems
}

// readListQuery reads the documented parameters of the session list.
func readListQuery(raw string) (planning.ListQuery, []invalidParameterBody) {
	p := readListParameters(raw)
	query := p.pagination()
	return query, p.problems()
}

func readLimit(value string, reject func(name, code, message string)) (int, bool) {
	if !limitPattern.MatchString(value) {
		reject("limit", codeInvalidFormat, limitFormatMessage)
		return 0, false
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit < planning.MinListLimit || limit > planning.MaxListLimit {
		reject("limit", codeOutOfRange, limitRangeMessage)
		return 0, false
	}
	return limit, true
}

// splitRawQuery decodes the raw query string pair by pair. Unlike
// url.URL.Query it never drops a pair silently: a pair with invalid
// percent-encoding, a `;`, a NUL byte or invalid UTF-8 is rejected under the
// name of its key, decoded when possible and otherwise as sent. The first pair
// past maxQueryPairs is rejected once as out of range and the rest are not
// read.
func splitRawQuery(raw string, reject func(name, code, message string)) url.Values {
	values := url.Values{}
	for pairs := 0; raw != ""; {
		var pair string
		pair, raw, _ = strings.Cut(raw, "&")
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		name, nameErr := url.QueryUnescape(key)
		if nameErr != nil {
			name = key
		}
		if pairs++; pairs > maxQueryPairs {
			reject(name, codeOutOfRange, fmt.Sprintf("The query has too many parameters. Send at most %d.", maxQueryPairs))
			break
		}
		decoded, valueErr := url.QueryUnescape(value)
		if nameErr != nil || valueErr != nil || strings.Contains(pair, ";") || !utf8.ValidString(decoded) || strings.ContainsRune(decoded, 0) {
			reject(name, codeInvalidFormat, "This parameter could not be read. Check its encoding.")
			continue
		}
		values.Add(name, decoded)
	}
	return values
}

// writeSessionError writes the response of a failed session operation and
// reports whether it did. Every unknown or foreign session gets the same fixed
// answer.
func writeSessionError(c *gin.Context, err error) bool {
	var closed *planning.SessionClosedError
	var stale *planning.StaleRevisionError
	var invalid *planning.InvalidInputError
	var scheduleInvalid *planning.ScheduleInvalidError
	var estimateChanged *planning.EstimateChangedError
	var keyReused *planning.KeyReusedError
	switch {
	case err == nil:
		return false
	case errors.As(err, &invalid):
		issues := make([]httpapi.RequestFieldIssue, len(invalid.Issues))
		for i, issue := range invalid.Issues {
			issues[i] = httpapi.RequestFieldIssue{Pointer: issue.Pointer, Code: issue.Code, Message: messageFor(issue.Pointer)}
		}
		httpapi.WriteInvalidInput(c, issues)
	case errors.As(err, &stale):
		httpapi.WriteProblem(c, http.StatusConflict, staleBody(stale))
	case errors.As(err, &estimateChanged):
		httpapi.WriteProblem(c, http.StatusConflict, gin.H{
			"type": "urn:tripmind:problem:estimate-changed", "title": "The estimated spending changed",
			"detail":     "Prices changed since you reviewed this plan. Review the new estimate and save again.",
			"evaluation": evaluationBody(estimateChanged.Evaluation, estimateChanged.InputRevision, estimateChanged.DraftRevision),
		})
	case errors.As(err, &scheduleInvalid):
		evaluation := evaluationBody(scheduleInvalid.Evaluation, scheduleInvalid.InputRevision, scheduleInvalid.DraftRevision)
		httpapi.WriteProblem(c, http.StatusUnprocessableEntity, gin.H{
			"type": "urn:tripmind:problem:schedule-invalid", "title": "This plan cannot be saved yet",
			"detail": "Fix the listed problems and save again.", "violations": evaluation.Violations, "evaluation": evaluation,
		})
	case errors.As(err, &keyReused):
		httpapi.WriteProblemKind(c, http.StatusConflict, "idempotency-key-reused", "This Save key was already used", "Use a new key for a different plan.")
	case errors.Is(err, planning.ErrScheduleNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "schedule-not-found", "Schedule not found", "This schedule does not exist or you cannot view it.")
	case errors.Is(err, planning.ErrSessionNotFound):
		httpapi.WriteProblemKind(c, http.StatusNotFound, "planning-session-not-found", "Planning session not found", "This planning session does not exist or is not yours.")
	case errors.As(err, &closed):
		detail := "This planning session was cancelled."
		if closed.State == planning.StateSaved {
			detail = "This trip has already been saved."
		}
		httpapi.WriteProblem(c, http.StatusConflict, gin.H{
			"type": "urn:tripmind:problem:planning-session-closed", "title": "This planning session is closed", "detail": detail,
			"state": closed.State, "scheduleId": closed.ScheduleID,
		})
	case errors.Is(err, planning.ErrReleaseUnavailable):
		writeUnavailable(c)
	case errors.Is(err, planning.ErrAccessDenied):
		// Same wording as the shared authorization middleware.
		httpapi.WriteProblemKind(c, http.StatusForbidden, "access-denied", "Access denied", "You cannot access this resource.")
	default:
		slog.Error("planning session operation failed", "error", err)
		httpapi.WriteInternalError(c)
	}
	return true
}
