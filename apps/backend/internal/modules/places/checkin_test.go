package places

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeCheckInStore struct {
	releaseErr error
	asked      []string
	at         time.Time
	visit      Visit
	newVisit   bool
	err        error
}

func (f *fakeCheckInStore) ActiveRelease(context.Context) (Release, error) {
	return Release{ID: "r", Version: "hcm-r1"}, f.releaseErr
}

func (f *fakeCheckInStore) CheckInActiveRelease(_ context.Context, accountID, placeID string, at time.Time) (Visit, bool, error) {
	f.asked, f.at = append(f.asked, accountID+"/"+placeID), at
	return f.visit, f.newVisit, f.err
}

func TestCheckInChecksAccessBeforeAnythingElse(t *testing.T) {
	store := &fakeCheckInStore{releaseErr: ErrUnavailable}
	_, err := CheckInRecorder{Store: store}.CheckIn(context.Background(), Actor{AccountID: "a", Role: "business", Status: "active"}, "p001")
	if !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("business check-in error = %v, want ErrAccessDenied even with no active release", err)
	}
	if len(store.asked) != 0 {
		t.Fatalf("store written for an ineligible actor: %v", store.asked)
	}
}

func TestCheckInChecksTheReleaseBeforeThePlace(t *testing.T) {
	for _, id := range []string{"", "   ", "p\x00", "p\xff", strings.Repeat("p", 65)} {
		unavailable := &fakeCheckInStore{releaseErr: ErrUnavailable}
		if _, err := (CheckInRecorder{Store: unavailable}).CheckIn(context.Background(), member, id); !errors.Is(err, ErrUnavailable) {
			t.Errorf("check in at %q without a release = %v, want ErrUnavailable", id, err)
		}
		active := &fakeCheckInStore{}
		if _, err := (CheckInRecorder{Store: active}).CheckIn(context.Background(), member, id); !errors.Is(err, ErrPlaceNotFound) {
			t.Errorf("check in at %q with a release = %v, want ErrPlaceNotFound", id, err)
		}
		if len(unavailable.asked)+len(active.asked) != 0 {
			t.Errorf("a malformed identifier %q reached the store", id)
		}
	}
}

func TestCheckInOffersTheServerTimeAndReturnsTheStoredVisit(t *testing.T) {
	stored := Visit{CheckedInAt: time.Date(2026, 12, 8, 4, 0, 0, 123456000, time.UTC), LocalDate: "2026-12-08", VisitCount: 3}
	store := &fakeCheckInStore{visit: stored, newVisit: true}
	now := time.Date(2026, 12, 8, 4, 0, 0, 123456789, time.UTC)
	result, err := CheckInRecorder{Store: store, Now: func() time.Time { return now }}.CheckIn(context.Background(), member, "p001")
	if err != nil || result != (CheckInResult{Visit: stored, NewVisit: true}) {
		t.Fatalf("result = %+v, err %v; want the stored visit as a new one", result, err)
	}
	// The clock reading is offered to the store at the precision PostgreSQL keeps.
	if want := now.Truncate(time.Microsecond); !store.at.Equal(want) {
		t.Fatalf("store offered %v, want %v", store.at, want)
	}
	if len(store.asked) != 1 || store.asked[0] != "account-1/p001" {
		t.Fatalf("store writes = %v", store.asked)
	}
}

func TestCheckInDoesNotMaskStoreErrors(t *testing.T) {
	for _, failure := range []error{errors.New("database down"), ErrAccessDenied, ErrUnavailable, ErrPlaceNotFound} {
		_, err := CheckInRecorder{Store: &fakeCheckInStore{err: failure}}.CheckIn(context.Background(), member, "p001")
		if !errors.Is(err, failure) {
			t.Errorf("err = %v, want the store error %v", err, failure)
		}
	}
}
