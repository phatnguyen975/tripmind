//go:build integration

package planningintegration

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func (s *store) evidence() planning.Evidence {
	facts := places.PlanningFacts{Store: postgres.PlaceCatalog{Pool: s.pool}}
	return planning.Evidence{Releases: facts, Calendars: postgres.PlanningCalendars{Pool: s.pool}, Display: facts}
}

func date(y int, m time.Month, d int) planning.LocalDate { return planning.NewLocalDate(y, m, d) }

// draft is a one-day draft whose stops pick the given options.
func draft(day planning.LocalDate, start planning.PlaceID, stops ...planning.Stop) planning.EvidenceRequest {
	return planning.EvidenceRequest{
		Days:         []planning.TripDay{{Date: day, OpensAtMinute: 8 * 60, ClosesAtMinute: 20 * 60}},
		StartPlaceID: start,
		Itinerary:    []planning.ItineraryDate{{Date: day, Stops: stops}},
	}
}

func stop(id string, place planning.PlaceID, options ...planning.OptionID) planning.Stop {
	return planning.Stop{
		ID: planning.StopID(id), PlaceID: place, StartMinute: 9 * 60, EndMinute: 10 * 60,
		Selections: map[planning.ParticipantID][]planning.OptionID{"linh": options},
	}
}

// baseOption finds an option of the repository snapshot.
func baseOption(t *testing.T, id string) dataimport.Option {
	t.Helper()
	i := slices.IndexFunc(loadBase(t).Options, func(o dataimport.Option) bool { return o.ID == id })
	if i < 0 {
		t.Fatalf("hcm-r1 has no option %s", id)
	}
	return loadBase(t).Options[i]
}

func basePlace(t *testing.T, id string) dataimport.Place {
	t.Helper()
	i := slices.IndexFunc(loadBase(t).Places, func(p dataimport.Place) bool { return p.ID == id })
	if i < 0 {
		t.Fatalf("hcm-r1 has no place %s", id)
	}
	return loadBase(t).Places[i]
}

// FEAT-004-T03.3-AC-01: an option of the active release is priced at its
// place, and a release that drops it leaves only its display facts.
func TestEvidenceKeepsDisplayFactsOfAnOptionThatLeftTheActiveRelease(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release{version: "hcm-r1", effects: map[string]string{"p002-m2": "covers_visit"}})
	request := draft(date(2026, 12, 12), "p001", stop("s1", "p002", "p002-m2"))
	r1Option := baseOption(t, "p002-m2")

	got, err := s.evidence().Resolve(s.ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	option, ok := got.Facts.Options["p002-m2"]
	if !ok || option.PlaceID != "p002" || int64(option.PriceVnd) != *r1Option.Price {
		t.Fatalf("R1 option p002-m2 = %+v (present=%t), want place p002 at price %d", option, ok, *r1Option.Price)
	}
	if got.ReleaseVersion != "hcm-r1" {
		t.Errorf("release = %q, want hcm-r1", got.ReleaseVersion)
	}

	s.publishRelease(release{
		version: "hcm-r2",
		edit: func(r *dataimport.Checked) {
			r.Options = slices.DeleteFunc(r.Options, func(o dataimport.Option) bool { return o.ID == "p002-m2" })
			i := slices.IndexFunc(r.Places, func(p dataimport.Place) bool { return p.ID == "p002" })
			r.Places[i].NameVI += " (r2)"
		},
	})
	got, err = s.evidence().Resolve(s.ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if got.ReleaseVersion != "hcm-r2" {
		t.Errorf("release = %q, want hcm-r2", got.ReleaseVersion)
	}
	if _, ok := got.Facts.Options["p002-m2"]; ok {
		t.Error("p002-m2 is not in R2 and must be absent from the facts")
	}
	if want := (planning.Names{VI: r1Option.Name}); got.OptionNames["p002-m2"] != want {
		t.Errorf("p002-m2 names = %+v, want its R1 name marked unavailable %+v", got.OptionNames["p002-m2"], want)
	}
	if want := basePlace(t, "p002").NameVI + " (r2)"; got.PlaceNames["p002"].VI != want || !got.PlaceNames["p002"].Available {
		t.Errorf("p002 names = %+v, want the R2 name %q", got.PlaceNames["p002"], want)
	}
	if _, ok := got.Facts.Places["p002"]; !ok {
		t.Error("p002 facts must come from R2")
	}
}

// FEAT-004-T03.3-AC-02: an option is looked up by option ID, so another
// place's option is found at its own place, and an unknown ID is nowhere.
func TestEvidenceLooksUpOptionsByIDNotByStopPlace(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release{version: "hcm-r1"})

	got, err := s.evidence().Resolve(s.ctx, draft(date(2026, 12, 12), "p001", stop("s1", "p001", "p015-m2", "p999-m9")))
	if err != nil {
		t.Fatal(err)
	}

	if option, ok := got.Facts.Options["p015-m2"]; !ok || option.PlaceID != "p015" {
		t.Errorf("p015-m2 = %+v (present=%t), want it at place p015", option, ok)
	}
	if got.OptionNames["p015-m2"].VI != baseOption(t, "p015-m2").Name || !got.OptionNames["p015-m2"].Available {
		t.Errorf("p015-m2 names = %+v", got.OptionNames["p015-m2"])
	}
	if _, ok := got.Facts.Options["p999-m9"]; ok {
		t.Error("an option in no release must be absent from the facts")
	}
	if _, ok := got.OptionNames["p999-m9"]; ok {
		t.Error("an option in no release must be absent from the display facts")
	}
}

// FEAT-004-T03.3-AC-03: the published calendars of every covered civil year,
// and the holiday hours of the release.
func TestEvidenceResolvesPublishedCalendarsAcrossTheNewYear(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release{version: "hcm-r1", holidays: []holidayHours{
		{place: "p001", date: "2026-09-02"},
		{place: "p001", date: "2027-01-01", periods: [][]string{{"09:00", "12:00"}}},
	}})
	overnight := planning.EvidenceRequest{
		Days:         []planning.TripDay{{Date: date(2026, 12, 31), OpensAtMinute: 18 * 60, ClosesAtMinute: 26 * 60}},
		StartPlaceID: "p001",
		Itinerary: []planning.ItineraryDate{{Date: date(2026, 12, 31), Stops: []planning.Stop{
			{ID: "s1", PlaceID: "p015", StartMinute: 19 * 60, EndMinute: 20 * 60},
		}}},
	}

	got, err := s.evidence().Resolve(s.ctx, overnight)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Calendars) != 2 || got.Calendars[0].Version != "VN-2026-r1" || got.Calendars[1].Version != "VN-2027-r1" {
		t.Fatalf("calendars = %+v, want VN-2026-r1 and VN-2027-r1", got.Calendars)
	}
	if !slices.Contains(got.Calendars[1].Holidays, date(2027, 1, 1)) {
		t.Errorf("VN-2027-r1 holidays = %v, want 2027-01-01", got.Calendars[1].Holidays)
	}
	if want := (planning.LocalDate{Year: 2027, Month: 1, Day: 1}); got.Calendars[1].CoversFrom != want || got.Calendars[1].CoversTo != date(2027, 12, 31) {
		t.Errorf("VN-2027-r1 coverage = %v to %v", got.Calendars[1].CoversFrom, got.Calendars[1].CoversTo)
	}
	if _, ok := got.Facts.Places["p015"].HolidayHours[date(2027, 1, 1)]; ok {
		t.Error("hcm-r1 holds no p015 holiday hours for 2027-01-01")
	}
	hours := got.Facts.Places["p001"].HolidayHours
	if closure, ok := hours[date(2026, 9, 2)]; !ok || len(closure) != 0 {
		t.Errorf("p001 hours on 2026-09-02 = %v (present=%t), want a verified closure", closure, ok)
	}
	if open := hours[date(2027, 1, 1)]; len(open) != 1 || open[0].OpensAtMinute != 540 || open[0].ClosesAtMinute != 720 {
		t.Errorf("p001 hours on 2027-01-01 = %v, want 09:00-12:00", open)
	}

	later, err := s.evidence().Resolve(s.ctx, draft(date(2028, 1, 3), "p001", stop("s1", "p001")))
	if err != nil {
		t.Fatal(err)
	}
	if len(later.Calendars) != 0 {
		t.Errorf("calendars for 2028-01-03 = %+v, want none", later.Calendars)
	}
}

// FEAT-004-T03.3-AC-04: the directed travel minutes of hcm-r1.
func TestEvidenceReturnsTheDirectedTravelMinutesOfTheRelease(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release{version: "hcm-r1"})
	base := loadBase(t)

	got, err := s.evidence().Resolve(s.ctx, draft(date(2026, 12, 12), "p001", stop("s1", "p015"), stop("s2", "p017")))
	if err != nil {
		t.Fatal(err)
	}

	ids := []string{"p001", "p015", "p017"}
	checked := 0
	for _, from := range ids {
		for _, to := range ids {
			want := int(*base.Travel.Minutes[slices.Index(base.Travel.IDs, from)][slices.Index(base.Travel.IDs, to)])
			if got.Facts.TravelMinutes[planning.Leg{From: planning.PlaceID(from), To: planning.PlaceID(to)}] != want {
				t.Errorf("leg %s to %s = %d, want %d", from, to, got.Facts.TravelMinutes[planning.Leg{From: planning.PlaceID(from), To: planning.PlaceID(to)}], want)
			}
			checked++
		}
	}
	if checked != 9 {
		t.Fatalf("checked %d legs, want 9", checked)
	}
}

// FEAT-004-T03.3-AC-04: a leg missing from the store fails the evidence.
func TestEvidenceFailsWhenTheStoreLacksALegBetweenReleasePlaces(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release{version: "hcm-r1"})
	s.exec(`DELETE FROM travel_legs WHERE origin_place_id = 'p015' AND destination_place_id = 'p017'`)

	got, err := s.evidence().Resolve(s.ctx, draft(date(2026, 12, 12), "p001", stop("s1", "p015"), stop("s2", "p017")))

	if !errors.Is(err, planning.ErrIncompleteRelease) {
		t.Fatalf("error = %v, want ErrIncompleteRelease", err)
	}
	if !reflect.DeepEqual(got, planning.EvidenceResult{}) {
		t.Errorf("result = %+v, want no facts with the error", got)
	}
}

// FEAT-004-T03.3-AC-04: with no active checked release the evidence is the
// typed unavailable error.
func TestEvidenceWithNoActiveReleaseIsUnavailable(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release{version: "hcm-r1"})
	s.exec(`UPDATE checked_releases SET is_active = false`)

	_, err := s.evidence().Resolve(context.Background(), draft(date(2026, 12, 12), "p001", stop("s1", "p001")))

	if !errors.Is(err, planning.ErrReleaseUnavailable) {
		t.Fatalf("error = %v, want ErrReleaseUnavailable", err)
	}
}

// Retired references are named from the most recently published release that
// holds them, not the first.
func TestEvidenceNamesARetiredOptionFromTheMostRecentlyPublishedRelease(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release{version: "hcm-r1"})
	s.publishRelease(release{version: "hcm-r2", edit: func(r *dataimport.Checked) {
		i := slices.IndexFunc(r.Options, func(o dataimport.Option) bool { return o.ID == "p002-m2" })
		r.Options[i].Name = "Tên của bản r2"
	}})
	s.publishRelease(release{version: "hcm-r3", edit: func(r *dataimport.Checked) {
		r.Options = slices.DeleteFunc(r.Options, func(o dataimport.Option) bool { return o.ID == "p002-m2" })
	}})

	got, err := s.evidence().Resolve(s.ctx, draft(date(2026, 12, 12), "p001", stop("s1", "p002", "p002-m2")))
	if err != nil {
		t.Fatal(err)
	}
	if want := (planning.Names{VI: "Tên của bản r2"}); got.OptionNames["p002-m2"] != want {
		t.Errorf("p002-m2 names = %+v, want %+v from hcm-r2", got.OptionNames["p002-m2"], want)
	}
}
