package matchingapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	matchingapi "github.com/phatnguyen975/tripmind/backend/internal/httpapi/matching"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type stubAdminReportService struct {
	listFn func(context.Context, matching.Actor, matching.AdminReportQuery) (matching.AdminMemberReportPage, error)
}

func (s stubAdminReportService) List(ctx context.Context, actor matching.Actor, query matching.AdminReportQuery) (matching.AdminMemberReportPage, error) {
	return s.listFn(ctx, actor, query)
}

func TestAdminMemberReportsEndpoint(t *testing.T) {
	adminID := "00000000-0000-0000-0000-0000000000aa"
	memberID := "00000000-0000-0000-0000-0000000000a1"
	minhID := "00000000-0000-0000-0000-0000000000a2"
	now := time.Date(2026, 12, 19, 2, 20, 0, 0, time.UTC)

	router, tokens := newTestRouter(t, matchingapi.Services{
		Authorization: accounts.Authorization{
			Store: stubAuthorityStore{accounts: map[string]accounts.Authority{
				adminID:  {AccountID: adminID, Role: "admin", Status: "active", AuthVersion: 1},
				memberID: {AccountID: memberID, Role: "member", Status: "active", AuthVersion: 1},
			}},
		},
		AdminReports: stubAdminReportService{
			listFn: func(context.Context, matching.Actor, matching.AdminReportQuery) (matching.AdminMemberReportPage, error) {
				return matching.AdminMemberReportPage{
					Items: []matching.AdminMemberReport{
						{
							ReportID:   "00000000-0000-0000-0000-000000000r01",
							Reason:     "SENTINEL_REASON_PRIVATE",
							ReportedAt: now,
							Reporter:   matching.AccountSummary{AccountID: memberID, DisplayName: "SENTINEL_NAME_LINH"},
							Reported:   matching.AccountSummary{AccountID: minhID, DisplayName: "Minh"},
						},
					},
				}, nil
			},
		},
	})
	adminToken := issueTestToken(t, tokens, adminID)
	memberToken := issueTestToken(t, tokens, memberID)

	t.Run("non-admin gets 403 and signed-out gets 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/member-reports", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("signed-out status = %d; want 401", rec.Code)
		}

		req = httptest.NewRequest(http.MethodGet, "/admin/member-reports", nil)
		req.Header.Set("Authorization", "Bearer "+memberToken)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("member status = %d; want 403", rec.Code)
		}
	})

	t.Run("rejects unsupported filter with 400 invalid-member-report-query", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/member-reports?unknown=1", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d; want 400", rec.Code)
		}
		var problem struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
			t.Fatal(err)
		}
		if problem.Type != "urn:tripmind:problem:invalid-member-report-query" {
			t.Fatalf("problem.Type = %q; want invalid-member-report-query", problem.Type)
		}
	})

	// Dropping the filter would list every report instead of the one asked for.
	t.Run("refuses an unreadable query pair", func(t *testing.T) {
		for _, query := range []string{"reportedMemberId=%zz", "reporterId=abc;", "cursor=%zz", "limit=%", "limit=1;x=1", "foo=%zz"} {
			req := httptest.NewRequest(http.MethodGet, "/admin/member-reports?"+query, nil)
			req.Header.Set("Authorization", "Bearer "+adminToken)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "urn:tripmind:problem:invalid-member-report-query") {
				t.Errorf("%s = %d %s; want 400 invalid-member-report-query", query, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("admin receives strict projection without email or interestTags and no-store", func(t *testing.T) {
		var logBuf bytes.Buffer
		prev := slog.Default()
		slog.SetDefault(slog.New(slog.NewJSONHandler(&logBuf, nil)))
		defer slog.SetDefault(prev)

		req := httptest.NewRequest(http.MethodGet, "/admin/member-reports?reportedMemberId="+minhID, nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d; want 200", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q; want no-store", got)
		}
		raw := rec.Body.String()
		if strings.Contains(raw, "email") || strings.Contains(raw, "interestTags") {
			t.Fatalf("admin response leaked restricted fields: %s", raw)
		}
		if strings.Contains(logBuf.String(), "SENTINEL_REASON_PRIVATE") || strings.Contains(logBuf.String(), "SENTINEL_NAME_LINH") {
			t.Fatalf("logs leaked sensitive sentinel values: %s", logBuf.String())
		}
	})
}
