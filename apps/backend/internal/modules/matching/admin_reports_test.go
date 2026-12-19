package matching_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type fakeAdminReportStore struct {
	page matching.AdminMemberReportPage
	last matching.AdminReportFilter
	err  error
}

func (f *fakeAdminReportStore) ListAdminReports(_ context.Context, filter matching.AdminReportFilter) (matching.AdminMemberReportPage, error) {
	f.last = filter
	if f.err != nil {
		return matching.AdminMemberReportPage{}, f.err
	}
	return f.page, nil
}

func TestAdminReportService(t *testing.T) {
	admin := matching.Actor{AccountID: "00000000-0000-0000-0000-0000000000aa", Role: "admin", Status: "active"}
	member := matching.Actor{AccountID: "00000000-0000-0000-0000-0000000000a1", Role: "member", Status: "active"}

	t.Run("denies non-admin or suspended admin", func(t *testing.T) {
		svc := matching.AdminReportService{Store: &fakeAdminReportStore{}}
		if _, err := svc.List(context.Background(), member, matching.AdminReportQuery{}); !errors.Is(err, matching.ErrAccessDenied) {
			t.Fatalf("member err = %v; want ErrAccessDenied", err)
		}
		suspendedAdmin := matching.Actor{AccountID: admin.AccountID, Role: "admin", Status: "suspended"}
		if _, err := svc.List(context.Background(), suspendedAdmin, matching.AdminReportQuery{}); !errors.Is(err, matching.ErrAccessDenied) {
			t.Fatalf("suspended admin err = %v; want ErrAccessDenied", err)
		}
	})

	t.Run("validates filters, limit bounds, and cursor scope", func(t *testing.T) {
		svc := matching.AdminReportService{Store: &fakeAdminReportStore{}}
		badUUID := "not-a-uuid"
		if _, err := svc.List(context.Background(), admin, matching.AdminReportQuery{ReporterID: &badUUID}); !errors.Is(err, matching.ErrInvalidQuery) {
			t.Fatalf("bad reporterId err = %v; want ErrInvalidQuery", err)
		}
		if _, err := svc.List(context.Background(), admin, matching.AdminReportQuery{ReportedMemberID: &badUUID}); !errors.Is(err, matching.ErrInvalidQuery) {
			t.Fatalf("bad reportedMemberId err = %v; want ErrInvalidQuery", err)
		}
		badLimit := 51
		if _, err := svc.List(context.Background(), admin, matching.AdminReportQuery{Limit: &badLimit}); !errors.Is(err, matching.ErrInvalidQuery) {
			t.Fatalf("limit 51 err = %v; want ErrInvalidQuery", err)
		}
	})

	t.Run("binds cursor to filter scope and paginates", func(t *testing.T) {
		now := time.Date(2026, 12, 19, 2, 20, 0, 0, time.UTC)
		store := &fakeAdminReportStore{
			page: matching.AdminMemberReportPage{
				Items: []matching.AdminMemberReport{
					{
						ReportID:   "00000000-0000-0000-0000-000000000r01",
						Reason:     "Fake",
						ReportedAt: now,
						Reporter:   matching.AccountSummary{AccountID: member.AccountID, DisplayName: "Linh"},
						Reported:   matching.AccountSummary{AccountID: "00000000-0000-0000-0000-0000000000a2", DisplayName: "Minh"},
					},
					{
						ReportID:   "00000000-0000-0000-0000-000000000r02",
						Reason:     "Spam",
						ReportedAt: now.Add(-time.Minute),
						Reporter:   matching.AccountSummary{AccountID: member.AccountID, DisplayName: "Linh"},
						Reported:   matching.AccountSummary{AccountID: "00000000-0000-0000-0000-0000000000a2", DisplayName: "Minh"},
					},
				},
			},
		}
		svc := matching.AdminReportService{Store: store}
		limit := 1
		p1, err := svc.List(context.Background(), admin, matching.AdminReportQuery{Limit: &limit})
		if err != nil || len(p1.Items) != 1 || p1.NextCursor == nil {
			t.Fatalf("page 1 = (%+v, %v); want 1 item and NextCursor", p1, err)
		}
		// Using page 1 cursor with a different filter must be rejected as foreign cursor.
		if _, err := svc.List(context.Background(), admin, matching.AdminReportQuery{
			ReporterID: &member.AccountID,
			Cursor:     p1.NextCursor,
		}); !errors.Is(err, matching.ErrInvalidQuery) {
			t.Fatalf("foreign filter cursor err = %v; want ErrInvalidQuery", err)
		}
	})
}
