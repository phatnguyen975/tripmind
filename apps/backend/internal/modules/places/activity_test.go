package places

import (
	"context"
	"encoding/base64"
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
	saveErrs   []error // outcomes of the first calls, before saveErr applies
}

func (f *fakeSaveStore) ActiveRelease(context.Context) (Release, error) {
	return f.release, f.releaseErr
}

func (f *fakeSaveStore) SaveInActiveRelease(_ context.Context, accountID, placeID string, at time.Time) (SavedRecord, bool, error) {
	f.savedAt = at
	f.saved = append(f.saved, accountID+"/"+placeID)
	if call := len(f.saved); call <= len(f.saveErrs) {
		return SavedRecord{}, false, f.saveErrs[call-1]
	}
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

func TestSaveTriesAgainAfterLosingTheRaceWithARemoval(t *testing.T) {
	store := &fakeSaveStore{saveErrs: []error{ErrSaveRaced, ErrSaveRaced}, record: SavedRecord{ID: "p001"}, created: true}
	result, err := PlaceSaver{Store: store}.Save(context.Background(), member, "p001")
	if err != nil || !result.Created || result.Place.ID != "p001" {
		t.Fatalf("result = %+v, err %v; want the entry of the third attempt", result, err)
	}
	if len(store.saved) != 3 {
		t.Fatalf("store attempts = %d, want 3", len(store.saved))
	}
}

func TestSaveStopsTryingAtTheAttemptLimit(t *testing.T) {
	store := &fakeSaveStore{saveErr: ErrSaveRaced}
	_, err := PlaceSaver{Store: store}.Save(context.Background(), member, "p001")
	if !errors.Is(err, ErrSaveRaced) {
		t.Fatalf("err = %v, want an internal error that wraps ErrSaveRaced", err)
	}
	if len(store.saved) != maxSaveAttempts || maxSaveAttempts < 2 {
		t.Fatalf("store attempts = %d with a limit of %d, want exactly the limit and more than one", len(store.saved), maxSaveAttempts)
	}
}

func TestSaveReturnsARefusalMetOnALaterAttempt(t *testing.T) {
	for _, refusal := range []error{ErrAccessDenied, ErrUnavailable, ErrPlaceNotFound} {
		store := &fakeSaveStore{saveErrs: []error{ErrSaveRaced}, saveErr: refusal}
		_, err := PlaceSaver{Store: store}.Save(context.Background(), member, "p001")
		if !errors.Is(err, refusal) || len(store.saved) != 2 {
			t.Errorf("err = %v after %d attempts, want %v after 2", err, len(store.saved), refusal)
		}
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

// fakeListStore serves a fixed list in list order.
type fakeListStore struct {
	records []SavedRecord
	asked   []int
	after   []*ListPosition
}

func (f *fakeListStore) ListSavedPlaces(_ context.Context, _ string, after *ListPosition, limit int) ([]SavedRecord, error) {
	f.asked, f.after = append(f.asked, limit), append(f.after, after)
	var out []SavedRecord
	for _, r := range f.records {
		if after != nil {
			later := r.SavedAt.Before(after.SavedAt) || (r.SavedAt.Equal(after.SavedAt) && r.ID > after.PlaceID)
			if !later {
				continue
			}
		}
		if len(out) == limit {
			break
		}
		out = append(out, r)
	}
	return out, nil
}

func listRecords() []SavedRecord {
	at := time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)
	return []SavedRecord{
		{ID: "p003", SavedAt: at.Add(time.Hour)}, {ID: "p001", SavedAt: at}, {ID: "p002", SavedAt: at}, {ID: "p005", SavedAt: at.Add(-time.Hour)},
	}
}

func TestListPagesWithOneEntryLookahead(t *testing.T) {
	store := &fakeListStore{records: listRecords()}
	lister := PlaceLister{Store: store}
	first, err := lister.List(context.Background(), member, ListQuery{Limit: 2})
	if err != nil || len(first.Items) != 2 || first.Items[0].ID != "p003" || first.Items[1].ID != "p001" || first.NextCursor == "" {
		t.Fatalf("first page = %+v, err %v", first, err)
	}
	if store.asked[0] != 3 {
		t.Fatalf("the store was asked for %d entries, want the page size plus one", store.asked[0])
	}
	position, err := DecodeListCursor(first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	second, err := lister.List(context.Background(), member, ListQuery{Limit: 3, After: &position})
	if err != nil || len(second.Items) != 2 || second.Items[0].ID != "p002" || second.Items[1].ID != "p005" || second.NextCursor != "" {
		t.Fatalf("second page = %+v, err %v; want the remaining entries and no cursor", second, err)
	}
}

func TestListReturnsAnEmptyPageForANewMember(t *testing.T) {
	page, err := PlaceLister{Store: &fakeListStore{}}.List(context.Background(), member, ListQuery{Limit: DefaultListLimit})
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor != "" {
		t.Fatalf("page = %+v, err %v; want a non-nil empty list and no cursor", page, err)
	}
}

func TestListChecksAccessAndLimit(t *testing.T) {
	store := &fakeListStore{records: listRecords()}
	lister := PlaceLister{Store: store}
	if _, err := lister.List(context.Background(), Actor{AccountID: "a", Role: "admin", Status: "active"}, ListQuery{Limit: 20}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("administrator list = %v, want ErrAccessDenied", err)
	}
	for _, limit := range []int{0, -1, 51} {
		if _, err := lister.List(context.Background(), member, ListQuery{Limit: limit}); !errors.Is(err, ErrInvalidListQuery) {
			t.Errorf("limit %d = %v, want ErrInvalidListQuery", limit, err)
		}
	}
	if len(store.asked) != 0 {
		t.Fatalf("the store was read for a refused request: %v", store.asked)
	}
}

func TestListCursorRoundTripsAndRejectsForgeries(t *testing.T) {
	want := ListPosition{SavedAt: time.Date(2026, 12, 8, 3, 0, 0, 123456000, time.UTC), PlaceID: "p079"}
	got, err := DecodeListCursor(EncodeListCursor(want))
	if err != nil || !got.SavedAt.Equal(want.SavedAt) || got.PlaceID != want.PlaceID {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
	for name, raw := range map[string]string{
		"empty": "", "not base64": "!!!", "not json": "bm90LWpzb24", "unknown field": "eyJ0IjoiMjAyNi0xMi0wOFQwMzowMDowMFoiLCJwIjoicDEiLCJ4IjoxfQ",
	} {
		if _, err := DecodeListCursor(raw); !errors.Is(err, ErrMalformedListCursor) {
			t.Errorf("%s: err = %v, want ErrMalformedListCursor", name, err)
		}
	}
}

func TestListCursorAcceptsOnlyTheEncodedForm(t *testing.T) {
	// Each body holds a valid position, written differently from the encoder.
	for name, body := range map[string]string{
		"reordered keys":   `{"p":"p079","t":"2026-12-08T03:00:00Z"}`,
		"upper-case keys":  `{"T":"2026-12-08T03:00:00Z","P":"p079"}`,
		"inner spaces":     `{"t": "2026-12-08T03:00:00Z", "p": "p079"}`,
		"trailing space":   `{"t":"2026-12-08T03:00:00Z","p":"p079"} `,
		"trailing brace":   `{"t":"2026-12-08T03:00:00Z","p":"p079"}}`,
		"trailing bracket": `{"t":"2026-12-08T03:00:00Z","p":"p079"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			position, err := DecodeListCursor(base64.RawURLEncoding.EncodeToString([]byte(body)))
			if !errors.Is(err, ErrMalformedListCursor) {
				t.Errorf("decode %s = %+v, %v; want ErrMalformedListCursor", body, position, err)
			}
		})
	}
}
