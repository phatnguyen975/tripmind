package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/matchingsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

// ListAdminReports returns one page of immutable member reports ordered newest first.
func (m Matching) ListAdminReports(ctx context.Context, filter matching.AdminReportFilter) (matching.AdminMemberReportPage, error) {
	reporterUUID, err := parseOptionalUUID(filter.ReporterID)
	if err != nil {
		return matching.AdminMemberReportPage{}, matching.ErrInvalidQuery
	}
	reportedUUID, err := parseOptionalUUID(filter.ReportedMemberID)
	if err != nil {
		return matching.AdminMemberReportPage{}, matching.ErrInvalidQuery
	}

	var cursorAt pgtype.Timestamptz
	var cursorID pgtype.UUID
	if filter.After != nil {
		cursorAt = pgtype.Timestamptz{Time: filter.After.Timestamp.UTC(), Valid: true}
		parsed, err := parseUUID(filter.After.ID)
		if err != nil {
			return matching.AdminMemberReportPage{}, matching.ErrInvalidQuery
		}
		cursorID = parsed
	}

	rows, err := matchingsql.New(m.Pool).ListAdminMemberReports(ctx, matchingsql.ListAdminMemberReportsParams{
		ReporterID:        reporterUUID,
		ReportedAccountID: reportedUUID,
		CursorReportedAt:  cursorAt,
		CursorReportID:    cursorID,
		PageLimit:         int32(filter.Limit),
	})
	if err != nil {
		return matching.AdminMemberReportPage{}, fmt.Errorf("list admin member reports: %w", err)
	}

	items := make([]matching.AdminMemberReport, 0, len(rows))
	for _, r := range rows {
		items = append(items, matching.AdminMemberReport{
			ReportID:   formatUUID(r.ID),
			Reason:     r.Reason,
			ReportedAt: r.ReportedAt.Time.UTC(),
			Reporter: matching.AccountSummary{
				AccountID:   formatUUID(r.ReporterID),
				DisplayName: r.ReporterDisplayName,
			},
			Reported: matching.AccountSummary{
				AccountID:   formatUUID(r.ReportedAccountID),
				DisplayName: r.ReportedDisplayName,
			},
		})
	}
	return matching.AdminMemberReportPage{Items: items}, nil
}
