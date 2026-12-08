//go:build integration

package planningintegration

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	linhID  = "00000000-0000-0000-0000-0000000000a1"
	minhID  = "00000000-0000-0000-0000-0000000000a2"
	groupID = "00000000-0000-0000-0000-0000000000c1"
)

var ict = time.FixedZone("ICT", 7*60*60)

func at(y int, m time.Month, d, hour, minute int) func() time.Time {
	return func() time.Time { return time.Date(y, m, d, hour, minute, 0, 0, ict) }
}

// forecasts is a controlled forecast source that records each request.
type forecasts struct {
	err      error
	forecast planning.CellForecast
	requests [][2]float64
}

func (f *forecasts) Forecast(_ context.Context, latitude, longitude float64) (planning.CellForecast, error) {
	f.requests = append(f.requests, [2]float64{latitude, longitude})
	return f.forecast, f.err
}

// seedGroup creates Linh and Minh and their group "Saigon Weekend" with the
// given budget. Linh organizes it.
func (s *store) seedGroup(budget int64) {
	s.t.Helper()
	err := pgx.BeginFunc(s.ctx, s.conn, func(tx pgx.Tx) error {
		for id, name := range map[string]string{linhID: "Linh", minhID: "Minh"} {
			if _, err := tx.Exec(s.ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
				VALUES ($1, $2, $3, 'member', 'active', 'hash', now())`, id, strings.ToLower(name)+"@example.test", name); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(s.ctx, `INSERT INTO travel_groups (id, name, organizer_account_id, created_at, budget_vnd)
			VALUES ($1, 'Saigon Weekend', $2, '2026-12-01 10:00:00+00', $3)`, groupID, linhID, budget); err != nil {
			return err
		}
		_, err := tx.Exec(s.ctx, `INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES
			($1, $2, '2026-12-01 10:00:00+00'), ($1, $3, '2026-12-01 11:00:00+00')`, groupID, linhID, minhID)
		return err
	})
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *store) evaluator(now func() time.Time, source planning.ForecastSource) planning.Evaluator {
	return planning.Evaluator{
		Evidence:  s.evidence(),
		Groups:    bootstrap.PlanningGroups(groups.GroupPlanning{Store: postgres.TravelGroups{Pool: s.pool}}),
		Forecasts: source,
		Now:       now,
	}
}

// release1 is hcm-r1 with default visit prices for the places the drafts use
// and p002-m2 as a visit-covering option.
func release1() release {
	return release{version: "hcm-r1", defaults: []string{"p001", "p002", "p015", "p017"}, effects: map[string]string{"p002-m2": "covers_visit"}}
}

func window(days ...planning.LocalDate) []planning.TripDay {
	out := make([]planning.TripDay, len(days))
	for i, d := range days {
		out[i] = planning.TripDay{Date: d, OpensAtMinute: 8 * 60, ClosesAtMinute: 22 * 60}
	}
	return out
}

func stopAt(id string, place planning.PlaceID, startHour, endHour int, selections map[planning.ParticipantID][]planning.OptionID) planning.Stop {
	return planning.Stop{ID: planning.StopID(id), PlaceID: place, StartMinute: startHour * 60, EndMinute: endHour * 60, Selections: selections}
}

// linhDraft is Linh's individual draft.
func linhDraft(days []planning.TripDay, itinerary ...planning.ItineraryDate) planning.EvaluationRequest {
	return planning.EvaluationRequest{
		Mode: planning.IndividualTrip, Days: days, StartPlaceID: "p001",
		Participants: []planning.ParticipantID{linhID}, CreatorDisplayName: "Linh",
		Itinerary: itinerary, Language: planning.English,
	}
}

// minhDraft is Minh's group draft for Saigon Weekend with Linh and Minh.
func minhDraft(days []planning.TripDay, itinerary ...planning.ItineraryDate) planning.EvaluationRequest {
	return planning.EvaluationRequest{
		Mode: planning.GroupTrip, Days: days, StartPlaceID: "p001",
		Participants: []planning.ParticipantID{linhID, minhID},
		GroupID:      groupID, Actor: planning.Actor{AccountID: minhID, Role: "member", Status: "active"},
		Itinerary: itinerary, Language: planning.English,
	}
}

func onDate(d planning.LocalDate, stops ...planning.Stop) planning.ItineraryDate {
	return planning.ItineraryDate{Date: d, Stops: stops}
}

func violationCodes(r planning.EvaluationResult) []string {
	var out []string
	for _, v := range r.Violations {
		out = append(out, string(v.Code))
	}
	return out
}

func warningCodes(r planning.EvaluationResult) []string {
	var out []string
	for _, w := range r.Warnings {
		out = append(out, string(w.Code))
	}
	return out
}

func countOf(codes []string, code string) int {
	n := 0
	for _, c := range codes {
		if c == code {
			n++
		}
	}
	return n
}

// FEAT-004-T03.6-AC-01: the group's budget is read at each evaluation.
func TestEvaluateReadsTheGroupBudgetThatLinhChangedBetweenEvaluations(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release1())
	s.seedGroup(3_000_000)
	evaluator := s.evaluator(at(2026, time.December, 7, 10, 0), &forecasts{})
	saturday := date(2026, time.December, 12)
	request := minhDraft(window(saturday), onDate(saturday, stopAt("s1", "p001", 9, 10, nil)))

	first, err := evaluator.Evaluate(s.ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE travel_groups SET budget_vnd = 2500000 WHERE id = $1`, groupID) // Linh changes the group budget
	second, err := evaluator.Evaluate(s.ctx, request)
	if err != nil {
		t.Fatal(err)
	}

	if want := (planning.Budget{Kind: planning.GroupBudget, AmountVnd: 3_000_000}); first.Budget == nil || *first.Budget != want {
		t.Errorf("first budget = %+v, want %+v", first.Budget, want)
	}
	if want := (planning.Budget{Kind: planning.GroupBudget, AmountVnd: 2_500_000}); second.Budget == nil || *second.Budget != want {
		t.Errorf("second budget = %+v, want %+v", second.Budget, want)
	}
	if first.EstimateDigest == "" || first.EstimateDigest != second.EstimateDigest {
		t.Errorf("digests = %q and %q, want the same digest", first.EstimateDigest, second.EstimateDigest)
	}
	for _, r := range []planning.EvaluationResult{first, second} {
		if len(r.Participants) != 2 || r.Participants[0].DisplayName != "Linh" || r.Participants[1].DisplayName != "Minh" {
			t.Errorf("participants = %+v, want Linh and Minh by display name", r.Participants)
		}
		if r.ReleaseVersion != "hcm-r1" || !r.Saveable {
			t.Errorf("release = %q saveable = %t violations = %v", r.ReleaseVersion, r.Saveable, violationCodes(r))
		}
	}
}

// FEAT-004-T03.6-AC-02: an option that left the release is one violation that
// names it, and an option of another place is a wrong-place violation.
func TestEvaluateReportsAnOptionRemovedByANewRelease(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release1())
	evaluator := s.evaluator(at(2026, time.December, 7, 10, 0), &forecasts{})
	saturday := date(2026, time.December, 12)
	linhSelects := func(place planning.PlaceID, option planning.OptionID) planning.EvaluationRequest {
		return linhDraft(window(saturday), onDate(saturday, stopAt("s1", place, 9, 10, map[planning.ParticipantID][]planning.OptionID{linhID: {option}})))
	}

	before, err := evaluator.Evaluate(s.ctx, linhSelects("p002", "p002-m2"))
	if err != nil {
		t.Fatal(err)
	}
	if n := countOf(violationCodes(before), "optionNotInRelease") + countOf(violationCodes(before), "optionWrongPlace"); n != 0 || !before.Saveable {
		t.Errorf("R1 violations = %v, want no reference violation and saveable", violationCodes(before))
	}

	s.publishRelease(release{version: "hcm-r2", defaults: []string{"p001", "p002", "p015", "p017"}, edit: func(r *dataimport.Checked) {
		r.Options = slices.DeleteFunc(r.Options, func(o dataimport.Option) bool { return o.ID == "p002-m2" })
	}})
	after, err := evaluator.Evaluate(s.ctx, linhSelects("p002", "p002-m2"))
	if err != nil {
		t.Fatal(err)
	}
	if n := countOf(violationCodes(after), "optionNotInRelease"); n != 1 || after.Saveable {
		t.Fatalf("R2 violations = %v saveable = %t, want exactly one optionNotInRelease and not saveable", violationCodes(after), after.Saveable)
	}
	var found planning.ExplainedViolation
	for _, v := range after.Violations {
		if v.Code == "optionNotInRelease" {
			found = v
		}
	}
	if found.StopID != "s1" || found.ParticipantID != linhID || found.OptionID != "p002-m2" {
		t.Errorf("violation = %+v, want it to name stop s1, Linh and p002-m2", found.Violation)
	}
	if option := baseOption(t, "p002-m2").Name; !strings.Contains(found.Message, option) {
		t.Errorf("message %q must name the option %q", found.Message, option)
	}
	if place := basePlace(t, "p002"); !strings.Contains(found.Message, *place.NameEN) {
		t.Errorf("message %q must name the place %q in English", found.Message, *place.NameEN)
	}

	wrong, err := evaluator.Evaluate(s.ctx, linhSelects("p001", "p015-m2"))
	if err != nil {
		t.Fatal(err)
	}
	if codes := violationCodes(wrong); countOf(codes, "optionWrongPlace") != 1 || countOf(codes, "optionNotInRelease") != 0 {
		t.Errorf("violations = %v, want optionWrongPlace and not optionNotInRelease", codes)
	}
}

// FEAT-004-T04.3-AC-01: a cost the release does not establish is never counted
// as established. p023 has no default visit charge in this fixture release, and
// the effect of its option p023-k2 is unresolved.
func TestEvaluateNeverTreatsAnUnestablishedCostAsEstablished(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	fixture := release1()
	fixture.edit = func(r *dataimport.Checked) {
		price := int64(35000)
		r.Options = append(r.Options, dataimport.Option{ID: "p023-k2", PlaceID: "p023", Name: "Vé kết hợp", Kind: "ticket", Price: &price})
	}
	s.publishRelease(fixture)
	saturday := date(2026, time.December, 12)

	got, err := s.evaluator(at(2026, time.December, 7, 10, 0), &forecasts{}).Evaluate(s.ctx, linhDraft(window(saturday), onDate(saturday,
		stopAt("s1", "p023", 11, 12, nil),
		stopAt("s2", "p023", 13, 14, map[planning.ParticipantID][]planning.OptionID{linhID: {"p023-k2"}}))))
	if err != nil {
		t.Fatal(err)
	}

	type reported struct {
		code        string
		stop        planning.StopID
		participant planning.ParticipantID
		option      planning.OptionID
	}
	var violations []reported
	for _, v := range got.Violations {
		violations = append(violations, reported{string(v.Code), v.StopID, v.ParticipantID, v.OptionID})
	}
	// s2 selects nothing that covers the visit, so its visit charge is
	// unresolved too. No other rule is broken.
	want := []reported{
		{"visitChargeUnresolved", "s1", linhID, ""},
		{"optionUnresolved", "s2", linhID, "p023-k2"},
		{"visitChargeUnresolved", "s2", linhID, ""},
	}
	if !slices.Equal(violations, want) {
		t.Errorf("violations = %+v, want %+v", violations, want)
	}
	if len(got.Participants) != 1 || got.Participants[0].ParticipantID != linhID || got.Participants[0].Complete {
		t.Errorf("participants = %+v, want Linh's estimate incomplete", got.Participants)
	}
	if got.Saveable {
		t.Error("saveable = true, want false")
	}
}

// FEAT-004-T03.6-AC-03: holiday warnings and the calendar used.
func TestEvaluateWarnsAboutHolidayEvidence(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release1())
	s.seedGroup(3_000_000)
	newYear := date(2027, time.January, 1)
	request := minhDraft(window(newYear), onDate(newYear, stopAt("s1", "p015", 9, 10, nil)))

	for lang, want := range map[planning.Language]string{
		planning.English:    "Holiday opening hours are not verified for " + *basePlace(t, "p015").NameEN + ". Regular hours were used.",
		planning.Vietnamese: "Giờ mở cửa dịp lễ của " + basePlace(t, "p015").NameVI + " chưa được xác minh. Đã dùng giờ mở cửa thông thường.",
	} {
		request.Language = lang
		got, err := s.evaluator(at(2026, time.December, 7, 10, 0), &forecasts{}).Evaluate(s.ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(warningCodes(got), []string{"holidayHoursUnverified"}) || got.Warnings[0].StopID != "s1" {
			t.Fatalf("warnings = %v, want exactly holidayHoursUnverified for s1", warningCodes(got))
		}
		if got.Warnings[0].Message != want {
			t.Errorf("%s message = %q, want %q", lang, got.Warnings[0].Message, want)
		}
		if len(got.HolidayCalendars) != 1 || got.HolidayCalendars[0] != (planning.CalendarUse{Date: newYear, Version: "VN-2027-r1"}) {
			t.Errorf("calendars used = %+v, want VN-2027-r1 for 2027-01-01", got.HolidayCalendars)
		}
		if !got.Saveable {
			t.Errorf("violations = %v, want the draft saveable", violationCodes(got))
		}
	}

	monday := date(2028, time.January, 3)
	later, err := s.evaluator(at(2027, time.December, 20, 10, 0), &forecasts{}).Evaluate(s.ctx, linhDraft(window(monday), onDate(monday, stopAt("s1", "p001", 9, 10, nil))))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(warningCodes(later), []string{"holidayCalendarUnavailable"}) || later.Warnings[0].Date != monday {
		t.Errorf("warnings = %v, want exactly holidayCalendarUnavailable for 2028-01-03", warningCodes(later))
	}
}

// FEAT-004-T03.6-AC-04: a forecast failure is a warning.
func TestEvaluateTreatsAForecastFailureAsAWarning(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release1())
	source := &forecasts{err: errors.New("the forecast source is down")}
	saturday := date(2026, time.December, 12)

	got, err := s.evaluator(at(2026, time.December, 7, 10, 0), source).Evaluate(s.ctx,
		linhDraft(window(saturday), onDate(saturday, stopAt("s1", "p017", 18, 19, nil))))
	if err != nil {
		t.Fatalf("a failed forecast must not fail the evaluation: %v", err)
	}

	if len(got.Violations) != 0 || !got.Saveable {
		t.Errorf("violations = %v saveable = %t, want none and saveable", violationCodes(got), got.Saveable)
	}
	if !slices.Equal(warningCodes(got), []string{"forecastUnavailable"}) || got.Warnings[0].StopID != "s1" {
		t.Errorf("warnings = %v, want exactly forecastUnavailable for s1", warningCodes(got))
	}
	if len(source.requests) != 1 {
		t.Errorf("forecast requests = %v, want one for p017", source.requests)
	}
}

// FEAT-004-T03.6-AC-05: no request beyond the horizon or for an indoor stop.
func TestEvaluateRequestsNoForecastForAStopBeyondTheHorizonOrIndoors(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release1())
	source := &forecasts{}
	saturday, sunday := date(2026, time.December, 12), date(2026, time.December, 20)

	got, err := s.evaluator(at(2026, time.December, 7, 10, 0), source).Evaluate(s.ctx, linhDraft(window(saturday, sunday),
		onDate(saturday, stopAt("s1", "p001", 9, 10, nil)),
		onDate(sunday, stopAt("s2", "p017", 18, 19, nil))))
	if err != nil {
		t.Fatal(err)
	}

	if len(source.requests) != 0 {
		t.Errorf("forecast requests = %v, want none", source.requests)
	}
	if countOf(violationCodes(got), "rain") != 0 || countOf(warningCodes(got), "forecastUnavailable") != 0 {
		t.Errorf("violations = %v warnings = %v, want no rain and no forecastUnavailable", violationCodes(got), warningCodes(got))
	}
	if len(got.Violations) != 0 || !got.Saveable {
		t.Errorf("violations = %v saveable = %t, want none and saveable", violationCodes(got), got.Saveable)
	}
}

// Without an active release the evaluation is the typed error.
func TestEvaluateWithoutAnActiveReleaseIsUnavailable(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release1())
	s.exec(`UPDATE checked_releases SET is_active = false`)
	saturday := date(2026, time.December, 12)

	_, err := s.evaluator(at(2026, time.December, 7, 10, 0), &forecasts{}).Evaluate(s.ctx,
		linhDraft(window(saturday), onDate(saturday, stopAt("s1", "p001", 9, 10, nil))))

	if !errors.Is(err, planning.ErrReleaseUnavailable) {
		t.Fatalf("error = %v, want ErrReleaseUnavailable", err)
	}
}

// A suspended creator is denied by the group operation, and the evaluation
// does not invent an active member.
func TestEvaluateDeniesASuspendedCreatorOfAGroupTrip(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	s.publishRelease(release1())
	s.seedGroup(3_000_000)
	saturday := date(2026, time.December, 12)
	request := minhDraft(window(saturday), onDate(saturday, stopAt("s1", "p001", 9, 10, nil)))
	request.Actor.Status = "suspended"

	_, err := s.evaluator(at(2026, time.December, 7, 10, 0), &forecasts{}).Evaluate(s.ctx, request)

	if !errors.Is(err, groups.ErrAccessDenied) {
		t.Fatalf("error = %v, want groups.ErrAccessDenied", err)
	}
}
