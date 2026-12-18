package planningapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type fakeViewer struct {
	schedule planning.Schedule
	err      error
}

func (f *fakeViewer) View(context.Context, planning.Actor, string, planning.Language) (planning.Schedule, error) {
	return f.schedule, f.err
}

type fakeSaver struct {
	outcome planning.SaveOutcome
	err     error
}

func (f *fakeSaver) Save(context.Context, planning.Actor, planning.SaveRequest) (planning.SaveOutcome, error) {
	return f.outcome, f.err
}

func sampleGroupSchedule() planning.Schedule {
	nameEN := "Nguyen Hue"
	return planning.Schedule{
		ID:                    "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
		SharedEdit:            &planning.SharedEdit{Revision: 4, State: planning.SharedEditEditable},
		Mode:                  planning.ManualMode,
		Scope:                 planning.GroupTrip,
		Group:                 &planning.StartedGroup{ID: listedGroupID, Name: "Saigon Weekend"},
		CreatorDisplayName:    "Minh",
		SavedAt:               time.Date(2026, time.December, 7, 3, 10, 0, 0, time.UTC),
		ReleaseVersion:        "hcm-r1",
		Days:                  []planning.TripDay{{Date: planning.NewLocalDate(2027, time.January, 1), OpensAtMinute: 480, ClosesAtMinute: 1260}},
		StartingPlace:         planning.PlaceView{ID: "p017", NameVI: "Phố đi bộ", NameEN: &nameEN, Outdoor: true, Available: true},
		Participants:          []planning.ScheduleParticipant{{ID: linhID, DisplayName: "Linh", EstimateVnd: 5000}},
		Itinerary:             []planning.ItineraryDayView{},
		TotalVnd:              5000,
		BudgetAtAcceptanceVnd: 200000,
		Warnings:              []planning.ScheduleWarning{},
		BudgetStatus: &planning.BudgetStatus{
			State:                 planning.WithinLimits,
			CurrentGroupBudgetVnd: 200000,
			ExceededLimits:        []planning.LimitKind{},
			ParticipantsOverCap:   []planning.ParticipantID{},
		},
	}
}

func newScheduleRig(authority accounts.Authority, viewer ScheduleViewer, saver ScheduleSaver) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		ScheduleViews: viewer,
		Schedules:     saver,
	})
	return router, tokens
}

func TestViewScheduleSerializesSharedEditForGroupAndOmitsForIndividual(t *testing.T) {
	groupSched := sampleGroupSchedule()
	indivSched := sampleGroupSchedule()
	indivSched.SharedEdit = nil
	indivSched.Scope = planning.IndividualTrip
	indivSched.Group = nil
	indivSched.BudgetStatus = nil

	viewer := &fakeViewer{schedule: groupSched}
	router, tokens := newScheduleRig(member("active", "member"), viewer, nil)

	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/schedules/"+groupSched.ID, nil)
		tok, err := tokens.Issue(linhID, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	rec := send()
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("group GET = %d (Cache-Control=%q): %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	sharedEdit, ok := got["sharedEdit"].(map[string]any)
	if !ok || sharedEdit["revision"] != float64(4) || sharedEdit["state"] != "editable" {
		t.Errorf("sharedEdit = %v, want {revision:4 state:editable}", got["sharedEdit"])
	}
	if got["revision"] != float64(4) {
		t.Errorf("group revision = %v, want 4", got["revision"])
	}

	viewer.schedule = indivSched
	rec2 := send()
	if rec2.Code != http.StatusOK {
		t.Fatalf("individual GET = %d: %s", rec2.Code, rec2.Body.String())
	}
	var gotIndiv map[string]any
	if err := json.Unmarshal(rec2.Body.Bytes(), &gotIndiv); err != nil {
		t.Fatal(err)
	}
	if _, exists := gotIndiv["sharedEdit"]; exists {
		t.Errorf("individual schedule must omit sharedEdit, got %v", gotIndiv["sharedEdit"])
	}
	if gotIndiv["revision"] != float64(1) {
		t.Errorf("individual revision = %v, want 1", gotIndiv["revision"])
	}
}

func TestViewScheduleEnforcesAccessDenials(t *testing.T) {
	viewer := &fakeViewer{err: planning.ErrScheduleNotFound}
	router, tokens := newScheduleRig(member("active", "member"), viewer, nil)

	unauthReq := httptest.NewRequest(http.MethodGet, "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e", nil)
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Errorf("unauth status = %d, want 401", unauthRec.Code)
	}

	tok, err := tokens.Issue(linhID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	notFoundReq := httptest.NewRequest(http.MethodGet, "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e", nil)
	notFoundReq.Header.Set("Authorization", "Bearer "+tok)
	notFoundRec := httptest.NewRecorder()
	router.ServeHTTP(notFoundRec, notFoundReq)
	if notFoundRec.Code != http.StatusNotFound || !strings.Contains(notFoundRec.Body.String(), "schedule-not-found") {
		t.Errorf("not-found = %d %s, want 404 schedule-not-found", notFoundRec.Code, notFoundRec.Body.String())
	}

	bizRouter, bizTokens := newScheduleRig(member("active", "business"), viewer, nil)
	bizTok, err := bizTokens.Issue(linhID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	bizReq := httptest.NewRequest(http.MethodGet, "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e", nil)
	bizReq.Header.Set("Authorization", "Bearer "+bizTok)
	bizRec := httptest.NewRecorder()
	bizRouter.ServeHTTP(bizRec, bizReq)
	if bizRec.Code != http.StatusForbidden {
		t.Errorf("business status = %d, want 403", bizRec.Code)
	}
}

func TestSaveReplaySerializesSharedEditForGroup(t *testing.T) {
	saver := &fakeSaver{outcome: planning.SaveOutcome{Schedule: sampleGroupSchedule(), Replayed: true}}
	router, tokens := newScheduleRig(member("active", "member"), nil, saver)
	tok, err := tokens.Issue(linhID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	body := `{"sessionId":"3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13","inputRevision":1,"draftRevision":1,"estimateDigest":"e1.abc"}`
	req := httptest.NewRequest(http.MethodPost, "/schedules", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Idempotency-Key", "save-key-replay-http-0001")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("replay POST = %d (Cache-Control=%q): %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if sharedEdit, ok := got["sharedEdit"].(map[string]any); !ok || sharedEdit["revision"] != float64(4) {
		t.Errorf("replay sharedEdit = %v, want revision 4", got["sharedEdit"])
	}
}
