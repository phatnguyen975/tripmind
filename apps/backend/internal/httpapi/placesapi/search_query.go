package placesapi

import (
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// maxCursorLength is the documented bound of the `cursor` parameter.
const maxCursorLength = 512

// maxKeywordLength is the documented bound of `q`, in characters, after its
// surrounding whitespace is removed.
const maxKeywordLength = 100

// readSearchQuery reads the documented query parameters. It never fails:
// everything it cannot accept goes to Rejected, where the operation adds its
// own checks and rejects all of them together.
func readSearchQuery(values url.Values) places.SearchQuery {
	query := places.SearchQuery{Lang: places.LangVI, Limit: places.DefaultLimit}
	rejected := map[string]places.InvalidParameter{}
	reject := func(name, code, message string) {
		if _, seen := rejected[name]; !seen {
			rejected[name] = places.InvalidParameter{Name: name, Code: code, Message: message}
		}
	}

	for name := range values {
		if !knownParameters[name] {
			reject(name, places.CodeUnknownParameter, "This parameter is not supported.")
		}
	}
	// single returns the one value of a parameter, or false after rejecting
	// a parameter that is absent or sent more than once.
	single := func(name string) (string, bool) {
		given := values[name]
		if len(given) == 0 {
			return "", false
		}
		if len(given) > 1 {
			reject(name, places.CodeRepeated, "Send this parameter once.")
			return "", false
		}
		return given[0], true
	}

	// alternatives reads a filter whose repeated values are alternatives. A
	// blank value or a value sent twice rejects the whole parameter.
	alternatives := func(name string) []string {
		var read []string
		for _, value := range values[name] {
			switch {
			case value == "":
				reject(name, places.CodeInvalidFormat, "Send a value, or leave the parameter out.")
			case slices.Contains(read, value):
				reject(name, places.CodeRepeated, "Send each value once.")
			default:
				read = append(read, value)
			}
		}
		return read
	}
	query.Types = alternatives("type")
	query.Districts = alternatives("district")
	for _, value := range alternatives("priceLevel") {
		level, err := strconv.Atoi(value)
		switch {
		case err != nil:
			reject("priceLevel", places.CodeInvalidFormat, "Send the price level as a whole number from 1 to 4.")
		case level < 1 || level > 4:
			reject("priceLevel", places.CodeOutOfRange, "Choose a price level from 1 to 4.")
		default:
			query.PriceLevels = append(query.PriceLevels, level)
		}
	}

	if value, ok := single("q"); ok {
		keyword := strings.TrimSpace(value)
		if utf8.RuneCountInString(keyword) > maxKeywordLength {
			reject("q", places.CodeTooLong, "Use at most 100 characters.")
		} else {
			query.Keyword = keyword
		}
	}
	if value, ok := single("weekday"); ok {
		weekday, known := weekdays[value]
		if !known {
			reject("weekday", places.CodeUnknownValue, "Choose a weekday from mon to sun.")
		}
		query.Weekday = weekday
	}
	if value, ok := single("time"); ok {
		match := timePattern.FindStringSubmatch(value)
		if match == nil {
			reject("time", places.CodeInvalidFormat, "Send the time as HH:MM from 00:00 to 23:59.")
		} else {
			hours, _ := strconv.Atoi(match[1])
			minutes, _ := strconv.Atoi(match[2])
			minute := hours*60 + minutes
			query.Minute = &minute
		}
	}

	if value, ok := single("lang"); ok {
		if value != places.LangVI && value != places.LangEN {
			reject("lang", places.CodeUnknownValue, "Choose vi or en.")
		} else {
			query.Lang = value
		}
	}
	if value, ok := single("limit"); ok {
		limit, err := strconv.Atoi(value)
		switch {
		case err != nil:
			reject("limit", places.CodeInvalidFormat, "Send the page size as a whole number.")
		case limit < 1 || limit > places.MaxLimit:
			reject("limit", places.CodeOutOfRange, "Choose a page size from 1 to 50.")
		default:
			query.Limit = limit
		}
	}
	if value, ok := single("cursor"); ok {
		switch {
		case value == "":
			reject("cursor", places.CodeInvalidFormat, "The cursor is not valid. Search again without it.")
		case utf8.RuneCountInString(value) > maxCursorLength:
			reject("cursor", places.CodeTooLong, "The cursor is too long. Search again without it.")
		default:
			query.Cursor = value
		}
	}

	for _, parameter := range rejected {
		query.Rejected = append(query.Rejected, parameter)
	}
	sort.Slice(query.Rejected, func(i, j int) bool { return query.Rejected[i].Name < query.Rejected[j].Name })
	return query
}

// knownParameters are the documented query parameters this package reads.
var knownParameters = map[string]bool{
	"q": true, "type": true, "district": true, "priceLevel": true, "weekday": true, "time": true, "lang": true, "limit": true, "cursor": true,
}

// weekdays maps the documented weekday names to ISO weekday numbers.
var weekdays = map[string]int{"mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6, "sun": 7}

// timePattern is the documented pattern of `time`: 00:00 to 23:59.
var timePattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)
