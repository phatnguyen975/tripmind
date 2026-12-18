package stopfeedback

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
)

// AdminListQuery captures optional filters and pagination for GET /admin/stop-reports.
type AdminListQuery struct {
	Reason     *Reason
	Mode       *string
	ScheduleID *string
	RunID      *string
	Limit      *int
	Cursor     *string
}

// ListAdminReportsParams holds validated inputs passed to AdminStore.ListAdminStopReports.
type ListAdminReportsParams struct {
	Reason     *Reason
	Mode       *string
	ScheduleID *string
	RunID      *string
	Limit      int
	After      *ReportCursor
}

// AdminReportPage holds one page of administrator stop-report summaries and an optional opaque cursor.
type AdminReportPage struct {
	Items      []AdminReportSummary
	NextCursor *string
}

// AdminStore reads administrator stop-report projections from persistence.
type AdminStore interface {
	ListAdminStopReports(ctx context.Context, params ListAdminReportsParams) (AdminReportPage, error)
	GetAdminStopReport(ctx context.Context, reportID string) (AdminReportDetail, error)
}

// AdminService validates filters, cursors, and administrator authority for stop-report inspection.
type AdminService struct {
	Store  AdminStore
	Logger *slog.Logger
}

// List returns one keyset-paginated page of stop reports across all schedules for an active administrator.
func (s AdminService) List(ctx context.Context, actor Actor, query AdminListQuery) (AdminReportPage, error) {
	if !actor.isActiveAdmin() {
		return AdminReportPage{}, ErrAdminForbidden
	}
	if query.Reason != nil && !ValidReason(*query.Reason) {
		return AdminReportPage{}, ErrInvalidQuery
	}
	if query.Mode != nil && *query.Mode != "manual" && *query.Mode != "agent" {
		return AdminReportPage{}, ErrInvalidQuery
	}
	if query.ScheduleID != nil {
		if _, err := uuid.Parse(*query.ScheduleID); err != nil {
			return AdminReportPage{}, ErrInvalidQuery
		}
	}
	if query.RunID != nil {
		if _, err := uuid.Parse(*query.RunID); err != nil {
			return AdminReportPage{}, ErrInvalidQuery
		}
	}
	limit, err := validateLimit(query.Limit)
	if err != nil {
		return AdminReportPage{}, err
	}
	after, err := validateCursor("admin", query.Cursor)
	if err != nil {
		return AdminReportPage{}, err
	}

	page, err := s.Store.ListAdminStopReports(ctx, ListAdminReportsParams{
		Reason:     query.Reason,
		Mode:       query.Mode,
		ScheduleID: query.ScheduleID,
		RunID:      query.RunID,
		Limit:      limit,
		After:      after,
	})
	if err != nil {
		return AdminReportPage{}, err
	}
	if len(page.Items) > limit {
		last := page.Items[limit-1]
		page.Items = page.Items[:limit]
		encoded := encodeCursor("admin", last.ReportedAt, last.ReportID)
		page.NextCursor = &encoded
	} else {
		page.NextCursor = nil
	}
	return page, nil
}

// Get returns a single stop report and its linked sanitized agent run evidence for an active administrator.
func (s AdminService) Get(ctx context.Context, actor Actor, reportID string) (AdminReportDetail, error) {
	if !actor.isActiveAdmin() {
		return AdminReportDetail{}, ErrAdminForbidden
	}
	if _, err := uuid.Parse(reportID); err != nil {
		return AdminReportDetail{}, ErrReportNotFound
	}
	detail, err := s.Store.GetAdminStopReport(ctx, reportID)
	if err != nil {
		return AdminReportDetail{}, err
	}
	if detail.Summary.OriginatingRunID != nil {
		logger := s.Logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.InfoContext(ctx, "admin stop report inspected",
			"reportId", detail.Summary.ReportID,
			"runId", *detail.Summary.OriginatingRunID,
		)
	}
	return detail, nil
}
