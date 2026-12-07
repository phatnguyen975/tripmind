package places_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

type stubActivityReadStore struct {
	activity      places.PlaceActivity
	err           error
	called        bool
	lastAccountID string
	lastPlaceID   string
	lastNow       time.Time
}

func (s *stubActivityReadStore) ReadPlaceActivity(_ context.Context, accountID, placeID string, now time.Time) (places.PlaceActivity, error) {
	s.called = true
	s.lastAccountID = accountID
	s.lastPlaceID = placeID
	s.lastNow = now
	return s.activity, s.err
}

func TestPlaceActivityReaderSuccess(t *testing.T) {
	now := time.Date(2026, 12, 8, 16, 59, 0, 500, time.FixedZone("+07", 7*3600))
	wantNow := now.UTC().Truncate(time.Microsecond)
	savedAt := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	lastCheckIn := time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC)

	store := &stubActivityReadStore{
		activity: places.PlaceActivity{
			PlaceID:         "p002",
			Available:       true,
			SavedAt:         &savedAt,
			VisitCount:      2,
			LastCheckedInAt: &lastCheckIn,
			CheckedInToday:  true,
		},
	}
	reader := places.PlaceActivityReader{Store: store, Now: func() time.Time { return now }}
	actor := places.Actor{AccountID: "member-1", Role: "member", Status: "active"}

	got, err := reader.Read(context.Background(), actor, "p002")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !store.called || store.lastAccountID != "member-1" || store.lastPlaceID != "p002" || !store.lastNow.Equal(wantNow) {
		t.Fatalf("unexpected store args: called=%v acct=%q place=%q now=%v", store.called, store.lastAccountID, store.lastPlaceID, store.lastNow)
	}
	if !got.CanRate {
		t.Fatal("CanRate = false, want true when available and visitCount > 0")
	}
}

func TestPlaceActivityReaderCanRateRules(t *testing.T) {
	actor := places.Actor{AccountID: "member-1", Role: "member", Status: "active"}

	t.Run("available with zero visits cannot rate", func(t *testing.T) {
		store := &stubActivityReadStore{
			activity: places.PlaceActivity{PlaceID: "p002", Available: true, VisitCount: 0},
		}
		got, err := (places.PlaceActivityReader{Store: store}).Read(context.Background(), actor, "p002")
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		if got.CanRate {
			t.Fatal("CanRate = true, want false when visitCount == 0")
		}
	})

	t.Run("unavailable with visits cannot rate", func(t *testing.T) {
		store := &stubActivityReadStore{
			activity: places.PlaceActivity{PlaceID: "p019", Available: false, VisitCount: 2},
		}
		got, err := (places.PlaceActivityReader{Store: store}).Read(context.Background(), actor, "p019")
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		if got.CanRate {
			t.Fatal("CanRate = true, want false when place is unavailable")
		}
	})
}

func TestPlaceActivityReaderRejectsIneligibleAndUnstorable(t *testing.T) {
	for _, actor := range []places.Actor{
		{},
		{AccountID: "m1", Role: "member", Status: "suspended"},
		{AccountID: "b1", Role: "business", Status: "active"},
		{AccountID: "a1", Role: "admin", Status: "active"},
	} {
		store := &stubActivityReadStore{}
		_, err := (places.PlaceActivityReader{Store: store}).Read(context.Background(), actor, "p002")
		if !errors.Is(err, places.ErrAccessDenied) {
			t.Fatalf("actor %+v: got %v, want ErrAccessDenied", actor, err)
		}
		if store.called {
			t.Fatalf("actor %+v: store should not be called", actor)
		}
	}

	store := &stubActivityReadStore{}
	actor := places.Actor{AccountID: "m1", Role: "member", Status: "active"}
	_, err := (places.PlaceActivityReader{Store: store}).Read(context.Background(), actor, strings.Repeat("p", 65))
	if !errors.Is(err, places.ErrPlaceNotFound) {
		t.Fatalf("got %v, want ErrPlaceNotFound", err)
	}
	if store.called {
		t.Fatal("store should not be called for unstorable place ID")
	}
}
