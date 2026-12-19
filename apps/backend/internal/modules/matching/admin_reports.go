package matching

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// AccountSummary identifies an account in administrator member-report projections
// without exposing email addresses or interest tags.
type AccountSummary struct {
	AccountID   string
	DisplayName string
}

// AdminMemberReport represents one immutable member report in administrator listings.
type AdminMemberReport struct {
	ReportID   string
	Reason     string
	ReportedAt time.Time
	Reporter   AccountSummary
	Reported   AccountSummary
}

// AdminMemberReportPage is one page of administrator member reports.
type AdminMemberReportPage struct {
	Items      []AdminMemberReport
	NextCursor *string
}

// AdminReportQuery holds unvalidated query parameters for listing member reports.
type AdminReportQuery struct {
	ReporterID       *string
	ReportedMemberID *string
	Limit            *int
	Cursor           *string
}

// AdminReportFilter holds validated filter and pagination parameters.
type AdminReportFilter struct {
	ReporterID       *string
	ReportedMemberID *string
	Limit            int
	After            *KeysetCursor
}

// AdminReportStore reads immutable member reports for administrators.
type AdminReportStore interface {
	ListAdminReports(ctx context.Context, filter AdminReportFilter) (AdminMemberReportPage, error)
}

// AdminReportService provides read-only administrator access to member reports.
type AdminReportService struct {
	Store AdminReportStore
}

// List returns one page of member reports ordered newest first.
func (s AdminReportService) List(ctx context.Context, actor Actor, query AdminReportQuery) (AdminMemberReportPage, error) {
	if !actor.IsActiveAdmin() {
		return AdminMemberReportPage{}, ErrAccessDenied
	}

	var reporterID, reportedID *string
	if query.ReporterID != nil {
		parsed, err := uuid.Parse(*query.ReporterID)
		if err != nil {
			return AdminMemberReportPage{}, ErrInvalidQuery
		}
		v := parsed.String()
		reporterID = &v
	}
	if query.ReportedMemberID != nil {
		parsed, err := uuid.Parse(*query.ReportedMemberID)
		if err != nil {
			return AdminMemberReportPage{}, ErrInvalidQuery
		}
		v := parsed.String()
		reportedID = &v
	}

	limit := defaultPageLimit
	if query.Limit != nil {
		if *query.Limit < 1 || *query.Limit > maxPageLimit {
			return AdminMemberReportPage{}, ErrInvalidQuery
		}
		limit = *query.Limit
	}

	scope := adminReportsScope(reporterID, reportedID)
	after, err := validateCursor(scope, query.Cursor)
	if err != nil {
		return AdminMemberReportPage{}, err
	}

	page, err := s.Store.ListAdminReports(ctx, AdminReportFilter{
		ReporterID:       reporterID,
		ReportedMemberID: reportedID,
		Limit:            limit + 1,
		After:            after,
	})
	if err != nil {
		return AdminMemberReportPage{}, err
	}
	if page.Items == nil {
		page.Items = []AdminMemberReport{}
	}
	if len(page.Items) > limit {
		last := page.Items[limit-1]
		token := encodeCursor(scope, last.ReportedAt, last.ReportID)
		page.Items = page.Items[:limit]
		page.NextCursor = &token
	}
	return page, nil
}

func adminReportsScope(reporterID, reportedID *string) string {
	r1, r2 := "", ""
	if reporterID != nil {
		r1 = *reporterID
	}
	if reportedID != nil {
		r2 = *reportedID
	}
	return fmt.Sprintf("admin-reports:%s:%s", r1, r2)
}
