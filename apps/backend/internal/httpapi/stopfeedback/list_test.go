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

type fakeLister struct {
	myPage       stopfeedback.ReportPage
	schedulePage stopfeedback.ReportPage
	err          error
}

func (f *fakeLister) ListMy(_ context.Context, _ stopfeedback.Actor, _ stopfeedback.ListMyQuery) (stopfeedback.ReportPage, error) {
	return f.myPage, f.err
}

func (f *fakeLister) ListForSchedule(_ context.Context, _ stopfeedback.Actor, _ stopfeedback.ListScheduleQuery) (stopfeedback.ReportPage, error) {
	return f.schedulePage, f.err
}

func newListRig(authority accounts.Authority, lister ReportLister) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x43}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		List:          lister,
	})
	return router, tokens
}

func TestListStopReportsContract(t *testing.T) {
	memberID := "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81"
	schedID := "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e"
	stopID := "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24"
	next := "cursor-token"

	sample := stopfeedback.TravelerReport{
		ReportID:          "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e",
		ScheduleID:        schedID,
		Revision:          1,
		IsCurrentRevision: false,
		Mode:              "agent",
		Scope:             "individual",
		Stop: stopfeedback.ReportedStop{
			StopID:      stopID,
			DayDate:     "2027-01-01",
			StartMinute: 540,
			EndMinute:   630,
			Place:       stopfeedback.PlaceSummary{PlaceID: "p015", NameVI: "Nhà thờ Đức Bà", IndoorOutdoor: "outdoor", Available: true},
		},
		Reason:      stopfeedback.ReasonTooFar,
		Reporter:    stopfeedback.Reporter{MemberID: memberID, DisplayName: "Linh"},
		IsOwnReport: true,
		ReportedAt:  time.Date(2026, time.December, 18, 3, 15, 0, 0, time.UTC),
	}

	router, tokens := newListRig(accounts.Authority{AccountID: memberID, Role: "member", Status: "active", AuthVersion: 1}, &fakeLister{
		myPage:       stopfeedback.ReportPage{Items: []stopfeedback.TravelerReport{sample}, NextCursor: &next},
		schedulePage: stopfeedback.ReportPage{Items: []stopfeedback.TravelerReport{sample}},
	})
	tok, _ := tokens.Issue(memberID, 1, time.Now())

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	t.Run("GET /stop-reports returns 200 with no-store and no provenance", func(t *testing.T) {
		rec := get("/stop-reports?reason=too_far&limit=10")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status=%d Cache-Control=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["nextCursor"] != next {
			t.Errorf("nextCursor = %v, want %q", body["nextCursor"], next)
		}
	})

	t.Run("GET /schedules/{id}/stop-reports rejects unknown/repeated/malformed query params with 400", func(t *testing.T) {
		for _, path := range []string{
			"/schedules/" + schedID + "/stop-reports?unknown=1",
			"/schedules/" + schedID + "/stop-reports?reason=closed&reason=too_far",
			"/schedules/" + schedID + "/stop-reports?limit=0",
			"/schedules/" + schedID + "/stop-reports?revision=abc",
			"/stop-reports?reason=expensive",
		} {
			rec := get(path)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("path=%s: status=%d, want 400", path, rec.Code)
			}
			var prob map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &prob)
			if prob["type"] != "urn:tripmind:problem:invalid-stop-report-query" {
				t.Errorf("path=%s: problem type=%v", path, prob["type"])
			}
		}
	})

	t.Run("business account receives 403 access-denied", func(t *testing.T) {
		r, tk := newListRig(accounts.Authority{AccountID: memberID, Role: "business", Status: "active", AuthVersion: 1}, &fakeLister{})
		t2, _ := tk.Issue(memberID, 1, time.Now())
		req := httptest.NewRequest(http.MethodGet, "/stop-reports", nil)
		req.Header.Set("Authorization", "Bearer "+t2)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("business status=%d, want 403", rec.Code)
		}
	})
}
