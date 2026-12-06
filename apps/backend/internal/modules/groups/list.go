package groups

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

const (
	// DefaultListLimit and MaxListLimit bound the page size of the group list.
	DefaultListLimit = 20
	MinListLimit     = 1
	MaxListLimit     = 50
)

// ErrInvalidListQuery reports a page size outside the allowed range.
var ErrInvalidListQuery = errors.New("invalid group list query")

// GroupSummary is a group in a member's group list.
type GroupSummary struct {
	ID          string
	Name        string
	IsOrganizer bool
	MemberCount int
}

// MemberGroup is a listed group with the time the requester joined it, which
// orders the list and positions the cursor.
type MemberGroup struct {
	GroupSummary
	JoinedAt time.Time
}

// ListPosition is where the next page starts: after the group at this join
// time and identifier in list order.
type ListPosition struct {
	JoinedAt time.Time
	GroupID  string
}

// ListStore reads one account's groups in list order.
type ListStore interface {
	// ListMemberGroups returns at most limit of the account's groups after the
	// position, most recently joined first and then by group identifier. A nil
	// position starts at the first group.
	ListMemberGroups(ctx context.Context, accountID string, after *ListPosition, limit int) ([]MemberGroup, error)
}

// ListQuery is a validated request for one page of the list.
type ListQuery struct {
	// Limit is the page size, from MinListLimit to MaxListLimit.
	Limit int
	// After is the position decoded from the previous page's cursor, or nil.
	After *ListPosition
}

// GroupPage is one page of a member's groups.
type GroupPage struct {
	Items []GroupSummary
	// NextCursor is empty on the last page.
	NextCursor string
}

// GroupList lets a member list the groups they belong to.
type GroupList struct {
	Store ListStore
}

// List returns one page of the groups the actor belongs to. It reads one row
// more than the page size: that row is not returned, and its presence is what
// says another page follows.
func (l GroupList) List(ctx context.Context, actor Actor, query ListQuery) (GroupPage, error) {
	if !Eligible(actor) {
		return GroupPage{}, ErrAccessDenied
	}
	if query.Limit < MinListLimit || query.Limit > MaxListLimit {
		return GroupPage{}, ErrInvalidListQuery
	}
	if l.Store == nil {
		return GroupPage{}, errors.New("group list store is not configured")
	}
	rows, err := l.Store.ListMemberGroups(ctx, actor.AccountID, query.After, query.Limit+1)
	if err != nil {
		return GroupPage{}, err
	}
	page := GroupPage{Items: []GroupSummary{}}
	for i, row := range rows {
		if i == query.Limit {
			last := rows[i-1]
			page.NextCursor = EncodeListCursor(ListPosition{JoinedAt: last.JoinedAt, GroupID: last.ID})
			break
		}
		page.Items = append(page.Items, row.GroupSummary)
	}
	return page, nil
}

// ErrMalformedListCursor reports a cursor this API did not issue.
var ErrMalformedListCursor = errors.New("malformed group list cursor")

// Join times are stored with microsecond precision, so a cursor carries them
// that precisely. The bounds keep a forged position inside what PostgreSQL
// and the clock can represent.
var (
	earliestCursorTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	latestCursorTime   = time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC)
)

// listCursor is what an opaque cursor carries: the join time and identifier of
// the last group on the page. Because it names a position and not an offset,
// a group joined after the first page cannot shift later pages. The cursor is
// not signed: a forged position can only move its sender within their own
// groups.
type listCursor struct {
	JoinedAt string `json:"j"`
	GroupID  string `json:"g"`
}

// EncodeListCursor returns the opaque cursor for a list position.
func EncodeListCursor(position ListPosition) string {
	raw, _ := json.Marshal(listCursor{
		JoinedAt: position.JoinedAt.UTC().Format(time.RFC3339Nano), GroupID: position.GroupID,
	}) // a struct of two strings always marshals
	return base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeListCursor reads a cursor from a previous page. It accepts only the
// exact form EncodeListCursor writes, so one position has one cursor.
func DecodeListCursor(raw string) (ListPosition, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return ListPosition{}, ErrMalformedListCursor
	}
	var token listCursor
	decoder := json.NewDecoder(bytes.NewReader(decoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&token); err != nil || decoder.More() {
		return ListPosition{}, ErrMalformedListCursor
	}
	joinedAt, err := time.Parse(time.RFC3339Nano, token.JoinedAt)
	groupID, validGroup := CanonicalGroupID(token.GroupID)
	if err != nil || !validGroup || groupID != token.GroupID ||
		joinedAt.Format(time.RFC3339Nano) != token.JoinedAt || joinedAt.Location() != time.UTC ||
		!joinedAt.Equal(joinedAt.Truncate(time.Microsecond)) ||
		joinedAt.Before(earliestCursorTime) || joinedAt.After(latestCursorTime) {
		return ListPosition{}, ErrMalformedListCursor
	}
	return ListPosition{JoinedAt: joinedAt, GroupID: groupID}, nil
}
