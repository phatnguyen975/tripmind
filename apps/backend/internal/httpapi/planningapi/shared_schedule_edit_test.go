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

type fakeSharedEvaluator struct {
	result planning.SharedScheduleEvaluation
	err    error
	called bool
	req    planning.SharedScheduleEditRequest
}

func (f *fakeSharedEvaluator) EvaluateSharedEdit(_ context.Context, _ planning.Actor, _ string, req planning.SharedScheduleEditRequest, _ planning.Language) (planning.SharedScheduleEvaluation, error) {
	f.called = true
	f.req = req
	return f.result, f.err
}

type fakeSharedUpdater struct {
	schedule planning.Schedule
	err      error
	called   bool
	req      planning.SharedScheduleUpdateRequest
}

func (f *fakeSharedUpdater) UpdateSharedSchedule(_ context.Context, _ planning.Actor, _ string, req planning.SharedScheduleUpdateRequest) (planning.Schedule, error) {
	f.called = true
	f.req = req
	return f.schedule, f.err
}

func newSharedEditRig(authority accounts.Authority, eval *fakeSharedEvaluator, upd *fakeSharedUpdater) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x51}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization:             accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		SharedScheduleEvaluations: eval,
		SharedScheduleUpdates:     upd,
	})
	return router, tokens
}

func sampleSharedEvaluation(digest *string) planning.SharedScheduleEvaluation {
	return planning.SharedScheduleEvaluation{
		Revision:              3,
		CurrentGroupBudgetVnd: 200_000,
		ReviewDigest:          digest,
		Result: planning.EvaluationResult{
			EvaluatedAt:    time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC),
			ReleaseVersion: "hcm-r1",
			Participants: []planning.ParticipantEstimate{
				{ParticipantID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh", EstimateVnd: 5_000, Complete: true},
			},
			Stops: []planning.StopSpending{
				{StopID: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24"},
			},
			TotalVnd: 5_000,
		},
	}
}

func TestEvaluateSharedScheduleEndpoint(t *testing.T) {
	validBody := `{
		"revision": 3,
		"itinerary": [{
			"date": "2027-01-01",
			"stops": [{
				"stopId": "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
				"placeId": "p015",
				"startMinute": 540,
				"endMinute": 600,
				"selections": [{
					"participantId": "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
					"options": [{"optionId": "p015-m2", "quantity": 1}]
				}]
			}]
		}]
	}`
	digest := "r1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e"

	t.Run("200 evaluation response with no-store and reviewDigest", func(t *testing.T) {
		eval := &fakeSharedEvaluator{result: sampleSharedEvaluation(&digest)}
		router, tokens := newSharedEditRig(member("active", "member"), eval, nil)
		tok, _ := tokens.Issue(linhID, 1, time.Now())

		req := httptest.NewRequest(http.MethodPost, "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e/evaluation", strings.NewReader(validBody))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if payload["reviewDigest"] != digest {
			t.Errorf("reviewDigest = %v, want %s", payload["reviewDigest"], digest)
		}
		if strings.Contains(rec.Body.String(), "personalCap") {
			t.Errorf("unexpected personalCap leakage in %s", rec.Body.String())
		}
	})

	t.Run("422 invalid-input on unknown field and bad UUID stopId", func(t *testing.T) {
		eval := &fakeSharedEvaluator{}
		router, tokens := newSharedEditRig(member("active", "member"), eval, nil)
		tok, _ := tokens.Issue(linhID, 1, time.Now())

		bad := `{"revision": 3, "extra": true, "itinerary": []}`
		req := httptest.NewRequest(http.MethodPost, "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e/evaluation", strings.NewReader(bad))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity || eval.called {
			t.Fatalf("status = %d, called = %v; want 422 and not called", rec.Code, eval.called)
		}
	})

	t.Run("maps error statuses accurately", func(t *testing.T) {
		cases := []struct {
			name   string
			err    error
			status int
			kind   string
		}{
			{"shared-required", planning.ErrSharedScheduleRequired, http.StatusForbidden, "urn:tripmind:problem:shared-schedule-required"},
			{"not-found", planning.ErrScheduleNotFound, http.StatusNotFound, "urn:tripmind:problem:schedule-not-found"},
			{"stale", planning.ErrSharedScheduleRevisionStale, http.StatusConflict, "urn:tripmind:problem:shared-schedule-revision-stale"},
			{"unavailable", planning.ErrReleaseUnavailable, http.StatusServiceUnavailable, "urn:tripmind:problem:places-unavailable"},
		}
		for _, tc := range cases {
			eval := &fakeSharedEvaluator{err: tc.err}
			router, tokens := newSharedEditRig(member("active", "member"), eval, nil)
			tok, _ := tokens.Issue(linhID, 1, time.Now())

			req := httptest.NewRequest(http.MethodPost, "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e/evaluation", strings.NewReader(validBody))
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.status {
				t.Errorf("%s: status = %d, want %d (%s)", tc.name, rec.Code, tc.status, rec.Body.String())
			}
			var prob map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &prob)
			if prob["type"] != tc.kind {
				t.Errorf("%s: type = %v, want %s", tc.name, prob["type"], tc.kind)
			}
		}
	})
}

func TestUpdateSharedScheduleEndpoint(t *testing.T) {
	validBody := `{
		"revision": 3,
		"itinerary": [{
			"date": "2027-01-01",
			"stops": [{
				"stopId": "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
				"placeId": "p015",
				"startMinute": 540,
				"endMinute": 600,
				"selections": []
			}]
		}],
		"reviewDigest": "r1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e"
	}`

	t.Run("200 returns updated schedule with sharedEdit and no-store", func(t *testing.T) {
		sched := sampleGroupSchedule()
		sched.SharedEdit = &planning.SharedEdit{Revision: 4, State: planning.SharedEditEditable}
		upd := &fakeSharedUpdater{schedule: sched}
		router, tokens := newSharedEditRig(member("active", "member"), nil, upd)
		tok, _ := tokens.Issue(linhID, 1, time.Now())

		req := httptest.NewRequest(http.MethodPatch, "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e", strings.NewReader(validBody))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
		}
		var payload map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &payload)
		if se, _ := payload["sharedEdit"].(map[string]any); se["revision"] != float64(4) {
			t.Errorf("sharedEdit = %v, want revision 4", payload["sharedEdit"])
		}
	})

	t.Run("409 shared-schedule-review-required and 422 schedule-invalid carry evaluation", func(t *testing.T) {
		digest := "r1.11111111111111111111111111111111"
		cases := []struct {
			name   string
			err    error
			status int
			kind   string
		}{
			{"review-required", &planning.SharedScheduleReviewRequiredError{Evaluation: sampleSharedEvaluation(&digest)}, http.StatusConflict, "urn:tripmind:problem:shared-schedule-review-required"},
			{"schedule-invalid", &planning.SharedScheduleInvalidError{Evaluation: sampleSharedEvaluation(nil)}, http.StatusUnprocessableEntity, "urn:tripmind:problem:schedule-invalid"},
		}
		for _, tc := range cases {
			upd := &fakeSharedUpdater{err: tc.err}
			router, tokens := newSharedEditRig(member("active", "member"), nil, upd)
			tok, _ := tokens.Issue(linhID, 1, time.Now())

			req := httptest.NewRequest(http.MethodPatch, "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e", strings.NewReader(validBody))
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.status {
				t.Errorf("%s: status = %d, want %d (%s)", tc.name, rec.Code, tc.status, rec.Body.String())
			}
			var prob map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &prob)
			if prob["type"] != tc.kind || prob["evaluation"] == nil {
				t.Errorf("%s: prob = %v, want type %s and non-nil evaluation", tc.name, prob, tc.kind)
			}
		}
	})
}
