package placesapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

type stubMyActivityService struct {
	activity places.PlaceActivity
	err      error
	calls    []struct {
		actor   places.Actor
		placeID string
	}
}

func (s *stubMyActivityService) Read(_ context.Context, actor places.Actor, placeID string) (places.PlaceActivity, error) {
	s.calls = append(s.calls, struct {
		actor   places.Actor
		placeID string
	}{actor: actor, placeID: placeID})
	return s.activity, s.err
}

func newMyActivityRouter(t *testing.T, auth accounts.Authorization, svc PlaceActivityReaderService) http.Handler {
	t.Helper()
	router := httpapi.NewRouter("")
	RegisterActivityRoutes(router, ActivityServices{
		Authorization: auth,
		MyActivity:    svc,
	})
	return router
}

func getMyActivity(handler http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestGetMyPlaceActivitySuccess(t *testing.T) {
	auth, token := memberAuth(t, "member", "active")
	savedAt := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	lastCheckIn := time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC)
	ratedAt := time.Date(2026, 12, 8, 5, 30, 0, 0, time.UTC)

	svc := &stubMyActivityService{
		activity: places.PlaceActivity{
			PlaceID:         "p002",
			Available:       true,
			SavedAt:         &savedAt,
			VisitCount:      2,
			LastCheckedInAt: &lastCheckIn,
			CheckedInToday:  true,
			MyRating:        &places.MyRating{Stars: 4, RatedAt: ratedAt},
			CanRate:         true,
		},
	}
	router := newMyActivityRouter(t, auth, svc)

	rec := getMyActivity(router, "/places/p002/my-activity", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var payload myActivityBody
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.PlaceID != "p002" || !payload.Available || payload.VisitCount != 2 || !payload.CheckedInToday || !payload.CanRate {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.SavedAt == nil || *payload.SavedAt != "2026-12-01T01:00:00Z" {
		t.Fatalf("savedAt = %v", payload.SavedAt)
	}
	if payload.LastCheckedInAt == nil || *payload.LastCheckedInAt != "2026-12-08T04:00:00Z" {
		t.Fatalf("lastCheckedInAt = %v", payload.LastCheckedInAt)
	}
	if payload.MyRating == nil || payload.MyRating.Stars != 4 || payload.MyRating.RatedAt != "2026-12-08T05:30:00Z" {
		t.Fatalf("myRating = %+v", payload.MyRating)
	}
}

func TestGetMyPlaceActivityAccessAndErrors(t *testing.T) {
	auth, token := memberAuth(t, "member", "active")

	t.Run("signed out returns 401", func(t *testing.T) {
		router := newMyActivityRouter(t, auth, &stubMyActivityService{})
		rec := getMyActivity(router, "/places/p002/my-activity", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("business account returns 403", func(t *testing.T) {
		bizAuth, bizToken := memberAuth(t, "business", "active")
		router := newMyActivityRouter(t, bizAuth, &stubMyActivityService{})
		rec := getMyActivity(router, "/places/p002/my-activity", bizToken)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("not found returns 404 with no-store", func(t *testing.T) {
		router := newMyActivityRouter(t, auth, &stubMyActivityService{err: places.ErrPlaceNotFound})
		rec := getMyActivity(router, "/places/p999/my-activity", token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("unexpected error returns 500 with no-store", func(t *testing.T) {
		router := newMyActivityRouter(t, auth, &stubMyActivityService{err: errors.New("boom")})
		rec := getMyActivity(router, "/places/p002/my-activity", token)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})
}
