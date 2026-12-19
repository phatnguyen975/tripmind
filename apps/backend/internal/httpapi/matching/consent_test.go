package matchingapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	matchingapi "github.com/phatnguyen975/tripmind/backend/internal/httpapi/matching"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type stubConsentService struct {
	getFn    func(context.Context, matching.Actor) (matching.ConsentState, error)
	optInFn  func(context.Context, matching.Actor) (matching.ConsentState, error)
	optOutFn func(context.Context, matching.Actor) (matching.ConsentState, error)
}

func (s stubConsentService) Get(ctx context.Context, actor matching.Actor) (matching.ConsentState, error) {
	return s.getFn(ctx, actor)
}

func (s stubConsentService) OptIn(ctx context.Context, actor matching.Actor) (matching.ConsentState, error) {
	return s.optInFn(ctx, actor)
}

func (s stubConsentService) OptOut(ctx context.Context, actor matching.Actor) (matching.ConsentState, error) {
	return s.optOutFn(ctx, actor)
}

func TestConsentEndpoints(t *testing.T) {
	memberID := "00000000-0000-0000-0000-0000000000a1"
	businessID := "00000000-0000-0000-0000-0000000000a2"
	suspendedID := "00000000-0000-0000-0000-0000000000a3"

	now := time.Date(2026, 12, 19, 2, 0, 0, 0, time.UTC)
	router, tokens := newTestRouter(t, matchingapi.Services{
		Authorization: accounts.Authorization{
			Store: stubAuthorityStore{accounts: map[string]accounts.Authority{
				memberID:    {AccountID: memberID, Role: "member", Status: "active", AuthVersion: 1},
				businessID:  {AccountID: businessID, Role: "business", Status: "active", AuthVersion: 1},
				suspendedID: {AccountID: suspendedID, Role: "member", Status: "suspended", AuthVersion: 1},
			}},
		},
		Consent: stubConsentService{
			getFn: func(context.Context, matching.Actor) (matching.ConsentState, error) {
				return matching.ConsentState{OptedIn: true, OptedInAt: &now, HasInterests: true}, nil
			},
			optInFn: func(context.Context, matching.Actor) (matching.ConsentState, error) {
				return matching.ConsentState{}, matching.ErrInterestsRequired
			},
			optOutFn: func(context.Context, matching.Actor) (matching.ConsentState, error) {
				return matching.ConsentState{OptedIn: false, OptedInAt: nil, HasInterests: true}, nil
			},
		},
	})

	memberToken := issueTestToken(t, tokens, memberID)
	businessToken := issueTestToken(t, tokens, businessID)
	suspendedToken := issueTestToken(t, tokens, suspendedID)

	t.Run("signed-out caller gets 401 with no-store", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/matching/consent", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d; want 401", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q; want no-store", got)
		}
	})

	t.Run("business and suspended callers get 403", func(t *testing.T) {
		for _, tok := range []string{businessToken, suspendedToken} {
			req := httptest.NewRequest(http.MethodPut, "/matching/consent", nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d; want 403", rec.Code)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q; want no-store", got)
			}
		}
	})

	t.Run("GET /matching/consent returns 200 projection and no-store", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/matching/consent", nil)
		req.Header.Set("Authorization", "Bearer "+memberToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d; want 200", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q; want no-store", got)
		}
		var body struct {
			OptedIn      bool    `json:"optedIn"`
			OptedInAt    *string `json:"optedInAt"`
			HasInterests bool    `json:"hasInterests"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if !body.OptedIn || body.OptedInAt == nil || !body.HasInterests {
			t.Fatalf("unexpected body: %+v", body)
		}
	})

	t.Run("PUT /matching/consent maps ErrInterestsRequired to 409 matching-interests-required", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/matching/consent", nil)
		req.Header.Set("Authorization", "Bearer "+memberToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d; want 409", rec.Code)
		}
		var problem struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
			t.Fatal(err)
		}
		if problem.Type != "urn:tripmind:problem:matching-interests-required" {
			t.Fatalf("problem.Type = %q; want matching-interests-required", problem.Type)
		}
	})

	t.Run("DELETE /matching/consent returns 200 with optedIn false", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/matching/consent", nil)
		req.Header.Set("Authorization", "Bearer "+memberToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d; want 200", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q; want no-store", got)
		}
	})
}
