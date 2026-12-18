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

type authorityStub struct {
	account accounts.Authority
}

func (a authorityStub) FindCurrentAuthority(_ context.Context, _ string) (accounts.Authority, error) {
	return a.account, nil
}

type fakeSubmitter struct {
	report stopfeedback.TravelerReport
	err    error
}

func (f *fakeSubmitter) Submit(_ context.Context, _ stopfeedback.Actor, _ stopfeedback.SubmitInput) (stopfeedback.TravelerReport, error) {
	return f.report, f.err
}

func newRig(authority accounts.Authority, submitter ReportSubmitter) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		Submit:        submitter,
	})
	return router, tokens
}

func TestCreateStopReportContract(t *testing.T) {
	memberID := "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81"
	schedID := "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e"
	stopID := "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24"
	nameEN := "Saigon Notre-Dame Cathedral Basilica"

	sample := stopfeedback.TravelerReport{
		ReportID:          "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e",
		ScheduleID:        schedID,
		Revision:          1,
		IsCurrentRevision: true,
		Mode:              "agent",
		Scope:             "group",
		Group:             &stopfeedback.GroupRef{GroupID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend"},
		Stop: stopfeedback.ReportedStop{
			StopID:      stopID,
			DayDate:     "2027-01-01",
			StartMinute: 540,
			EndMinute:   630,
			Place: stopfeedback.PlaceSummary{
				PlaceID:       "p015",
				NameVI:        "Nhà thờ Đức Bà Sài Gòn",
				NameEN:        &nameEN,
				IndoorOutdoor: "outdoor",
				Available:     true,
			},
		},
		Reason:      stopfeedback.ReasonClosed,
		Reporter:    stopfeedback.Reporter{MemberID: memberID, DisplayName: "Linh"},
		IsOwnReport: true,
		ReportedAt:  time.Date(2026, time.December, 18, 3, 15, 0, 0, time.UTC),
	}

	router, tokens := newRig(accounts.Authority{AccountID: memberID, Role: "member", Status: "active", AuthVersion: 1}, &fakeSubmitter{report: sample})
	tok, err := tokens.Issue(memberID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	post := func(body string, withAuth bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/schedules/"+schedID+"/stop-reports", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if withAuth {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	t.Run("201 created omits run provenance and sets no-store", func(t *testing.T) {
		rec := post(`{"revision":1,"stopId":"`+stopID+`","reason":"closed"}`, true)
		if rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status=%d Cache-Control=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
		}
		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if _, hasRun := got["originatingRunId"]; hasRun {
			t.Error("response must omit originatingRunId")
		}
		if _, hasEvidence := got["runEvidence"]; hasEvidence {
			t.Error("response must omit runEvidence")
		}
	})

	t.Run("401 unauthenticated", func(t *testing.T) {
		rec := post(`{"revision":1,"stopId":"`+stopID+`","reason":"closed"}`, false)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status=%d, want 401", rec.Code)
		}
	})

	t.Run("422 rejects unsupported reason and unexpected note", func(t *testing.T) {
		for _, body := range []string{
			`{"revision":1,"stopId":"` + stopID + `","reason":"crowded"}`,
			`{"revision":1,"stopId":"` + stopID + `","reason":"closed","note":"bad"}`,
		} {
			rec := post(body, true)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Errorf("body=%s: status=%d, want 422", body, rec.Code)
			}
		}
	})

	t.Run("409 stale revision includes currentRevision", func(t *testing.T) {
		r, tk := newRig(accounts.Authority{AccountID: memberID, Role: "member", Status: "active", AuthVersion: 1},
			&fakeSubmitter{err: &stopfeedback.StaleRevisionError{CurrentRevision: 2}})
		t2, _ := tk.Issue(memberID, 1, time.Now())
		req := httptest.NewRequest(http.MethodPost, "/schedules/"+schedID+"/stop-reports",
			bytes.NewBufferString(`{"revision":1,"stopId":"`+stopID+`","reason":"closed"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+t2)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status=%d, want 409", rec.Code)
		}
		var prob map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &prob)
		if prob["type"] != "urn:tripmind:problem:stop-report-revision-stale" || prob["currentRevision"] != float64(2) {
			t.Errorf("problem=%v", prob)
		}
	})

	t.Run("403 non-member, 404 schedule-not-found, 409 duplicate, 415 and 400 invalid-json", func(t *testing.T) {
		for _, role := range []string{"business", "admin"} {
			r, tk := newRig(accounts.Authority{AccountID: memberID, Role: role, Status: "active", AuthVersion: 1}, &fakeSubmitter{})
			t2, _ := tk.Issue(memberID, 1, time.Now())
			req := httptest.NewRequest(http.MethodPost, "/schedules/"+schedID+"/stop-reports",
				bytes.NewBufferString(`{"revision":1,"stopId":"`+stopID+`","reason":"closed"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+t2)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("role=%s status=%d, want 403", role, rec.Code)
			}
		}

		rNotFound, tkNF := newRig(accounts.Authority{AccountID: memberID, Role: "member", Status: "active", AuthVersion: 1},
			&fakeSubmitter{err: stopfeedback.ErrScheduleNotFound})
		tNF, _ := tkNF.Issue(memberID, 1, time.Now())
		reqNF := httptest.NewRequest(http.MethodPost, "/schedules/"+schedID+"/stop-reports",
			bytes.NewBufferString(`{"revision":1,"stopId":"`+stopID+`","reason":"closed"}`))
		reqNF.Header.Set("Content-Type", "application/json")
		reqNF.Header.Set("Authorization", "Bearer "+tNF)
		recNF := httptest.NewRecorder()
		rNotFound.ServeHTTP(recNF, reqNF)
		if recNF.Code != http.StatusNotFound {
			t.Errorf("404 status=%d, want 404", recNF.Code)
		}

		rDupe, tkD := newRig(accounts.Authority{AccountID: memberID, Role: "member", Status: "active", AuthVersion: 1},
			&fakeSubmitter{err: stopfeedback.ErrDuplicateReport})
		tD, _ := tkD.Issue(memberID, 1, time.Now())
		reqD := httptest.NewRequest(http.MethodPost, "/schedules/"+schedID+"/stop-reports",
			bytes.NewBufferString(`{"revision":1,"stopId":"`+stopID+`","reason":"closed"}`))
		reqD.Header.Set("Content-Type", "application/json")
		reqD.Header.Set("Authorization", "Bearer "+tD)
		recD := httptest.NewRecorder()
		rDupe.ServeHTTP(recD, reqD)
		if recD.Code != http.StatusConflict {
			t.Errorf("duplicate status=%d, want 409", recD.Code)
		}

		req415 := httptest.NewRequest(http.MethodPost, "/schedules/"+schedID+"/stop-reports", bytes.NewBufferString(`{}`))
		req415.Header.Set("Content-Type", "text/plain")
		req415.Header.Set("Authorization", "Bearer "+tok)
		rec415 := httptest.NewRecorder()
		router.ServeHTTP(rec415, req415)
		if rec415.Code != http.StatusUnsupportedMediaType {
			t.Errorf("415 status=%d, want 415", rec415.Code)
		}

		rec400 := post(`{bad json`, true)
		if rec400.Code != http.StatusBadRequest {
			t.Errorf("400 status=%d, want 400", rec400.Code)
		}
	})
}
