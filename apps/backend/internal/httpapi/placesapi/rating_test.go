package placesapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

type stubRatingService struct {
	rating places.MyRating
	err    error
	calls  []struct {
		actor   places.Actor
		placeID string
		input   places.RateInput
	}
}

func (s *stubRatingService) Rate(_ context.Context, actor places.Actor, placeID string, input places.RateInput) (places.MyRating, error) {
	s.calls = append(s.calls, struct {
		actor   places.Actor
		placeID string
		input   places.RateInput
	}{actor: actor, placeID: placeID, input: input})
	if s.err != nil {
		return places.MyRating{}, s.err
	}
	if input.InputError != nil {
		return places.MyRating{}, input.InputError
	}
	return s.rating, nil
}

type stubAuthStore struct {
	authority accounts.Authority
	err       error
}

func (s stubAuthStore) FindCurrentAuthority(context.Context, string) (accounts.Authority, error) {
	return s.authority, s.err
}

func newRatingRouter(t *testing.T, auth accounts.Authorization, service PlaceRaterService) http.Handler {
	t.Helper()
	router := httpapi.NewRouter("")
	RegisterActivityRoutes(router, ActivityServices{
		Authorization: auth,
		Rate:          service,
	})
	return router
}

func memberAuth(t *testing.T, role, status string) (accounts.Authorization, string) {
	t.Helper()
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))
	token, err := tokens.Issue("00000000-0000-0000-0000-0000000000d1", 1, time.Now().UTC())
	if err != nil {
		t.Fatalf("Issue token: %v", err)
	}
	return accounts.Authorization{
		Tokens: tokens,
		Store: stubAuthStore{
			authority: accounts.Authority{
				AccountID:   "00000000-0000-0000-0000-0000000000d1",
				AuthVersion: 1,
				Role:        role,
				Status:      status,
			},
		},
	}, token
}

func putRating(handler http.Handler, path, token, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestRateMyPlaceSuccess(t *testing.T) {
	auth, token := memberAuth(t, "member", "active")
	ratedAt := time.Date(2026, 12, 8, 5, 30, 0, 0, time.UTC)
	svc := &stubRatingService{rating: places.MyRating{Stars: 4, RatedAt: ratedAt}}
	router := newRatingRouter(t, auth, svc)

	rec := putRating(router, "/places/p079/my-rating", token, "application/json", `{"stars": 4}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var payload myRatingBody
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Stars != 4 || payload.RatedAt != "2026-12-08T05:30:00Z" {
		t.Fatalf("payload = %+v", payload)
	}
	if len(svc.calls) != 1 || svc.calls[0].placeID != "p079" || svc.calls[0].input.Stars != 4 {
		t.Fatalf("unexpected service calls: %+v", svc.calls)
	}
}

func TestRateMyPlaceAccessAndFraming(t *testing.T) {
	auth, token := memberAuth(t, "member", "active")
	svc := &stubRatingService{}
	router := newRatingRouter(t, auth, svc)

	t.Run("missing token returns 401", func(t *testing.T) {
		rec := putRating(router, "/places/p079/my-rating", "", "application/json", `{"stars": 4}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("business account returns 403", func(t *testing.T) {
		bizAuth, bizToken := memberAuth(t, "business", "active")
		bizRouter := newRatingRouter(t, bizAuth, svc)
		rec := putRating(bizRouter, "/places/p079/my-rating", bizToken, "application/json", `{"stars": 4}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("unsupported media type returns 415", func(t *testing.T) {
		rec := putRating(router, "/places/p079/my-rating", token, "text/plain", `{"stars": 4}`)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("status = %d, want 415", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("malformed json returns 400", func(t *testing.T) {
		rec := putRating(router, "/places/p079/my-rating", token, "application/json", `{"stars":`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})
}

func TestRateMyPlaceValidationAndErrorOrder(t *testing.T) {
	auth, token := memberAuth(t, "member", "active")

	invalidBodies := []struct {
		name        string
		body        string
		wantPointer string
		wantCode    string
	}{
		{"zero", `{"stars": 0}`, "/stars", "invalid"},
		{"six", `{"stars": 6}`, "/stars", "invalid"},
		{"float", `{"stars": 3.5}`, "/stars", "invalid"},
		{"string", `{"stars": "4"}`, "/stars", "invalid"},
		{"bool", `{"stars": true}`, "/stars", "invalid"},
		{"null", `{"stars": null}`, "/stars", "invalid"},
		{"missing", `{}`, "/stars", "required"},
		{"non-object", `[4]`, "", "invalid"},
		{"unknown-field", `{"stars": 4, "accountId": "other"}`, "/accountId", "invalid"},
	}

	for _, tc := range invalidBodies {
		t.Run(tc.name, func(t *testing.T) {
			svc := &stubRatingService{}
			router := newRatingRouter(t, auth, svc)
			rec := putRating(router, "/places/p079/my-rating", token, "application/json", tc.body)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422; body=%s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			var problem struct {
				Type   string                      `json:"type"`
				Errors []httpapi.RequestFieldIssue `json:"errors"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("decode problem: %v", err)
			}
			if problem.Type != "urn:tripmind:problem:invalid-input" {
				t.Fatalf("type = %q, want invalid-input", problem.Type)
			}
			if len(problem.Errors) == 0 || problem.Errors[0].Pointer != tc.wantPointer || problem.Errors[0].Code != tc.wantCode {
				t.Fatalf("errors = %+v, want pointer=%q code=%q", problem.Errors, tc.wantPointer, tc.wantCode)
			}
		})
	}

	t.Run("unavailable outranks invalid stars", func(t *testing.T) {
		svc := &stubRatingService{err: places.ErrUnavailable}
		router := newRatingRouter(t, auth, svc)
		rec := putRating(router, "/places/p079/my-rating", token, "application/json", `{"stars": 0}`)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("not found outranks invalid stars", func(t *testing.T) {
		svc := &stubRatingService{err: places.ErrPlaceNotFound}
		router := newRatingRouter(t, auth, svc)
		rec := putRating(router, "/places/p999/my-rating", token, "application/json", `{"stars": 0}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("check-in required returns 409", func(t *testing.T) {
		svc := &stubRatingService{err: places.ErrCheckInRequired}
		router := newRatingRouter(t, auth, svc)
		rec := putRating(router, "/places/p002/my-rating", token, "application/json", `{"stars": 5}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		if !strings.Contains(rec.Body.String(), "urn:tripmind:problem:check-in-required") {
			t.Fatalf("unexpected problem body: %s", rec.Body.String())
		}
	})

	t.Run("unexpected error returns 500 with no-store", func(t *testing.T) {
		svc := &stubRatingService{err: errors.New("boom")}
		router := newRatingRouter(t, auth, svc)
		rec := putRating(router, "/places/p079/my-rating", token, "application/json", `{"stars": 4}`)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})
}
