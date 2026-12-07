package places_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

type stubRateStore struct {
	release       places.Release
	releaseErr    error
	placeErr      error
	rated         places.MyRating
	rateErr       error
	checkCalled   bool
	rateCalled    bool
	lastAccountID string
	lastPlaceID   string
	lastStars     int
	lastRatedAt   time.Time
}

func (s *stubRateStore) ActiveRelease(context.Context) (places.Release, error) {
	return s.release, s.releaseErr
}

func (s *stubRateStore) CheckActivePlace(_ context.Context, accountID, placeID string) error {
	s.checkCalled = true
	s.lastAccountID = accountID
	s.lastPlaceID = placeID
	return s.placeErr
}

func (s *stubRateStore) RateInActiveRelease(_ context.Context, accountID, placeID string, stars int, ratedAt time.Time) (places.MyRating, error) {
	s.rateCalled = true
	s.lastAccountID = accountID
	s.lastPlaceID = placeID
	s.lastStars = stars
	s.lastRatedAt = ratedAt
	return s.rated, s.rateErr
}

func TestPlaceRaterRateSuccess(t *testing.T) {
	now := time.Date(2026, 12, 8, 5, 30, 0, 123456789, time.FixedZone("+07", 7*3600))
	wantAt := now.UTC().Truncate(time.Microsecond)
	store := &stubRateStore{
		rated: places.MyRating{Stars: 4, RatedAt: wantAt},
	}
	rater := places.PlaceRater{Store: store, Now: func() time.Time { return now }}
	actor := places.Actor{AccountID: "member-1", Role: "member", Status: "active"}

	got, err := rater.Rate(context.Background(), actor, "p079", places.RateInput{Stars: 4})
	if err != nil {
		t.Fatalf("Rate: %v", err)
	}
	if !store.rateCalled {
		t.Fatal("RateInActiveRelease was not called")
	}
	if store.lastAccountID != "member-1" || store.lastPlaceID != "p079" || store.lastStars != 4 {
		t.Fatalf("unexpected store args: account=%q place=%q stars=%d", store.lastAccountID, store.lastPlaceID, store.lastStars)
	}
	if !store.lastRatedAt.Equal(wantAt) {
		t.Fatalf("ratedAt = %v, want %v", store.lastRatedAt, wantAt)
	}
	if got.Stars != 4 || !got.RatedAt.Equal(wantAt) {
		t.Fatalf("got = %+v, want stars=4 ratedAt=%v", got, wantAt)
	}
}

func TestPlaceRaterRejectsIneligibleActors(t *testing.T) {
	actors := []places.Actor{
		{},
		{AccountID: "m1", Role: "member", Status: "pending_activation"},
		{AccountID: "m1", Role: "member", Status: "suspended"},
		{AccountID: "b1", Role: "business", Status: "active"},
		{AccountID: "a1", Role: "admin", Status: "active"},
	}
	for _, actor := range actors {
		store := &stubRateStore{}
		rater := places.PlaceRater{Store: store}
		_, err := rater.Rate(context.Background(), actor, "p079", places.RateInput{Stars: 4})
		if !errors.Is(err, places.ErrAccessDenied) {
			t.Fatalf("actor %+v: got %v, want ErrAccessDenied", actor, err)
		}
		if store.rateCalled || store.checkCalled {
			t.Fatalf("actor %+v: store should not be called", actor)
		}
	}
}

func TestPlaceRaterCheckOrderForInvalidInputAndUnstorablePlace(t *testing.T) {
	actor := places.Actor{AccountID: "member-1", Role: "member", Status: "active"}
	sentinelInputErr := errors.New("input error")

	t.Run("unstorable place checks active release first", func(t *testing.T) {
		store := &stubRateStore{releaseErr: places.ErrUnavailable}
		rater := places.PlaceRater{Store: store}
		_, err := rater.Rate(context.Background(), actor, "", places.RateInput{Stars: 0, InputError: sentinelInputErr})
		if !errors.Is(err, places.ErrUnavailable) {
			t.Fatalf("got %v, want ErrUnavailable", err)
		}
		if store.rateCalled || store.checkCalled {
			t.Fatal("write or place check should not run for unstorable place")
		}
	})

	t.Run("unstorable place returns not found when release is active", func(t *testing.T) {
		store := &stubRateStore{release: places.Release{ID: "rel-1", Version: "hcm-r1"}}
		rater := places.PlaceRater{Store: store}
		_, err := rater.Rate(context.Background(), actor, strings.Repeat("p", 65), places.RateInput{Stars: 0, InputError: sentinelInputErr})
		if !errors.Is(err, places.ErrPlaceNotFound) {
			t.Fatalf("got %v, want ErrPlaceNotFound", err)
		}
	})

	t.Run("invalid input checks active release and place before returning input error", func(t *testing.T) {
		store := &stubRateStore{placeErr: places.ErrPlaceNotFound}
		rater := places.PlaceRater{Store: store}
		_, err := rater.Rate(context.Background(), actor, "p999", places.RateInput{Stars: 0, InputError: sentinelInputErr})
		if !errors.Is(err, places.ErrPlaceNotFound) {
			t.Fatalf("got %v, want ErrPlaceNotFound", err)
		}
		if !store.checkCalled || store.rateCalled {
			t.Fatalf("expected CheckActivePlace only, got check=%v rate=%v", store.checkCalled, store.rateCalled)
		}
	})

	t.Run("invalid input returns input error when place is active", func(t *testing.T) {
		store := &stubRateStore{}
		rater := places.PlaceRater{Store: store}
		_, err := rater.Rate(context.Background(), actor, "p079", places.RateInput{Stars: 0, InputError: sentinelInputErr})
		if !errors.Is(err, sentinelInputErr) {
			t.Fatalf("got %v, want sentinelInputErr", err)
		}
		if !store.checkCalled || store.rateCalled {
			t.Fatalf("expected CheckActivePlace only, got check=%v rate=%v", store.checkCalled, store.rateCalled)
		}
	})

	t.Run("out of range stars without InputError returns ErrInvalidRating after place check", func(t *testing.T) {
		for _, stars := range []int{0, 6, -1} {
			store := &stubRateStore{}
			rater := places.PlaceRater{Store: store}
			_, err := rater.Rate(context.Background(), actor, "p079", places.RateInput{Stars: stars})
			if !errors.Is(err, places.ErrInvalidRating) {
				t.Fatalf("stars=%d: got %v, want ErrInvalidRating", stars, err)
			}
			if !store.checkCalled || store.rateCalled {
				t.Fatalf("stars=%d: expected CheckActivePlace only", stars)
			}
		}
	})
}

func TestPlaceRaterPropagatesCheckInRequired(t *testing.T) {
	actor := places.Actor{AccountID: "member-1", Role: "member", Status: "active"}
	store := &stubRateStore{rateErr: places.ErrCheckInRequired}
	rater := places.PlaceRater{Store: store}

	_, err := rater.Rate(context.Background(), actor, "p002", places.RateInput{Stars: 5})
	if !errors.Is(err, places.ErrCheckInRequired) {
		t.Fatalf("got %v, want ErrCheckInRequired", err)
	}
}
