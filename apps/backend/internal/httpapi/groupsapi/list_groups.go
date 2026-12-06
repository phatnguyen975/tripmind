package groupsapi

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

// Stable reason codes of the contract's invalid-group-query problem.
const (
	codeUnknownParameter = "unknownParameter"
	codeInvalidFormat    = "invalidFormat"
	codeOutOfRange       = "outOfRange"
	codeRepeated         = "repeated"
)

const (
	// maxCursorLength is the contract's maxLength for `cursor`, in characters.
	maxCursorLength = 512

	// maxQueryPairs bounds how many name=value pairs are read. The list takes
	// two parameters, so a longer query is rejected instead of read, which
	// keeps the work and the problem proportional to the cap and not to the
	// length of the request.
	maxQueryPairs = 1000

	limitFormatMessage  = "Send a whole number from 1 to 50."
	limitRangeMessage   = "Choose a page size from 1 to 50."
	cursorFormatMessage = "Send the nextCursor from the previous page unchanged."
)

var limitPattern = regexp.MustCompile(`^-?[0-9]+$`)

type groupSummaryResponse struct {
	GroupID     string `json:"groupId"`
	Name        string `json:"name"`
	IsOrganizer bool   `json:"isOrganizer"`
	MemberCount int    `json:"memberCount"`
}

// groupPageResponse is the contract's group list page. `nextCursor` is always
// present, null on the last page.
type groupPageResponse struct {
	Items      []groupSummaryResponse `json:"items"`
	NextCursor *string                `json:"nextCursor"`
}

type invalidParameterBody struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func groupPage(page groups.GroupPage) groupPageResponse {
	body := groupPageResponse{Items: make([]groupSummaryResponse, len(page.Items))}
	for i, item := range page.Items {
		body.Items[i] = groupSummaryResponse{
			GroupID: item.ID, Name: item.Name, IsOrganizer: item.IsOrganizer, MemberCount: item.MemberCount,
		}
	}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	return body
}

func registerListGroups(router *gin.Engine, auth accounts.Authorization, lister GroupLister) {
	router.GET(groupsPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		query, rejected := readListQuery(c.Request.URL.RawQuery)
		if len(rejected) > 0 {
			writeInvalidGroupQuery(c, rejected)
			return
		}
		page, err := lister.List(c.Request.Context(), actor, query)
		if writeGroupError(c, err) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, groupPage(page))
	})
}

// readListQuery reads the documented parameters from the raw query string and
// reports every parameter it rejects, so one response names them all.
func readListQuery(raw string) (groups.ListQuery, []invalidParameterBody) {
	rejected := map[string]invalidParameterBody{}
	reject := func(name, code, message string) {
		if _, seen := rejected[name]; !seen {
			rejected[name] = invalidParameterBody{Name: name, Code: code, Message: message}
		}
	}

	values := splitRawQuery(raw, reject)
	for name := range values {
		if name != "limit" && name != "cursor" {
			reject(name, codeUnknownParameter, "This parameter is not supported.")
		}
	}
	// single returns the one value of a parameter, or false when it is absent
	// or was rejected for being sent more than once.
	single := func(name string) (string, bool) {
		given := values[name]
		switch {
		case len(given) == 0:
			return "", false
		case len(given) > 1:
			reject(name, codeRepeated, "Send this parameter once.")
			return "", false
		}
		return given[0], true
	}

	query := groups.ListQuery{Limit: groups.DefaultListLimit}
	if value, present := single("limit"); present {
		if limit, valid := readLimit(value, reject); valid {
			query.Limit = limit
		}
	}
	if value, present := single("cursor"); present {
		switch position, err := groups.DecodeListCursor(value); {
		case utf8.RuneCountInString(value) > maxCursorLength:
			reject("cursor", codeOutOfRange, fmt.Sprintf("The cursor is longer than %d characters. %s", maxCursorLength, cursorFormatMessage))
		case err != nil:
			reject("cursor", codeInvalidFormat, cursorFormatMessage)
		default:
			query.After = &position
		}
	}

	problems := make([]invalidParameterBody, 0, len(rejected))
	for _, problem := range rejected {
		problems = append(problems, problem)
	}
	slices.SortFunc(problems, func(a, b invalidParameterBody) int { return strings.Compare(a.Name, b.Name) })
	return query, problems
}

func readLimit(value string, reject func(name, code, message string)) (int, bool) {
	if !limitPattern.MatchString(value) {
		reject("limit", codeInvalidFormat, limitFormatMessage)
		return 0, false
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit < groups.MinListLimit || limit > groups.MaxListLimit {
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

func writeInvalidGroupQuery(c *gin.Context, parameters []invalidParameterBody) {
	httpapi.WriteProblem(c, http.StatusBadRequest, gin.H{
		"type": "urn:tripmind:problem:invalid-group-query", "title": "Group list parameters could not be accepted",
		"detail": "Correct the listed parameters and try again.", "invalidParameters": parameters,
	})
}
