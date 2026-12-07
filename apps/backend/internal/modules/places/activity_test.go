package places

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeSaveStore struct {
	release    Release
	releaseErr error
	saved      []string
	savedAt    time.Time
	record     SavedRecord
	created    bool
	saveErr    error
}

func (f *fakeSaveStore) ActiveRelease(context.Context) (Release, error) {
	return f.release, f.releaseErr
}

func (f *fakeSaveStore) SaveInActiveRelease(_ context.Context, accountID, placeID string, at time.Time) (SavedRecord, bool, error) {
	f.savedAt = at
	f.saved = append(f.saved, accountID+"/"+placeID)
	return f.record, f.created, f.saveErr
}

type fixedMedia struct{}

func (fixedMedia) ImageURL(key string) string { return "https://media.example.test/" + key }

var member = Actor{AccountID: "account-1", Role: "member", Status: "active"}

func TestEligibleMemberAdmitsOnlyActiveMembers(t *testing.T) {
	for name, tc := range map[string]struct {
		actor Actor
		want  bool
	}{
		"active member":   {member, true},
		"pending member":  {Actor{AccountID: "a", Role: "member", Status: "pending_activation"}, false},
		"suspended":       {Actor{AccountID: "a", Role: "member", Status: "suspended"}, false},
		"business":        {Actor{AccountID: "a", Role: "business", Status: "active"}, false},
		"administrator":   {Actor{AccountID: "a", Role: "admin", Status: "active"}, false},
		"missing account": {Actor{Role: "member", Status: "active"}, false},
	} {
		if got := EligibleMember(tc.actor); got != tc.want {
			t.Errorf("%s: EligibleMember = %t, want %t", name, got, tc.want)
		}
	}
}

func TestSaveChecksAccessBeforeAnythingElse(t *testing.T) {
	store := &fakeSaveStore{releaseErr: ErrUnavailable}
	saver := PlaceSaver{Store: store}
	_, err := saver.Save(context.Background(), Actor{AccountID: "a", Role: "business", Status: "active"}, "p001")
	if !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("business save error = %v, want ErrAccessDenied even with no active release", err)
	}
	if len(store.saved) != 0 {
		t.Fatalf("store written for an ineligible actor: %v", store.saved)
	}
}

func TestSaveChecksTheReleaseBeforeThePlace(t *testing.T) {
	long := strings.Repeat("p", 65)
	for _, id := range []string{"", "   ", "p\x00", "p\xff", long} {
		unavailable := &fakeSaveStore{releaseErr: ErrUnavailable}
		if _, err := (PlaceSaver{Store: unavailable}).Save(context.Background(), member, id); !errors.Is(err, ErrUnavailable) {
			t.Errorf("save %q without a release = %v, want ErrUnavailable", id, err)
		}
		active := &fakeSaveStore{release: Release{ID: "r", Version: "hcm-r1"}}
		if _, err := (PlaceSaver{Store: active}).Save(context.Background(), member, id); !errors.Is(err, ErrPlaceNotFound) {
			t.Errorf("save %q with a release = %v, want ErrPlaceNotFound", id, err)
		}
		if len(unavailable.saved)+len(active.saved) != 0 {
			t.Errorf("a malformed identifier %q reached the store", id)
		}
	}
}

func TestSaveReturnsTheEntryAsAvailableWithItsImageURL(t *testing.T) {
	savedAt := time.Date(2026, 12, 8, 3, 0, 0, 123456000, time.UTC)
	english := "Sample"
	store := &fakeSaveStore{
		record: SavedRecord{
			ID: "p001", NameVI: "Mẫu", NameEN: &english, SavedAt: savedAt, TypeCode: "museum", TypeLabelVI: "Bảo tàng", District: "Quận 1",
			Image: &ImageRecord{ObjectKey: "checked-data/hcm-r1/images/p001/1.jpg", Author: "A", License: "L", SourcePageURL: "https://example.test/s"},
		},
		created: true,
	}
	now := time.Date(2026, 12, 8, 3, 0, 0, 123456789, time.UTC)
	result, err := PlaceSaver{Store: store, Media: fixedMedia{}, Now: func() time.Time { return now }}.Save(context.Background(), member, "p001")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Created || !result.Place.Available || result.Place.ID != "p001" || result.Place.Type.Code != "museum" {
		t.Fatalf("result = %+v", result)
	}
	if result.Place.PrimaryImage == nil || result.Place.PrimaryImage.URL != "https://media.example.test/checked-data/hcm-r1/images/p001/1.jpg" {
		t.Fatalf("image = %+v", result.Place.PrimaryImage)
	}
	if !result.Place.SavedAt.Equal(savedAt) {
		t.Fatalf("savedAt = %v, want the stored time %v", result.Place.SavedAt, savedAt)
	}
	// The clock reading is offered to the store at the precision PostgreSQL keeps.
	if want := now.Truncate(time.Microsecond); !store.savedAt.Equal(want) {
		t.Fatalf("store offered %v, want %v", store.savedAt, want)
	}
	if len(store.saved) != 1 || store.saved[0] != "account-1/p001" {
		t.Fatalf("store writes = %v", store.saved)
	}
}

func TestSaveWithoutMediaLeavesNoImage(t *testing.T) {
	store := &fakeSaveStore{record: SavedRecord{ID: "p001", Image: &ImageRecord{ObjectKey: "k"}}, created: true}
	result, err := PlaceSaver{Store: store}.Save(context.Background(), member, "p001")
	if err != nil || result.Place.PrimaryImage != nil {
		t.Fatalf("result = %+v, err %v; want no image without a media base URL", result, err)
	}
}

func TestSaveDoesNotMaskStoreErrors(t *testing.T) {
	boom := errors.New("database down")
	store := &fakeSaveStore{release: Release{ID: "r", Version: "v"}, saveErr: boom}
	if _, err := (PlaceSaver{Store: store}).Save(context.Background(), member, "p001"); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the store error", err)
	}
}

type fakeRemoveStore struct {
	removed []string
	err     error
}

func (f *fakeRemoveStore) RemoveSavedPlace(_ context.Context, accountID, placeID string) error {
	f.removed = append(f.removed, accountID+"/"+placeID)
	return f.err
}

func TestRemoveChecksAccessAndDeletesOnlyTheActorsEntry(t *testing.T) {
	store := &fakeRemoveStore{}
	remover := PlaceRemover{Store: store}
	for _, actor := range []Actor{
		{AccountID: "a", Role: "business", Status: "active"}, {AccountID: "a", Role: "member", Status: "suspended"},
		{AccountID: "a", Role: "admin", Status: "active"}, {Role: "member", Status: "active"},
	} {
		if err := remover.Remove(context.Background(), actor, "p001"); !errors.Is(err, ErrAccessDenied) {
			t.Errorf("remove as %+v = %v, want ErrAccessDenied", actor, err)
		}
	}
	if len(store.removed) != 0 {
		t.Fatalf("store reached for an ineligible actor: %v", store.removed)
	}
	if err := remover.Remove(context.Background(), member, "p001"); err != nil {
		t.Fatal(err)
	}
	if len(store.removed) != 1 || store.removed[0] != "account-1/p001" {
		t.Fatalf("store removals = %v, want the actor's own entry", store.removed)
	}
}

func TestRemoveSucceedsForIdentifiersNoPlaceCanHave(t *testing.T) {
	store := &fakeRemoveStore{}
	for _, id := range []string{"", "   ", "p\x00", "p\xff", strings.Repeat("p", 65)} {
		if err := (PlaceRemover{Store: store}).Remove(context.Background(), member, id); err != nil {
			t.Errorf("remove %q = %v, want success", id, err)
		}
	}
	if len(store.removed) != 0 {
		t.Fatalf("a malformed identifier reached the store: %v", store.removed)
	}
}

func TestRemoveDoesNotMaskStoreErrors(t *testing.T) {
	boom := errors.New("database down")
	if err := (PlaceRemover{Store: &fakeRemoveStore{err: boom}}).Remove(context.Background(), member, "p001"); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the store error", err)
	}
}
