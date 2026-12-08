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

	periods     []OpeningPeriod
	periodsErr  error
	periodReads []string // "releaseID/placeID" of each OpeningPeriods call

	images     []ImageRecord
	imagesErr  error
	imageReads []string // "releaseID/placeID" of each PlaceImages call

	options     []PricedOption
	optionsErr  error
	optionReads []string // "releaseID/placeID" of each PricedOptions call
}

func (s *detailsStore) PricedOptions(_ context.Context, releaseID, placeID string) ([]PricedOption, error) {
	s.optionReads = append(s.optionReads, releaseID+"/"+placeID)
	return s.options, s.optionsErr
}

func (s *detailsStore) PlaceImages(_ context.Context, releaseID, placeID string) ([]ImageRecord, error) {
	s.imageReads = append(s.imageReads, releaseID+"/"+placeID)
	return s.images, s.imagesErr
}

func (s *detailsStore) OpeningPeriods(_ context.Context, releaseID, placeID string) ([]OpeningPeriod, error) {
	s.periodReads = append(s.periodReads, releaseID+"/"+placeID)
	return s.periods, s.periodsErr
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
		Location: Location{Latitude: 10.77, Longitude: 106.7, Precision: "poi"}, ListedVisitPriceVND: 60000, PriceLevel: 2, TypicalDurationMin: 90,
		Sources: []Source{{URL: "https://example.org/a", Covers: []string{"address", "hours"}}}, CheckedOn: "2026-11-24",
	}
}

func TestDetailsReadReturnsThePlaceOfTheActiveRelease(t *testing.T) {
	store := activeStore(samplePlace("p900"))

	got, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p900")
	if err != nil {
		t.Fatal(err)
	}
	want := samplePlace("p900")
	want.Release = Release{ID: "release-1", Version: "hcm-r1"}
	want.Images = []PlaceImage{} // a place without images lists none, not nil
	want.PricedOptions = []PricedOption{}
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

			_, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), id)

			if !errors.Is(err, ErrPlaceNotFound) {
				t.Fatalf("Read(%q) error = %v, want ErrPlaceNotFound", id, err)
			}
			if len(store.reads)+len(store.periodReads)+len(store.imageReads)+len(store.optionReads) != 0 {
				t.Fatalf("Read(%q) reached storage with %v, %v, %v and %v", id, store.reads, store.periodReads, store.imageReads, store.optionReads)
			}
		})
	}
}

func TestDetailsReadAcceptsAnIdentifierOfExactlyTheMaximumLength(t *testing.T) {
	id := strings.Repeat("a", 64)
	store := activeStore(samplePlace(id))

	if _, err := (DetailsReader{Store: store, Media: mediaStub{}}).Read(context.Background(), id); err != nil {
		t.Fatalf("Read of a 64-character identifier: %v", err)
	}
}

func TestDetailsReadReportsAPlaceOutsideTheActiveRelease(t *testing.T) {
	store := activeStore(samplePlace("p900"))

	_, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p999")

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

		_, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), id)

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

	_, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p900")

	if !errors.Is(err, boom) || errors.Is(err, ErrPlaceNotFound) || errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want the storage failure wrapped", err)
	}
}

func TestDetailsReadGroupsPeriodsByTheirStartingWeekdayInOpeningOrder(t *testing.T) {
	store := activeStore(samplePlace("p900"))
	// Stored in no useful order: later periods first, Sunday before Monday.
	store.periods = []OpeningPeriod{
		{Weekday: 2, OpensAt: 13 * 60, ClosesAt: 17 * 60},
		{Weekday: 7, OpensAt: 19 * 60, ClosesAt: 26 * 60},
		{Weekday: 2, OpensAt: 8 * 60, ClosesAt: 11*60 + 30},
		{Weekday: 4, OpensAt: 18 * 60, ClosesAt: 1440},
		{Weekday: 4, OpensAt: 0, ClosesAt: 2880},
		{Weekday: 1, OpensAt: 6 * 60, ClosesAt: 9 * 60},
	}

	got, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p900")
	if err != nil {
		t.Fatal(err)
	}

	want := [weekdayCount][]Period{
		{{OpensAt: 6 * 60, ClosesAt: 9 * 60}},                                            // Monday
		{{OpensAt: 8 * 60, ClosesAt: 11*60 + 30}, {OpensAt: 13 * 60, ClosesAt: 17 * 60}}, // Tuesday
		nil, // Wednesday: nothing starts here
		{{OpensAt: 0, ClosesAt: 2880}, {OpensAt: 18 * 60, ClosesAt: 1440}}, // Thursday
		nil, nil,
		{{OpensAt: 19 * 60, ClosesAt: 26 * 60}}, // Sunday stays on Sunday
	}
	if !reflect.DeepEqual(got.WeeklyHours, want) {
		t.Fatalf("WeeklyHours = %v\nwant %v", got.WeeklyHours, want)
	}
	if !reflect.DeepEqual(store.periodReads, []string{"release-1/p900"}) {
		t.Fatalf("period reads = %v, want one read scoped by the resolved release and the place", store.periodReads)
	}
}

func TestDetailsReadReportsAPlaceWithoutPeriodsAsClosedEveryDay(t *testing.T) {
	got, err := DetailsReader{Store: activeStore(samplePlace("p900")), Media: mediaStub{}}.Read(context.Background(), "p900")
	if err != nil {
		t.Fatal(err)
	}
	for day, periods := range got.WeeklyHours {
		if len(periods) != 0 {
			t.Fatalf("weekday %d lists %v, want none", day+1, periods)
		}
	}
}

func TestDetailsReadFailsOnAStoredWeekdayOutsideTheWeek(t *testing.T) {
	store := activeStore(samplePlace("p900"))
	store.periods = []OpeningPeriod{{Weekday: 0, OpensAt: 0, ClosesAt: 60}, {Weekday: 8, OpensAt: 0, ClosesAt: 60}}

	_, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p900")

	if err == nil || errors.Is(err, ErrPlaceNotFound) {
		t.Fatalf("error = %v, want a failure for a stored weekday outside 1 to 7", err)
	}
}

func TestDetailsReadReportsAPeriodReadFailure(t *testing.T) {
	boom := errors.New("connection reset")
	store := activeStore(samplePlace("p900"))
	store.periodsErr = boom

	_, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p900")

	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want the period read failure wrapped", err)
	}
}

func TestDetailsReadBuildsImageURLsInRecordedOrder(t *testing.T) {
	licenseURL := "https://creativecommons.org/licenses/by-sa/4.0/"
	store := activeStore(samplePlace("p900"))
	store.images = []ImageRecord{
		{ObjectKey: "checked-data/hcm-r1/images/p900/2.jpg", Author: "A", License: "CC BY-SA 4.0", LicenseURL: &licenseURL, SourcePageURL: "https://commons.example/2"},
		{ObjectKey: "checked-data/hcm-r1/images/p900/10.jpg", Author: "B", License: "Public domain", SourcePageURL: "https://commons.example/10"},
	}

	got, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p900")
	if err != nil {
		t.Fatal(err)
	}

	want := []PlaceImage{
		{URL: "https://media.example.test/checked-data/hcm-r1/images/p900/2.jpg", Author: "A", License: "CC BY-SA 4.0", LicenseURL: &licenseURL, SourcePageURL: "https://commons.example/2"},
		{URL: "https://media.example.test/checked-data/hcm-r1/images/p900/10.jpg", Author: "B", License: "Public domain", SourcePageURL: "https://commons.example/10"},
	}
	if !reflect.DeepEqual(got.Images, want) {
		t.Fatalf("Images = %+v, want %+v", got.Images, want)
	}
	if !reflect.DeepEqual(store.imageReads, []string{"release-1/p900"}) {
		t.Fatalf("image reads = %v, want one read scoped by the resolved release and the place", store.imageReads)
	}
}

func TestDetailsReadReportsAPlaceWithoutImagesAsAnEmptyList(t *testing.T) {
	got, err := DetailsReader{Store: activeStore(samplePlace("p900")), Media: mediaStub{}}.Read(context.Background(), "p900")
	if err != nil {
		t.Fatal(err)
	}
	if got.Images == nil || len(got.Images) != 0 {
		t.Fatalf("Images = %#v, want an empty non-nil list", got.Images)
	}
	if got.ID != "p900" {
		t.Fatalf("the other facts are lost: %+v", got)
	}
}

func TestDetailsReadReportsAnImageReadFailure(t *testing.T) {
	boom := errors.New("connection reset")
	store := activeStore(samplePlace("p900"))
	store.imagesErr = boom

	_, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p900")

	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want the image read failure wrapped", err)
	}
}

func TestDetailsReadListsTheOptionsOfThePlaceInTheOrderTheStoreGives(t *testing.T) {
	store := activeStore(samplePlace("p900"))
	store.options = []PricedOption{
		{ID: "m10", Name: "Vé trẻ em", Kind: "ticket", PriceVND: 0, VisitChargeRelation: CoversVisit},
		{ID: "m9", Name: "Nước suối", Kind: "drink", PriceVND: 15000, VisitChargeRelation: AddOn},
		{ID: "m903", Name: "Chụp ảnh", Kind: "service", PriceVND: 120000, VisitChargeRelation: Unresolved},
	}

	got, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p900")
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got.PricedOptions, store.options) {
		t.Fatalf("PricedOptions = %+v, want %+v", got.PricedOptions, store.options)
	}
	if !reflect.DeepEqual(store.optionReads, []string{"release-1/p900"}) {
		t.Fatalf("option reads = %v, want one read scoped by the resolved release and the place", store.optionReads)
	}
}

func TestDetailsReadReportsAPlaceWithoutOptionsAsAnEmptyList(t *testing.T) {
	got, err := DetailsReader{Store: activeStore(samplePlace("p900")), Media: mediaStub{}}.Read(context.Background(), "p900")
	if err != nil {
		t.Fatal(err)
	}
	if got.PricedOptions == nil || len(got.PricedOptions) != 0 {
		t.Fatalf("PricedOptions = %#v, want an empty non-nil list", got.PricedOptions)
	}
}

func TestDetailsReadReportsAnOptionReadFailure(t *testing.T) {
	boom := errors.New("connection reset")
	store := activeStore(samplePlace("p900"))
	store.optionsErr = boom

	_, err := DetailsReader{Store: store, Media: mediaStub{}}.Read(context.Background(), "p900")

	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want the option read failure wrapped", err)
	}
}
