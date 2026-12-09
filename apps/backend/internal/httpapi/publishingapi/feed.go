package publishingapi

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

// maxCursorLength is the contract's longest cursor.
const maxCursorLength = 512

var limitDigits = regexp.MustCompile(`^[0-9]+$`)

// feedBody is the documented page of the public feed. nextCursor is always
// present, null on the last page.
type feedBody struct {
	Items      []postBody `json:"items"`
	NextCursor *string    `json:"nextCursor"`
}

func feedResponse(page publishing.FeedPage) feedBody {
	body := feedBody{Items: make([]postBody, len(page.Items))}
	for i, post := range page.Items {
		body.Items[i] = postResponse(post)
	}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	return body
}

// registerListPosts registers GET /posts. Like the single post, it is public:
// an active session only adds each post's viewer state, and a token that is not
// valid is a signed-out read.
func registerListPosts(router *gin.Engine, auth accounts.Authorization, feed FeedLister) {
	router.GET(postsPath, httpapi.PublicAuthority(auth, setViewer), func(c *gin.Context) {
		query, ok := readFeedQuery(c.Request.URL.RawQuery)
		if !ok {
			writeInvalidFeedQuery(c)
			return
		}
		page, err := feed.List(c.Request.Context(), viewerFromContext(c), query)
		switch {
		case err == nil:
			c.JSON(http.StatusOK, feedResponse(page))
		case errors.Is(err, publishing.ErrInvalidFeedQuery):
			writeInvalidFeedQuery(c)
		default:
			slog.Error("list posts failed", "error", err)
			httpapi.WriteInternalError(c)
		}
	})
}

// readFeedQuery reads the two documented parameters from the raw query string.
// It rejects what the contract does not document, so a typo is not silently
// ignored: an unknown or repeated parameter, a limit that is not a whole number
// and a cursor that is empty or too long. The range of the limit and the
// cursor's own validity belong to the operation.
func readFeedQuery(raw string) (publishing.FeedQuery, bool) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return publishing.FeedQuery{}, false
	}
	for name, given := range values {
		if (name != "limit" && name != "cursor") || len(given) != 1 {
			return publishing.FeedQuery{}, false
		}
	}
	query := publishing.FeedQuery{Limit: publishing.DefaultFeedLimit}
	if given, present := values["limit"]; present {
		limit, err := strconv.Atoi(given[0])
		if !limitDigits.MatchString(given[0]) || err != nil {
			return publishing.FeedQuery{}, false
		}
		query.Limit = limit
	}
	if given, present := values["cursor"]; present {
		if given[0] == "" || utf8.RuneCountInString(given[0]) > maxCursorLength {
			return publishing.FeedQuery{}, false
		}
		query.Cursor = given[0]
	}
	return query, true
}

func writeInvalidFeedQuery(c *gin.Context) {
	httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-post-list-query", "The list request is not valid",
		"Reload the list and try again.")
}
