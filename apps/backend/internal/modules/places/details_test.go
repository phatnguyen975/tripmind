package places

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// detailsStore is a controlled store that records every read.
type detailsStore struct {
	release    Release
	releaseErr error
	found      map[string]PlaceDetails // by place ID
	readErr    error
	reads      []string // "releaseID/placeID" of each PlaceFacts call
}

func (s *detailsStore) ActiveRelease(context.Context) (Release, error) {
	return s.release, s.releaseErr
}

func (s *detailsStore) PlaceFacts(_ context.Context, releaseID, placeID string) (PlaceDetails, error) {
	s.reads = append(s.reads, releaseID+"/"+placeID)
	if s.readErr != nil {
		return PlaceDetails{}, s.readErr
	}
	details, ok := s.found[placeID]
	if !ok {
		return PlaceDetails{}, ErrPlaceNotFound
	}
	return details, nil
}

func activeStore(places ...PlaceDetails) *detailsStore {
	store := &detailsStore{release: Release{ID: "release-1", Version: "hcm-r1"}, found: map[string]PlaceDetails{}}
	for _, place := range places {
		store.found[place.ID] = place
	}
	return store
}

func samplePlace(id string) PlaceDetails {
	english := "Sample Fine Arts Museum"
	return PlaceDetails{
		ID: id, NameVI: "Bảo tàng Mỹ thuật Mẫu", NameEN: &english,
		Type: PlaceType{Code: "museum", LabelVI: "Bảo tàng"}, District: "Quận 1",
		Address: "1 Đường Mẫu", Description: "Bảo tàng mẫu.",
		Location: Location{Latitude: 10.77, Longitude: 106.7, Precision: "poi"}, ListedVisitPriceVND: 60000, PriceLevel: 2,
		Sources: []Source{{URL: "https://example.org/a", Covers: []string{"address", "hours"}}}, CheckedOn: "2026-11-24",
	}
}

func TestDetailsReadReturnsThePlaceOfTheActiveRelease(t *testing.T) {
	store := activeStore(samplePlace("p900"))

	got, err := DetailsReader{Store: store}.Read(context.Background(), "p900")
	if err != nil {
		t.Fatal(err)
	}
	want := samplePlace("p900")
	want.Release = Release{ID: "release-1", Version: "hcm-r1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Read = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(store.reads, []string{"release-1/p900"}) {
		t.Fatalf("reads = %v, want one read scoped by the resolved release and the place", store.reads)
	}
}

// The identifiers that no place can have are not found, and none of them is
// sent to storage, where PostgreSQL would reject some of them.
func TestDetailsReadTreatsAnUnstorableIdentifierAsNotFound(t *testing.T) {
	for name, id := range map[string]string{
		"empty":              "",
		"only spaces":        "   ",
		"only whitespace":    " \t\n",
		"NUL":                "\x00",
		"NUL inside":         "a\x00b",
		"invalid UTF-8":      "\xff",
		"truncated UTF-8":    "p\xe1\xbb",
		"65 characters":      strings.Repeat("a", 65),
		"65 wide characters": strings.Repeat("ế", 65),
	} {
		t.Run(name, func(t *testing.T) {
			store := activeStore(samplePlace("p900"))

			_, err := DetailsReader{Store: store}.Read(context.Background(), id)

			if !errors.Is(err, ErrPlaceNotFound) {
				t.Fatalf("Read(%q) error = %v, want ErrPlaceNotFound", id, err)
			}
			if len(store.reads) != 0 {
				t.Fatalf("Read(%q) reached storage with %v", id, store.reads)
			}
		})
	}
}

func TestDetailsReadAcceptsAnIdentifierOfExactlyTheMaximumLength(t *testing.T) {
	id := strings.Repeat("a", 64)
	store := activeStore(samplePlace(id))

	if _, err := (DetailsReader{Store: store}).Read(context.Background(), id); err != nil {
		t.Fatalf("Read of a 64-character identifier: %v", err)
	}
}

func TestDetailsReadReportsAPlaceOutsideTheActiveRelease(t *testing.T) {
	store := activeStore(samplePlace("p900"))

	_, err := DetailsReader{Store: store}.Read(context.Background(), "p999")

	if !errors.Is(err, ErrPlaceNotFound) {
		t.Fatalf("error = %v, want ErrPlaceNotFound", err)
	}
	if !reflect.DeepEqual(store.reads, []string{"release-1/p999"}) {
		t.Fatalf("reads = %v, want the lookup scoped by the active release", store.reads)
	}
}

// No active release is unavailable for every identifier, valid or not, and
// the place is never read.
func TestDetailsReadWithoutAnActiveReleaseIsUnavailableForAnyIdentifier(t *testing.T) {
	for _, id := range []string{"p002", "p999", "", "\x00", "\xff", strings.Repeat("a", 65), "  "} {
		store := activeStore(samplePlace("p002"))
		store.releaseErr = ErrUnavailable

		_, err := DetailsReader{Store: store}.Read(context.Background(), id)

		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Read(%q) error = %v, want ErrUnavailable", id, err)
		}
		if len(store.reads) != 0 {
			t.Fatalf("Read(%q) read a place with no active release: %v", id, store.reads)
		}
	}
}

func TestDetailsReadReportsAStorageFailureWithoutMakingItNotFound(t *testing.T) {
	boom := errors.New("connection reset")
	store := activeStore(samplePlace("p900"))
	store.readErr = boom

	_, err := DetailsReader{Store: store}.Read(context.Background(), "p900")

	if !errors.Is(err, boom) || errors.Is(err, ErrPlaceNotFound) || errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want the storage failure wrapped", err)
	}
}
