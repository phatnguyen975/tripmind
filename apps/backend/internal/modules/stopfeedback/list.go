package stopfeedback

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	defaultListLimit = 20
	maxListLimit     = 50
)

// ListMyQuery captures optional filters and pagination for GET /stop-reports.
type ListMyQuery struct {
	Reason *Reason
	Limit  *int
	Cursor *string
}

// ListScheduleQuery captures optional filters and pagination for GET /schedules/{scheduleId}/stop-reports.
type ListScheduleQuery struct {
	ScheduleID string
	Reason     *Reason
	StopID     *string
	Revision   *int64
	Limit      *int
	Cursor     *string
}

// ReportCursor identifies a keyset position (reportedAt DESC, reportId DESC) bound to one list scope.
type ReportCursor struct {
	ReportedAt time.Time
	ReportID   string
}

// ListMyReportsParams holds validated inputs passed to ListStore.ListMyStopReports.
type ListMyReportsParams struct {
	Actor  Actor
	Reason *Reason
	Limit  int
	After  *ReportCursor
}

// ListScheduleReportsParams holds validated inputs passed to ListStore.ListScheduleStopReports.
type ListScheduleReportsParams struct {
	Actor      Actor
	ScheduleID string
	Reason     *Reason
	StopID     *string
	Revision   *int64
	Limit      int
	After      *ReportCursor
}

// ReportPage holds one page of traveler stop reports and an optional opaque cursor.
type ReportPage struct {
	Items      []TravelerReport
	NextCursor *string
}

// ListStore reads authorized traveler stop-report pages from persistence.
type ListStore interface {
	ListMyStopReports(ctx context.Context, params ListMyReportsParams) (ReportPage, error)
	ListScheduleStopReports(ctx context.Context, params ListScheduleReportsParams) (ReportPage, error)
}

// Lister validates filters, cursors, and actor authority for traveler stop-report lists.
type Lister struct {
	Store ListStore
}

// ListMy returns one page of the authenticated member's own reports across currently accessible schedules.
func (l Lister) ListMy(ctx context.Context, actor Actor, query ListMyQuery) (ReportPage, error) {
	if !actor.isActiveMember() {
		return ReportPage{}, ErrForbidden
	}
	if query.Reason != nil && !ValidReason(*query.Reason) {
		return ReportPage{}, ErrInvalidQuery
	}
	limit, err := validateLimit(query.Limit)
	if err != nil {
		return ReportPage{}, err
	}
	after, err := validateCursor("my", query.Cursor)
	if err != nil {
		return ReportPage{}, err
	}

	page, err := l.Store.ListMyStopReports(ctx, ListMyReportsParams{
		Actor:  actor,
		Reason: query.Reason,
		Limit:  limit,
		After:  after,
	})
	if err != nil {
		return ReportPage{}, err
	}
	return withEncodedCursor("my", limit, page), nil
}

// ListForSchedule returns one page of stop reports for an accessible saved schedule.
func (l Lister) ListForSchedule(ctx context.Context, actor Actor, query ListScheduleQuery) (ReportPage, error) {
	if !actor.isActiveMember() {
		return ReportPage{}, ErrForbidden
	}
	if query.Reason != nil && !ValidReason(*query.Reason) {
		return ReportPage{}, ErrInvalidQuery
	}
	if query.StopID != nil {
		if _, err := uuid.Parse(*query.StopID); err != nil {
			return ReportPage{}, ErrInvalidQuery
		}
	}
	if query.Revision != nil && *query.Revision <= 0 {
		return ReportPage{}, ErrInvalidQuery
	}
	limit, err := validateLimit(query.Limit)
	if err != nil {
		return ReportPage{}, err
	}
	scopeKey := "schedule:" + query.ScheduleID
	after, err := validateCursor(scopeKey, query.Cursor)
	if err != nil {
		return ReportPage{}, err
	}
	if _, err := uuid.Parse(query.ScheduleID); err != nil {
		return ReportPage{}, ErrScheduleNotFound
	}

	page, err := l.Store.ListScheduleStopReports(ctx, ListScheduleReportsParams{
		Actor:      actor,
		ScheduleID: query.ScheduleID,
		Reason:     query.Reason,
		StopID:     query.StopID,
		Revision:   query.Revision,
		Limit:      limit,
		After:      after,
	})
	if err != nil {
		return ReportPage{}, err
	}
	return withEncodedCursor(scopeKey, limit, page), nil
}

func validateLimit(limit *int) (int, error) {
	if limit == nil {
		return defaultListLimit, nil
	}
	if *limit < 1 || *limit > maxListLimit {
		return 0, ErrInvalidQuery
	}
	return *limit, nil
}

type cursorPayload struct {
	Scope      string `json:"s"`
	ReportedAt int64  `json:"t"`
	ReportID   string `json:"i"`
}

func encodeCursor(scope string, reportedAt time.Time, reportID string) string {
	raw, _ := json.Marshal(cursorPayload{
		Scope:      scope,
		ReportedAt: reportedAt.UTC().UnixNano(),
		ReportID:   reportID,
	})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func validateCursor(expectedScope string, raw *string) (*ReportCursor, error) {
	if raw == nil {
		return nil, nil
	}
	if strings.TrimSpace(*raw) == "" || len(*raw) > 512 {
		return nil, ErrInvalidQuery
	}
	decoded, err := base64.RawURLEncoding.DecodeString(*raw)
	if err != nil {
		return nil, ErrInvalidQuery
	}
	var payload cursorPayload
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return nil, ErrInvalidQuery
	}
	if payload.Scope != expectedScope || payload.ReportedAt <= 0 {
		return nil, ErrInvalidQuery
	}
	if _, err := uuid.Parse(payload.ReportID); err != nil {
		return nil, ErrInvalidQuery
	}
	return &ReportCursor{
		ReportedAt: time.Unix(0, payload.ReportedAt).UTC(),
		ReportID:   payload.ReportID,
	}, nil
}

func withEncodedCursor(scope string, limit int, page ReportPage) ReportPage {
	if page.Items == nil {
		page.Items = []TravelerReport{}
	}
	if len(page.Items) > limit {
		last := page.Items[limit-1]
		token := encodeCursor(scope, last.ReportedAt, last.ReportID)
		page.Items = page.Items[:limit]
		page.NextCursor = &token
	}
	return page
}
