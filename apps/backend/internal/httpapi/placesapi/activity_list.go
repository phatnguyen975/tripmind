package placesapi

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

const (
	limitFormatMessage  = "Send a whole number from 1 to 50."
	limitRangeMessage   = "Choose a page size from 1 to 50."
	cursorFormatMessage = "Send the nextCursor from the previous page unchanged."
)

var limitPattern = regexp.MustCompile(`^-?[0-9]+$`)

// savedPageBody is the contract's want-to-go list page. `nextCursor` is
// always present, null on the last page.
type savedPageBody struct {
	Items      []savedPlaceBody `json:"items"`
	NextCursor *string          `json:"nextCursor"`
}

func savedPageResponse(page places.SavedPage) savedPageBody {
	body := savedPageBody{Items: make([]savedPlaceBody, len(page.Items))}
	for i, item := range page.Items {
		body.Items[i] = savedPlaceResponse(item)
	}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	return body
}

// registerListSavedPlaces serves GET /saved-places. The list needs no active
// release: entries outside it are listed as unavailable.
func registerListSavedPlaces(router *gin.Engine, auth accounts.Authorization, lister SavedPlaceLister) {
	router.GET(savedPlacesPath, requireEligibleMember(auth), func(c *gin.Context) {
		actor, ok := activityActor(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		query, rejected := readListQuery(c.Request.URL.RawQuery)
		if len(rejected) > 0 {
			writeInvalidListQuery(c, rejected)
			return
		}
		page, err := lister.List(c.Request.Context(), actor, query)
		if err != nil {
			writeActivityError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, savedPageResponse(page))
	})
}

// readListQuery reads the documented parameters of an activity list from the raw
// query string and reports every parameter it rejects, so one response names
// them all.
func readListQuery(raw string) (places.ListQuery, []places.InvalidParameter) {
	rejected := map[string]places.InvalidParameter{}
	reject := func(name, code, message string) {
		if _, seen := rejected[name]; !seen {
			rejected[name] = places.InvalidParameter{Name: name, Code: code, Message: message}
		}
	}

	values, unreadable := splitRawQuery(raw)
	for _, parameter := range unreadable {
		reject(parameter.Name, parameter.Code, parameter.Message)
	}
	for name := range values {
		if name != "limit" && name != "cursor" {
			reject(name, places.CodeUnknownParameter, "This parameter is not supported.")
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
			reject(name, places.CodeRepeated, "Send this parameter once.")
			return "", false
		}
		return given[0], true
	}

	query := places.ListQuery{Limit: places.DefaultListLimit}
	if value, present := single("limit"); present {
		if !limitPattern.MatchString(value) {
			reject("limit", places.CodeInvalidFormat, limitFormatMessage)
		} else if limit, err := strconv.Atoi(value); err != nil || limit < places.MinListLimit || limit > places.MaxListLimit {
			reject("limit", places.CodeOutOfRange, limitRangeMessage)
		} else {
			query.Limit = limit
		}
	}
	if value, present := single("cursor"); present {
		switch position, err := places.DecodeListCursor(value); {
		case utf8.RuneCountInString(value) > maxCursorLength:
			reject("cursor", places.CodeOutOfRange, fmt.Sprintf("The cursor is longer than %d characters. %s", maxCursorLength, cursorFormatMessage))
		case err != nil:
			reject("cursor", places.CodeInvalidFormat, cursorFormatMessage)
		default:
			query.After = &position
		}
	}

	problems := make([]places.InvalidParameter, 0, len(rejected))
	for _, problem := range rejected {
		problems = append(problems, problem)
	}
	slices.SortFunc(problems, func(a, b places.InvalidParameter) int { return strings.Compare(a.Name, b.Name) })
	return query, problems
}

func writeInvalidListQuery(c *gin.Context, parameters []places.InvalidParameter) {
	body := make([]invalidParameterBody, len(parameters))
	for i, parameter := range parameters {
		body[i] = invalidParameterBody{Name: parameter.Name, Code: parameter.Code, Message: parameter.Message}
	}
	httpapi.WriteProblem(c, http.StatusBadRequest, gin.H{
		"type": "urn:tripmind:problem:invalid-place-list-query", "title": "List parameters could not be accepted",
		"detail": "Correct the listed parameters and try again.", "invalidParameters": body,
	})
}
