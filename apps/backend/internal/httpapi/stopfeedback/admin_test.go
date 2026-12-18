package stopfeedbackapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

type fakeAdminReader struct {
	listFn func(ctx context.Context, actor stopfeedback.Actor, query stopfeedback.AdminListQuery) (stopfeedback.AdminReportPage, error)
}

func (f fakeAdminReader) List(ctx context.Context, actor stopfeedback.Actor, query stopfeedback.AdminListQuery) (stopfeedback.AdminReportPage, error) {
	return f.listFn(ctx, actor, query)
}

func newAdminRig(authority accounts.Authority, admin AdminReportReader) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{
			Tokens: tokens,
			Store:  authorityStub{account: authority},
		},
		Admin: admin,
	})
	return router, tokens
}

func TestAdminListStopReportsAccessAndErrors(t *testing.T) {
	stub := fakeAdminReader{
		listFn: func(context.Context, stopfeedback.Actor, stopfeedback.AdminListQuery) (stopfeedback.AdminReportPage, error) {
			return stopfeedback.AdminReportPage{}, nil
		},
	}

	router, _ := newAdminRig(accounts.Authority{AccountID: "00000000-0000-4000-8000-000000000099", Role: "admin", Status: "active"}, stub)
	req := httptest.NewRequest(http.MethodGet, "/admin/stop-reports", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
	}

	memberRouter, memberTokens := newAdminRig(accounts.Authority{AccountID: "00000000-0000-4000-8000-000000000001", Role: "member", Status: "active", AuthVersion: 1}, stub)
	memberTok, err := memberTokens.Issue("00000000-0000-4000-8000-000000000001", 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/admin/stop-reports", nil)
	req.Header.Set("Authorization", "Bearer "+memberTok)
	rec = httptest.NewRecorder()
	memberRouter.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("member status = %d, want 403", rec.Code)
	}

	adminRouter, adminTokens := newAdminRig(accounts.Authority{AccountID: "00000000-0000-4000-8000-000000000099", Role: "admin", Status: "active", AuthVersion: 1}, stub)
	adminTok, err := adminTokens.Issue("00000000-0000-4000-8000-000000000099", 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, rawQuery := range []string{
		"?unknown=1",
		"?mode=auto",
		"?scheduleId=bad-uuid",
		"?runId=bad-uuid",
		"?reason=other",
		"?mode=agent&mode=manual",
		"?limit=0",
	} {
		req = httptest.NewRequest(http.MethodGet, "/admin/stop-reports"+rawQuery, nil)
		req.Header.Set("Authorization", "Bearer "+adminTok)
		rec = httptest.NewRecorder()
		adminRouter.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("query %s status = %d, want 400", rawQuery, rec.Code)
		}
	}
}

func TestAdminListStopReportsSuccessContract(t *testing.T) {
	runID := "5a7b9c1d-3e5f-4a7b-9c1d-3e5f7a9b1c3d"
	router, tokens := newAdminRig(
		accounts.Authority{AccountID: "00000000-0000-4000-8000-000000000099", Role: "admin", Status: "active", AuthVersion: 1},
		fakeAdminReader{
			listFn: func(_ context.Context, _ stopfeedback.Actor, query stopfeedback.AdminListQuery) (stopfeedback.AdminReportPage, error) {
				if query.Mode == nil || *query.Mode != "agent" || query.RunID == nil || *query.RunID != runID {
					t.Fatalf("unexpected query = %+v", query)
				}
				return stopfeedback.AdminReportPage{
					Items: []stopfeedback.AdminReportSummary{{
						ReportID:          "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e",
						ScheduleID:        "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
						Revision:          2,
						IsCurrentRevision: true,
						Mode:              "agent",
						Scope:             "group",
						Group:             &stopfeedback.GroupRef{GroupID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend"},
						Stop: stopfeedback.ReportedStop{
							StopID:      "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
							DayDate:     "2027-01-01",
							StartMinute: 540,
							EndMinute:   630,
							Place:       stopfeedback.PlaceSummary{PlaceID: "p015", NameVI: "Nhà thờ Đức Bà", IndoorOutdoor: "outdoor", Available: true},
						},
						Reason:           stopfeedback.ReasonTooFar,
						Reporter:         stopfeedback.AdminReporter{AccountID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh"},
						ReportedAt:       time.Date(2026, 12, 18, 3, 15, 0, 0, time.UTC),
						OriginatingRunID: &runID,
					}},
				}, nil
			},
		},
	)
	tok, err := tokens.Issue("00000000-0000-4000-8000-000000000099", 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/stop-reports?mode=agent&runId="+runID, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	items := body["items"].([]any)
	first := items[0].(map[string]any)
	if first["originatingRunId"] != runID {
		t.Fatalf("originatingRunId = %v, want %s", first["originatingRunId"], runID)
	}
	if _, hasOwn := first["isOwnReport"]; hasOwn {
		t.Fatalf("admin summary must not include isOwnReport: %+v", first)
	}
	reporter := first["reporter"].(map[string]any)
	if reporter["accountId"] != "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81" {
		t.Fatalf("reporter = %+v, want accountId", reporter)
	}
}
