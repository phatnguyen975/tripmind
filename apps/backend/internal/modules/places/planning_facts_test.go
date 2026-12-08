package places

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

// factsStore is a controlled planning store holding one active release and an
// older one. It records every read.
type factsStore struct {
	release    Release
	releaseErr error

	places   map[string]PlanningPlaceRecord // active release, by place ID
	options  map[string]PlanningOption      // active release, by option ID
	legs     []TravelRecord                 // active release
	retiredP map[string]RetiredPlace        // older releases, by place ID
	retiredO map[string]RetiredOption       // older releases, by option ID

	failOn string // method name that returns an error
	reads  []string
}

var errStore = errors.New("store failed")

func (s *factsStore) ActiveRelease(context.Context) (Release, error) {
	s.reads = append(s.reads, "ActiveRelease")
	return s.release, s.releaseErr
}

func (s *factsStore) record(method, releaseID string, ids []string) error {
	s.reads = append(s.reads, method+":"+releaseID+":"+join(ids))
	if s.failOn == method {
		return errStore
	}
	return nil
}

func join(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}

func (s *factsStore) PlanningPlaces(_ context.Context, releaseID string, ids []string) ([]PlanningPlaceRecord, error) {
	if err := s.record("PlanningPlaces", releaseID, ids); err != nil {
		return nil, err
	}
	var out []PlanningPlaceRecord
	for _, id := range ids {
		if rec, ok := s.places[id]; ok {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (s *factsStore) PlanningOptions(_ context.Context, releaseID string, ids []string) ([]PlanningOption, error) {
	if err := s.record("PlanningOptions", releaseID, ids); err != nil {
		return nil, err
	}
	var out []PlanningOption
	for _, id := range ids {
		if opt, ok := s.options[id]; ok {
			out = append(out, opt)
		}
	}
	return out, nil
}

func (s *factsStore) TravelLegs(_ context.Context, releaseID string, ids []string) ([]TravelRecord, error) {
	if err := s.record("TravelLegs", releaseID, ids); err != nil {
		return nil, err
	}
	var out []TravelRecord
	for _, leg := range s.legs {
		if slices.Contains(ids, leg.From) && slices.Contains(ids, leg.To) {
			out = append(out, leg)
		}
	}
	return out, nil
}

func (s *factsStore) RetiredPlaces(_ context.Context, releaseID string, ids []string) ([]RetiredPlace, error) {
	if err := s.record("RetiredPlaces", releaseID, ids); err != nil {
		return nil, err
	}
	var out []RetiredPlace
	for _, id := range ids {
		if place, ok := s.retiredP[id]; ok {
			out = append(out, place)
		}
	}
	return out, nil
}

func (s *factsStore) RetiredOptions(_ context.Context, releaseID string, ids []string) ([]RetiredOption, error) {
	if err := s.record("RetiredOptions", releaseID, ids); err != nil {
		return nil, err
	}
	var out []RetiredOption
	for _, id := range ids {
		if opt, ok := s.retiredO[id]; ok {
			out = append(out, opt)
		}
	}
	return out, nil
}

func english(name string) *string { return &name }

func newFactsStore() *factsStore {
	return &factsStore{
		release: Release{ID: "release-2", Version: "hcm-r2"},
		places: map[string]PlanningPlaceRecord{
			"p001": {Place: PlanningPlace{ID: "p001", NameVI: "Bảo tàng", NameEN: english("Museum"), TypicalDurationMin: 120},
				Periods: []OpeningPeriod{{Weekday: 2, OpensAt: 480, ClosesAt: 1020}, {Weekday: 2, OpensAt: 0, ClosesAt: 60}}},
			"p015": {Place: PlanningPlace{ID: "p015", NameVI: "Chợ", Outdoor: true, TypicalDurationMin: 30}},
			"p002": {Place: PlanningPlace{ID: "p002", NameVI: "Nhà hát"}},
		},
		options: map[string]PlanningOption{
			"p001-m1": {ID: "p001-m1", PlaceID: "p001", Name: "Vé", PriceVND: 40000, VisitChargeRelation: CoversVisit},
			"p015-m2": {ID: "p015-m2", PlaceID: "p015", Name: "Nước", PriceVND: 15000, VisitChargeRelation: AddOn},
		},
		legs: []TravelRecord{
			{From: "p001", To: "p015", Minutes: 7}, {From: "p015", To: "p001", Minutes: 9},
			{From: "p001", To: "p001"}, {From: "p002", To: "p001", Minutes: 11},
		},
		retiredP: map[string]RetiredPlace{"p900": {ID: "p900", NameVI: "Nơi cũ", NameEN: english("Old place")}},
		retiredO: map[string]RetiredOption{"p002-m2": {ID: "p002-m2", PlaceID: "p002", Name: "Nước ép cũ"}},
	}
}

// FEAT-004-T03.3-AC-01, AC-02: facts of the active release, with options
// looked up by option ID, and retired references with display facts only.
func TestPlanningFactsReadsTheActiveReleaseAndRetiredDisplayFacts(t *testing.T) {
	store := newFactsStore()

	got, err := PlanningFacts{Store: store}.Read(context.Background(), PlanningFactsRequest{
		PlaceIDs:  []string{"p001", "p015", "p900", "p404"},
		OptionIDs: []string{"p015-m2", "p002-m2", "p404-m9"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got.Release != (Release{ID: "release-2", Version: "hcm-r2"}) {
		t.Errorf("release = %+v", got.Release)
	}
	if len(got.Places) != 2 || got.Places["p001"].ID != "p001" || got.Places["p015"].ID != "p015" {
		t.Errorf("places = %+v, want p001 and p015 only", got.Places)
	}
	// p015-m2 is an option of p015 asked for by an p001 stop: it is found by ID.
	if want := (PlanningOption{ID: "p015-m2", PlaceID: "p015", Name: "Nước", PriceVND: 15000, VisitChargeRelation: AddOn}); got.Options["p015-m2"] != want {
		t.Errorf("option p015-m2 = %+v, want %+v", got.Options["p015-m2"], want)
	}
	if len(got.Options) != 1 {
		t.Errorf("options = %+v, want only p015-m2", got.Options)
	}
	if want := map[string]RetiredPlace{"p900": {ID: "p900", NameVI: "Nơi cũ", NameEN: english("Old place")}}; !reflect.DeepEqual(got.RetiredPlaces, want) {
		t.Errorf("retired places = %+v, want %+v", got.RetiredPlaces, want)
	}
	if want := map[string]RetiredOption{"p002-m2": {ID: "p002-m2", PlaceID: "p002", Name: "Nước ép cũ"}}; !reflect.DeepEqual(got.RetiredOptions, want) {
		t.Errorf("retired options = %+v, want %+v", got.RetiredOptions, want)
	}
	for _, id := range []string{"p404", "p404-m9"} {
		if _, ok := got.RetiredPlaces[id]; ok {
			t.Errorf("%s is in no release and must be absent from the display facts", id)
		}
		if _, ok := got.RetiredOptions[id]; ok {
			t.Errorf("%s is in no release and must be absent from the display facts", id)
		}
	}
}

// Retired display facts are read only for identifiers the active release
// lacks, and every read is scoped by the one resolved release.
func TestPlanningFactsScopesEveryReadByTheResolvedRelease(t *testing.T) {
	store := newFactsStore()

	_, err := PlanningFacts{Store: store}.Read(context.Background(), PlanningFactsRequest{
		PlaceIDs: []string{"p015", "p900", "p015"}, OptionIDs: []string{"p015-m2", "p002-m2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"ActiveRelease",
		"PlanningPlaces:release-2:p015,p900",
		"PlanningOptions:release-2:p015-m2,p002-m2",
		"TravelLegs:release-2:p015",
		"RetiredPlaces:release-2:p900",
		"RetiredOptions:release-2:p002-m2",
	}
	if !reflect.DeepEqual(store.reads, want) {
		t.Errorf("reads = %v\nwant    %v", store.reads, want)
	}
}

// FEAT-004-T03.3-AC-04: the travel times are those of the active release
// between the requested places that it holds.
func TestPlanningFactsReturnsDirectedTravelMinutesBetweenFoundPlaces(t *testing.T) {
	got, err := PlanningFacts{Store: newFactsStore()}.Read(context.Background(), PlanningFactsRequest{
		PlaceIDs: []string{"p001", "p015", "p900"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[TravelLeg]int{{From: "p001", To: "p015"}: 7, {From: "p015", To: "p001"}: 9, {From: "p001", To: "p001"}: 0}
	if !reflect.DeepEqual(got.TravelMinutes, want) {
		t.Errorf("travel minutes = %v, want %v", got.TravelMinutes, want)
	}
}

// The regular periods are grouped by weekday, Monday first, ordered by
// opening time, with an overnight close kept after 24:00.
func TestPlanningFactsGroupsWeeklyHoursByWeekday(t *testing.T) {
	got, err := PlanningFacts{Store: newFactsStore()}.Read(context.Background(), PlanningFactsRequest{PlaceIDs: []string{"p001"}})
	if err != nil {
		t.Fatal(err)
	}
	want := [weekdayCount][]Period{1: {{OpensAt: 0, ClosesAt: 60}, {OpensAt: 480, ClosesAt: 1020}}}
	if !reflect.DeepEqual(got.Places["p001"].WeeklyHours, want) {
		t.Errorf("weekly hours = %v, want %v", got.Places["p001"].WeeklyHours, want)
	}
}

func TestPlanningFactsFailsOnAPeriodOutsideTheWeek(t *testing.T) {
	store := newFactsStore()
	record := store.places["p001"]
	record.Periods = []OpeningPeriod{{Weekday: 8, OpensAt: 0, ClosesAt: 60}}
	store.places["p001"] = record

	if _, err := (PlanningFacts{Store: store}).Read(context.Background(), PlanningFactsRequest{PlaceIDs: []string{"p001"}}); err == nil {
		t.Fatal("a period on weekday 8 must fail the read")
	}
}

// With no active release the operation returns ErrUnavailable and reads
// nothing else.
func TestPlanningFactsWithoutAnActiveReleaseIsUnavailable(t *testing.T) {
	for name, store := range map[string]*factsStore{
		"none ever published": {releaseErr: ErrUnavailable},
		"blank release":       {},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := PlanningFacts{Store: store}.Read(context.Background(), PlanningFactsRequest{PlaceIDs: []string{"p001"}})
			if !errors.Is(err, ErrUnavailable) {
				t.Fatalf("error = %v, want ErrUnavailable", err)
			}
			if !reflect.DeepEqual(store.reads, []string{"ActiveRelease"}) {
				t.Errorf("reads = %v, want only the release resolution", store.reads)
			}
		})
	}
}

// Identifiers that no place or option can have are never sent to storage,
// and an empty request reads nothing beyond the release.
func TestPlanningFactsSkipsUnstorableAndEmptyIdentifiers(t *testing.T) {
	store := newFactsStore()

	got, err := PlanningFacts{Store: store}.Read(context.Background(), PlanningFactsRequest{
		PlaceIDs: []string{"", "  ", "a\x00b", "\xff"}, OptionIDs: []string{"", "x\x00"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(store.reads, []string{"ActiveRelease"}) {
		t.Errorf("reads = %v, want only the release resolution", store.reads)
	}
	if len(got.Places) != 0 || len(got.Options) != 0 || len(got.TravelMinutes) != 0 {
		t.Errorf("result = %+v, want no facts", got)
	}
}

func TestPlanningFactsWrapsAFailedRead(t *testing.T) {
	for _, method := range []string{"PlanningPlaces", "PlanningOptions", "TravelLegs", "RetiredPlaces", "RetiredOptions"} {
		t.Run(method, func(t *testing.T) {
			store := newFactsStore()
			store.failOn = method
			_, err := PlanningFacts{Store: store}.Read(context.Background(), PlanningFactsRequest{
				PlaceIDs: []string{"p001", "p900"}, OptionIDs: []string{"p001-m1", "p002-m2"},
			})
			if !errors.Is(err, errStore) {
				t.Fatalf("error = %v, want the store error", err)
			}
			if errors.Is(err, ErrUnavailable) {
				t.Errorf("a failed read is not the unavailable outcome: %v", err)
			}
		})
	}
}

func TestPlanningFactsRequiresAStore(t *testing.T) {
	if _, err := (PlanningFacts{}).Read(context.Background(), PlanningFactsRequest{}); err == nil {
		t.Fatal("a missing store must be an error")
	}
}

// FEAT-004-T04.7-AC-05: a read for display names every reference from the
// most recently published release when no release is active.
func TestPlanningFactsReadForDisplayNamesEveryReferenceWithoutAnActiveRelease(t *testing.T) {
	store := newFactsStore()
	store.releaseErr = ErrUnavailable
	store.retiredP = map[string]RetiredPlace{
		"p001": {ID: "p001", NameVI: "Bảo tàng", NameEN: english("Museum"), Outdoor: false},
		"p015": {ID: "p015", NameVI: "Chợ", Outdoor: true},
	}
	store.retiredO = map[string]RetiredOption{"p015-m2": {ID: "p015-m2", PlaceID: "p015", Name: "Nước"}}

	got, err := PlanningFacts{Store: store}.ReadForDisplay(context.Background(), PlanningFactsRequest{
		PlaceIDs: []string{"p001", "p015", "p404"}, OptionIDs: []string{"p015-m2"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got.Release != (Release{}) {
		t.Errorf("release = %+v, want none", got.Release)
	}
	if len(got.Places) != 0 || len(got.Options) != 0 || len(got.TravelMinutes) != 0 {
		t.Errorf("places %v, options %v, legs %v: no release holds anything as active", got.Places, got.Options, got.TravelMinutes)
	}
	if want := store.retiredP; !reflect.DeepEqual(got.RetiredPlaces, want) {
		t.Errorf("retired places = %+v, want %+v", got.RetiredPlaces, want)
	}
	if want := store.retiredO; !reflect.DeepEqual(got.RetiredOptions, want) {
		t.Errorf("retired options = %+v, want %+v", got.RetiredOptions, want)
	}
	wantReads := []string{"ActiveRelease", "RetiredPlaces:" + NoRelease + ":p001,p015,p404", "RetiredOptions:" + NoRelease + ":p015-m2"}
	if !reflect.DeepEqual(store.reads, wantReads) {
		t.Errorf("reads = %v, want %v", store.reads, wantReads)
	}
}

// With an active release a read for display is the plain read.
func TestPlanningFactsReadForDisplayWithAnActiveReleaseIsTheRead(t *testing.T) {
	request := PlanningFactsRequest{PlaceIDs: []string{"p001", "p015", "p900"}, OptionIDs: []string{"p015-m2", "p002-m2"}}
	want, err := PlanningFacts{Store: newFactsStore()}.Read(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	got, err := PlanningFacts{Store: newFactsStore()}.ReadForDisplay(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("display read = %+v, want %+v", got, want)
	}
}

// A failed read or a missing store is an error, not an empty result.
func TestPlanningFactsReadForDisplayReportsFailures(t *testing.T) {
	if _, err := (PlanningFacts{}).ReadForDisplay(context.Background(), PlanningFactsRequest{}); err == nil {
		t.Error("a missing store must be an error")
	}
	store := newFactsStore()
	store.releaseErr = ErrUnavailable
	store.failOn = "RetiredPlaces"
	_, err := PlanningFacts{Store: store}.ReadForDisplay(context.Background(), PlanningFactsRequest{PlaceIDs: []string{"p001"}})
	if !errors.Is(err, errStore) {
		t.Errorf("error = %v, want the store failure", err)
	}
}
