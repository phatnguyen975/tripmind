package publishing

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

// Page sizes of the public feed.
const (
	DefaultFeedLimit = 20
	MinFeedLimit     = 1
	MaxFeedLimit     = 50
)

// ErrInvalidFeedQuery reports a page size outside the allowed range or a
// cursor this API did not issue for the feed.
var ErrInvalidFeedQuery = errors.New("invalid post list query")

// FeedPosition is where the next page of the feed starts: after the post with
// this publication time and identifier, in feed order.
type FeedPosition struct {
	PublishedAt time.Time
	PostID      string
}

// FeedQuery is one request for a page of the feed.
type FeedQuery struct {
	// Limit is the page size, from MinFeedLimit to MaxFeedLimit.
	Limit int
	// Cursor is the nextCursor of the previous page, or empty for the first.
	Cursor string
}

// FeedPage is one page of visible posts.
type FeedPage struct {
	Items []Post
	// NextCursor is empty on the last page.
	NextCursor string
}

// FeedStore reads the feed.
type FeedStore interface {
	// ListVisiblePosts returns at most limit visible posts after the position,
	// newest publication first and then by identifier, each with its counts and
	// the state of viewerID (empty for a signed-out reader). A nil position
	// starts at the newest post.
	ListVisiblePosts(ctx context.Context, viewerID string, after *FeedPosition, limit int) ([]Post, error)
}

// FeedReader pages through the visible posts for any reader.
type FeedReader struct {
	Store FeedStore
}

// List returns one page of the feed. viewer is the active session account, or
// nil for a signed-out reader.
//
// It reads one post more than the page size: that post is not returned, and
// its presence is what says another page follows.
func (r FeedReader) List(ctx context.Context, viewer *Actor, query FeedQuery) (FeedPage, error) {
	if query.Limit < MinFeedLimit || query.Limit > MaxFeedLimit {
		return FeedPage{}, ErrInvalidFeedQuery
	}
	var after *FeedPosition
	if query.Cursor != "" {
		position, err := DecodeFeedCursor(query.Cursor)
		if err != nil {
			return FeedPage{}, err
		}
		after = &position
	}
	if r.Store == nil {
		return FeedPage{}, errStoreNotConfigured
	}
	viewerID := ""
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	posts, err := r.Store.ListVisiblePosts(ctx, viewerID, after, query.Limit+1)
	if err != nil {
		return FeedPage{}, err
	}
	page := FeedPage{Items: []Post{}}
	for i, post := range posts {
		if i == query.Limit {
			last := posts[i-1]
			page.NextCursor = EncodeFeedCursor(FeedPosition{PublishedAt: last.PublishedAt, PostID: last.ID})
			break
		}
		page.Items = append(page.Items, post)
	}
	return page, nil
}

// feedCursorList names the feed in its cursors, so a cursor of another list is
// not a cursor of this one.
const feedCursorList = "feed"

// feedCursor is what an opaque cursor carries: the list, and the publication
// time and identifier of the last post on the page. Because it names a
// position and not an offset, a post published after the first page cannot
// shift later pages, and a post that is hidden leaves no gap. The cursor is not
// signed: a forged position can only move its sender through public posts.
type feedCursor struct {
	List   string `json:"l"`
	At     string `json:"t"`
	PostID string `json:"p"`
}

// EncodeFeedCursor returns the opaque cursor for a feed position.
func EncodeFeedCursor(position FeedPosition) string {
	raw, _ := json.Marshal(feedCursor{
		List: feedCursorList, At: position.PublishedAt.UTC().Format(time.RFC3339Nano), PostID: position.PostID,
	}) // a struct of three strings always marshals
	return base64.RawURLEncoding.EncodeToString(raw)
}

// Post times are stored with microsecond precision, so a cursor carries them
// that precisely. The bounds keep a forged position inside what PostgreSQL and
// the clock can represent.
var (
	earliestCursorTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	latestCursorTime   = time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC)
	// cursorPostID is the identifier as PostgreSQL writes it: lower case.
	cursorPostID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// DecodeFeedCursor reads a cursor from a previous page of the feed. It accepts
// only the exact form EncodeFeedCursor writes, so one position has one cursor.
func DecodeFeedCursor(raw string) (FeedPosition, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return FeedPosition{}, ErrInvalidFeedQuery
	}
	var token feedCursor
	if err := json.Unmarshal(decoded, &token); err != nil {
		return FeedPosition{}, ErrInvalidFeedQuery
	}
	at, err := time.Parse(time.RFC3339Nano, token.At)
	if err != nil || !cursorPostID.MatchString(token.PostID) ||
		!at.Equal(at.Truncate(time.Microsecond)) || at.Before(earliestCursorTime) || at.After(latestCursorTime) {
		return FeedPosition{}, ErrInvalidFeedQuery
	}
	// Reading JSON is lenient about key order and case, spacing, unknown keys
	// and trailing text, and a time has many spellings. Only the text the
	// encoder writes for this position is accepted, which also ties the cursor
	// to this list.
	position := FeedPosition{PublishedAt: at.UTC(), PostID: token.PostID}
	if EncodeFeedCursor(position) != raw {
		return FeedPosition{}, ErrInvalidFeedQuery
	}
	return position, nil
}
