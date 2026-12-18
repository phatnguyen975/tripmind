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
	getFn  func(ctx context.Context, actor stopfeedback.Actor, reportID string) (stopfeedback.AdminReportDetail, error)
}

func (f fakeAdminReader) List(ctx context.Context, actor stopfeedback.Actor, query stopfeedback.AdminListQuery) (stopfeedback.AdminReportPage, error) {
	return f.listFn(ctx, actor, query)
}

func (f fakeAdminReader) Get(ctx context.Context, actor stopfeedback.Actor, reportID string) (stopfeedback.AdminReportDetail, error) {
	return f.getFn(ctx, actor, reportID)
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

	for _, authCase := range []accounts.Authority{
		{AccountID: "00000000-0000-4000-8000-000000000001", Role: "member", Status: "active", AuthVersion: 1},
		{AccountID: "00000000-0000-4000-8000-000000000002", Role: "business", Status: "active", AuthVersion: 1},
		{AccountID: "00000000-0000-4000-8000-000000000003", Role: "admin", Status: "suspended", AuthVersion: 1},
		{AccountID: "00000000-0000-4000-8000-000000000004", Role: "admin", Status: "pending", AuthVersion: 1},
	} {
		deniedRouter, deniedTokens := newAdminRig(authCase, stub)
		deniedTok, err := deniedTokens.Issue(authCase.AccountID, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/admin/stop-reports", "/admin/stop-reports/8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e"} {
			req = httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Authorization", "Bearer "+deniedTok)
			rec = httptest.NewRecorder()
			deniedRouter.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("authority %+v on %s: status = %d, want 403", authCase, path, rec.Code)
			}
		}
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

func TestAdminGetStopReportContract(t *testing.T) {
	reportID := "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e"
	runID := "5a7b9c1d-3e5f-4a7b-9c1d-3e5f7a9b1c3d"
	toolName := "validate_plan"
	origin := "backend"
	argValid := true
	durMs := int64(18)
	eventNo := int64(8)
	date := "2027-01-01"
	placeID := "p015"

	router, tokens := newAdminRig(
		accounts.Authority{AccountID: "00000000-0000-4000-8000-000000000099", Role: "admin", Status: "active", AuthVersion: 1},
		fakeAdminReader{
			getFn: func(_ context.Context, _ stopfeedback.Actor, id string) (stopfeedback.AdminReportDetail, error) {
				if id != reportID {
					return stopfeedback.AdminReportDetail{}, stopfeedback.ErrReportNotFound
				}
				return stopfeedback.AdminReportDetail{
					Summary: stopfeedback.AdminReportSummary{
						ReportID:         reportID,
						ScheduleID:       "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
						Revision:         2,
						Mode:             "agent",
						Scope:            "group",
						Group:            &stopfeedback.GroupRef{GroupID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend"},
						Stop:             stopfeedback.ReportedStop{StopID: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24", DayDate: "2027-01-01", StartMinute: 540, EndMinute: 630, Place: stopfeedback.PlaceSummary{PlaceID: "p015", NameVI: "Nhà thờ Đức Bà", IndoorOutdoor: "outdoor", Available: true}},
						Reason:           stopfeedback.ReasonTooFar,
						Reporter:         stopfeedback.AdminReporter{AccountID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh"},
						ReportedAt:       time.Date(2026, 12, 18, 3, 15, 0, 0, time.UTC),
						OriginatingRunID: &runID,
					},
					RunEvidence: &stopfeedback.AgentRunEvidence{
						RunID:            runID,
						Status:           "completed",
						ToolAttemptCount: 7,
						RepairRoundsUsed: 1,
						ProcessingMs:     18420,
						ToolCalls: []stopfeedback.AgentToolCallEvidence{{
							EventNo: eventNo, StageRevision: 2, Tool: &toolName, Origin: &origin,
							ArgumentsValid: &argValid, Outcome: "succeeded",
							RecordedAt: time.Date(2026, 12, 17, 9, 12, 4, 0, time.UTC), DurationMs: &durMs,
						}},
						Repairs: []stopfeedback.AgentRepairEvidence{{
							EventNo: 9, StageRevision: 3, Round: 1, Outcome: "succeeded",
							RecordedAt: time.Date(2026, 12, 17, 9, 12, 10, 0, time.UTC),
						}},
						BlockedViolations: []stopfeedback.BlockedViolationEvidence{{
							EventNo: &eventNo, Code: "outdoorRain", Date: &date, PlaceID: &placeID,
						}},
					},
				}, nil
			},
		},
	)
	tok, err := tokens.Issue("00000000-0000-4000-8000-000000000099", 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/stop-reports/00000000-0000-4000-8000-000000000000", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown report status = %d, want 404", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/admin/stop-reports/"+reportID, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	ev := body["runEvidence"].(map[string]any)
	violations := ev["blockedViolations"].([]any)
	if ev["runId"] != runID || len(violations) != 1 {
		t.Fatalf("runEvidence = %+v", ev)
	}
	v0 := violations[0].(map[string]any)
	if stopVal, ok := v0["stopId"]; !ok || stopVal != nil {
		t.Fatalf("blockedViolations[0].stopId = %v (present=%t), want explicit null", stopVal, ok)
	}
}

func TestAdminGetManualStopReportHasNullRunEvidence(t *testing.T) {
	reportID := "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5f"
	router, tokens := newAdminRig(
		accounts.Authority{AccountID: "00000000-0000-4000-8000-000000000099", Role: "admin", Status: "active", AuthVersion: 1},
		fakeAdminReader{
			getFn: func(_ context.Context, _ stopfeedback.Actor, id string) (stopfeedback.AdminReportDetail, error) {
				return stopfeedback.AdminReportDetail{
					Summary: stopfeedback.AdminReportSummary{
						ReportID:   id,
						ScheduleID: "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
						Revision:   1,
						Mode:       "manual",
						Scope:      "individual",
						Stop:       stopfeedback.ReportedStop{StopID: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24", DayDate: "2027-01-01", StartMinute: 540, EndMinute: 630, Place: stopfeedback.PlaceSummary{PlaceID: "p015", NameVI: "Nhà thờ Đức Bà", IndoorOutdoor: "outdoor", Available: true}},
						Reason:     stopfeedback.ReasonClosed,
						Reporter:   stopfeedback.AdminReporter{AccountID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh"},
						ReportedAt: time.Date(2026, 12, 18, 3, 15, 0, 0, time.UTC),
					},
					RunEvidence: nil,
				}, nil
			},
		},
	)
	tok, err := tokens.Issue("00000000-0000-4000-8000-000000000099", 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/admin/stop-reports/"+reportID, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if orig, ok := body["originatingRunId"]; !ok || orig != nil {
		t.Fatalf("originatingRunId = %v (present=%t), want explicit null", orig, ok)
	}
	if ev, ok := body["runEvidence"]; !ok || ev != nil {
		t.Fatalf("runEvidence = %v (present=%t), want explicit null", ev, ok)
	}
}
