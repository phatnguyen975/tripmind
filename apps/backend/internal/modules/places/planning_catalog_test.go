package places_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

type catalogStore struct {
	releases []string
	fail     string
}

func (s *catalogStore) read(name, releaseID string) error {
	s.releases = append(s.releases, releaseID)
	if s.fail == name {
		return errors.New("store failed")
	}
	return nil
}

func (s *catalogStore) CatalogPlaces(_ context.Context, releaseID string) ([]places.CatalogRecord, error) {
	return []places.CatalogRecord{
		{PlaceID: "p1", TypeCode: "museum", District: "d1", Description: "First.", PriceLevel: 2},
		{PlaceID: "p2", TypeCode: "cafe", District: "d3", Description: "Second.", PriceLevel: 1},
	}, s.read("catalog", releaseID)
}

func (s *catalogStore) PlanningPlaces(_ context.Context, releaseID string, ids []string) ([]places.PlanningPlaceRecord, error) {
	var out []places.PlanningPlaceRecord
	// Out of order, so the catalog order cannot come from this read.
	for _, id := range slices.Backward(ids) {
		record := places.PlanningPlaceRecord{Place: places.PlanningPlace{ID: id, NameVI: "Name " + id}}
		if id == "p1" {
			record.Periods = []places.OpeningPeriod{{Weekday: 1, OpensAt: 480, ClosesAt: 1020}}
		}
		out = append(out, record)
	}
	return out, s.read("places", releaseID)
}

func (s *catalogStore) ReleaseOptions(_ context.Context, releaseID string) ([]places.PlanningOption, error) {
	return []places.PlanningOption{
		{ID: "p1-a", PlaceID: "p1", PriceVND: 1000, VisitChargeRelation: places.AddOn},
		{ID: "p1-b", PlaceID: "p1", PriceVND: 2000, VisitChargeRelation: places.CoversVisit},
	}, s.read("options", releaseID)
}

func (s *catalogStore) TravelLegs(_ context.Context, releaseID string, _ []string) ([]places.TravelRecord, error) {
	return []places.TravelRecord{{From: "p1", To: "p2", Minutes: 7}}, s.read("legs", releaseID)
}

// FEAT-006-T03.4-AC-01: the catalog reads only the release it is given and
// joins each place's facts, search fields and options.
func TestPlanningCatalogReadsOneRelease(t *testing.T) {
	store := &catalogStore{}
	got, err := places.PlanningCatalog{Store: store}.Places(t.Context(), "release-1")
	if err != nil || len(got) != 2 {
		t.Fatalf("places = %+v, %v", got, err)
	}
	first := got[0]
	if first.Place.ID != "p1" || first.Place.NameVI != "Name p1" || first.TypeCode != "museum" || first.District != "d1" ||
		first.Description != "First." || first.PriceLevel != 2 {
		t.Errorf("first place = %+v", first)
	}
	if want := []places.Period{{OpensAt: 480, ClosesAt: 1020}}; !reflect.DeepEqual(first.Place.WeeklyHours[0], want) {
		t.Errorf("Monday hours = %+v, want %+v", first.Place.WeeklyHours[0], want)
	}
	if len(first.Options) != 2 || first.Options[0].ID != "p1-a" || len(got[1].Options) != 0 || got[1].Place.ID != "p2" {
		t.Errorf("options = %+v and %+v", first.Options, got[1].Options)
	}
	for _, release := range store.releases {
		if release != "release-1" {
			t.Errorf("read release %q", release)
		}
	}
}

// FEAT-006-T03.4-AC-02: directed legs come from the given release.
func TestPlanningCatalogReadsDirectedTravel(t *testing.T) {
	store := &catalogStore{}
	got, err := places.PlanningCatalog{Store: store}.TravelMinutes(t.Context(), "release-1", []string{"p1", "p2"})
	if err != nil || !reflect.DeepEqual(got, map[places.TravelLeg]int{{From: "p1", To: "p2"}: 7}) {
		t.Fatalf("legs = %v, %v", got, err)
	}
	if !reflect.DeepEqual(store.releases, []string{"release-1"}) {
		t.Errorf("reads = %v", store.releases)
	}
}

// FEAT-006-T03.4-AC-03: a failed read is an error, not an empty release.
func TestPlanningCatalogReportsAFailedRead(t *testing.T) {
	for _, fail := range []string{"catalog", "places", "options"} {
		if _, err := (places.PlanningCatalog{Store: &catalogStore{fail: fail}}).Places(t.Context(), "release-1"); err == nil {
			t.Errorf("%s: no error", fail)
		}
	}
	if _, err := (places.PlanningCatalog{Store: &catalogStore{fail: "legs"}}).TravelMinutes(t.Context(), "release-1", []string{"p1"}); err == nil {
		t.Error("legs: no error")
	}
}
