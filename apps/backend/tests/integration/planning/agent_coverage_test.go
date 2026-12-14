//go:build integration

package planningintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap/importer"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// coverageTrip is one representative trip: the same window on each date.
type coverageTrip struct {
	dates         []string
	opens, closes int
	participants  []string
}

type coveragePeriod struct{ OpensAt, ClosesAt string }

// coverageSearch is the part of a search_places reply the measurement reads.
type coverageSearch struct {
	Candidates []struct {
		Place, Type string
		Opening     []struct {
			Date    string
			Periods []coveragePeriod
		}
	}
	EligibleTripCount int
}

type coverageMenu struct {
	Place             string
	AdmissionRequired bool
	Options           []struct {
		Item, VisitChargeRelation string
		PriceVnd                  int64
	}
}

// TestHCMR9CandidateCoverage publishes the tracked hcm-r9 and counts, through
// the Agent tool gateway, the eligible places open during representative trips.
func TestHCMR9CandidateCoverage(t *testing.T) {
	s := newStore(t)
	s.publishCalendars()
	inputs := filepath.Join("..", "..", "..", "..", "..", "data", "release-inputs", "hcm-r9")
	r9, err := dataimport.LoadChecked(checkedRoot, "hcm-r9",
		filepath.Join(inputs, "price-evidence.json"), filepath.Join(inputs, "holiday-hours.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := importer.Publish(s.ctx, s.database, nil, &r9, nil); err != nil {
		t.Fatal(err)
	}
	release := s.releaseID("hcm-r9")
	var calendar string
	if err := s.conn.QueryRow(s.ctx, `SELECT id::text FROM holiday_calendar_releases WHERE calendar_year = 2027`).Scan(&calendar); err != nil {
		t.Fatal(err)
	}

	handlers := bootstrap.PlanningAgentEvidence(s.pool, agentRain{},
		func(context.Context, planning.AgentToolScope) ([]string, error) { return nil, nil },
		func() time.Time { return time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC) })
	gateway := planning.AgentToolGateway{Window: time.Second, Handlers: handlers}
	ask := func(t *testing.T, trip coverageTrip, name string, arguments any) (string, planning.AgentToolRejection) {
		t.Helper()
		days := make([]planning.DayDocument, len(trip.dates))
		for i, date := range trip.dates {
			days[i] = planning.DayDocument{Date: date, OpensAtMinute: trip.opens, ClosesAtMinute: trip.closes}
		}
		raw, err := json.Marshal(arguments)
		if err != nil {
			t.Fatal(err)
		}
		stage := planning.AgentStage{
			Claim: planning.AgentClaim{RunID: workOne, Stage: "proposal"},
			Input: planning.AgentStageInput{
				CheckedReleaseID: release, StartingPlaceID: "p004", Days: days, ParticipantRefs: trip.participants,
				CalendarPins: []planning.AgentCalendarPin{{Year: 2027, ReleaseID: calendar}},
			},
			DispatchObserved: func(ctx context.Context, _ planning.AgentDispatchRequest, call func(context.Context) ([]planning.AgentAttemptReport, error)) error {
				_, err := call(ctx)
				return err
			},
		}
		replies, err := gateway.RunRound(s.ctx, stage, false, []planning.AgentToolCall{{Ref: "c1", Name: name, Arguments: raw}})
		if err != nil || len(replies) != 1 {
			t.Fatalf("%s %s = %v, %v", name, raw, replies, err)
		}
		return string(replies[0].Content), replies[0].Rejection
	}
	search := func(t *testing.T, trip coverageTrip, arguments map[string]string) coverageSearch {
		t.Helper()
		content, rejection := ask(t, trip, "search_places", arguments)
		var found coverageSearch
		if rejection != "" {
			t.Fatalf("search %v rejected: %s", arguments, rejection)
		}
		if err := json.Unmarshal([]byte(content), &found); err != nil {
			t.Fatal(err)
		}
		return found
	}

	var types []string
	for _, p := range r9.Places {
		types = append(types, p.Category)
	}
	slices.Sort(types)
	types = slices.Compact(types)

	// A reply holds at most 12 places and no type has more eligible ones, so
	// the types together list every eligible place.
	anyTrip := coverageTrip{dates: []string{"2027-03-10"}, opens: 480, closes: 1260}
	eligible := map[string]string{}
	reported := 0
	for _, kind := range types {
		found := search(t, anyTrip, map[string]string{"type": kind})
		reported = found.EligibleTripCount
		for _, c := range found.Candidates {
			eligible[c.Place] = c.Type
		}
	}
	if len(eligible) != reported || reported != 77 {
		t.Fatalf("listed %d eligible places of %d; want 77", len(eligible), reported)
	}

	// openOn is each eligible place open during the trip window on the date,
	// with the periods search_places returns for that date.
	openOn := func(t *testing.T, trip coverageTrip, date string) map[string][]coveragePeriod {
		t.Helper()
		from, to := fmt.Sprintf("%02d:%02d", trip.opens/60, trip.opens%60), fmt.Sprintf("%02d:%02d", trip.closes/60, trip.closes%60)
		open := map[string][]coveragePeriod{}
		for _, kind := range types {
			for _, c := range search(t, trip, map[string]string{"type": kind, "date": date}).Candidates {
				periods := c.Opening[0].Periods
				if slices.ContainsFunc(periods, func(p coveragePeriod) bool { return p.OpensAt < to && p.ClosesAt > from }) {
					open[c.Place] = periods
				}
			}
		}
		return open
	}
	// counted collects every place a trip counts, for the menu check.
	counted := map[string]bool{}
	openDuring := func(t *testing.T, name string, trip coverageTrip) int {
		t.Helper()
		all := map[string]bool{}
		for _, date := range trip.dates {
			open := openOn(t, trip, date)
			t.Logf("%s: %d eligible places open on %s", name, len(open), date)
			for id := range open {
				all[id], counted[id] = true, true
			}
		}
		t.Logf("%s: %d eligible places open in the trip window", name, len(all))
		return len(all)
	}

	t.Run("representative trips have eight candidates", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			trip coverageTrip
			want int
		}{
			{"one-day individual", coverageTrip{[]string{"2027-03-10"}, 480, 1260, []string{"t1"}}, 77},
			{"three-day individual", coverageTrip{[]string{"2027-03-12", "2027-03-13", "2027-03-14"}, 480, 1260, []string{"t1"}}, 77},
			{"group of two", coverageTrip{[]string{"2027-03-20"}, 480, 1260, []string{"t1", "t2"}}, 76},
		} {
			if got := openDuring(t, tt.name, tt.trip); got < 8 || got != tt.want {
				t.Errorf("%s: %d places; want %d", tt.name, got, tt.want)
			}
		}
	})

	t.Run("public holiday applies verified and weekly hours", func(t *testing.T) {
		overridden := map[[2]string]bool{}
		for _, h := range r9.Holidays.Overrides {
			overridden[[2]string{h.PlaceID, h.Date}] = true
		}
		for _, tt := range []struct {
			date    string
			weekday int16
			// p048 has verified hours on New Year's Day, which is a Friday,
			// and none on the Tết Tuesday it closes every week.
			museum []coveragePeriod
			want   int
		}{
			{"2027-01-01", 5, []coveragePeriod{{"08:30", "18:00"}}, 76},
			{"2027-02-09", 2, nil, 75},
		} {
			trip := coverageTrip{[]string{tt.date}, 480, 1260, []string{"t1"}}
			if got := openDuring(t, "holiday", trip); got != tt.want {
				t.Errorf("%s: %d places; want %d", tt.date, got, tt.want)
			}
			open := openOn(t, trip, tt.date)
			if _, listed := eligible["p048"]; !listed || !slices.Equal(open["p048"], tt.museum) {
				t.Errorf("%s: p048 opens %v; want %v", tt.date, open["p048"], tt.museum)
			}
			fallbacks := 0
			for id, periods := range open {
				weekly, carried := []coveragePeriod{}, false
				for _, o := range r9.Opening[id] {
					overnight := o.Minutes[1] > 24*60
					carried = carried || overnight && (o.Weekday == tt.weekday || o.Weekday == tt.weekday-1)
					if o.Weekday == tt.weekday {
						weekly = append(weekly, coveragePeriod{
							fmt.Sprintf("%02d:%02d", o.Minutes[0]/60, o.Minutes[0]%60),
							fmt.Sprintf("%02d:%02d", o.Minutes[1]/60, o.Minutes[1]%60),
						})
					}
				}
				// Periods past midnight are left to the calculator's own tests.
				if overridden[[2]string{id, tt.date}] || carried {
					continue
				}
				fallbacks++
				if !slices.Equal(periods, weekly) {
					t.Errorf("%s: %s opens %v; want its weekly %v", tt.date, id, periods, weekly)
				}
			}
			t.Logf("holiday: %d places on %s use their weekly hours", fallbacks, tt.date)
		}
	})

	// hcm-r9 has no shortfall window: eight eligible places never close, so
	// the narrowest window still holds enough for a proposal.
	t.Run("late and narrow windows", func(t *testing.T) {
		late := coverageTrip{[]string{"2027-03-12"}, 1380, 1440, []string{"t1"}}
		if got, want := openDuring(t, "Friday 23:00-24:00", late), 12; got != want {
			t.Errorf("late window: %d places; want %d", got, want)
		}
		night := coverageTrip{[]string{"2027-03-12"}, 120, 240, []string{"t1"}}
		openDuring(t, "Friday 02:00-04:00", night)
		open := openOn(t, night, "2027-03-12")
		allDay := []string{"p016", "p017", "p020", "p024", "p039", "p042", "p043", "p084"}
		if got := slices.Sorted(maps.Keys(open)); !slices.Equal(got, allDay) {
			t.Errorf("night window: %v; want %v", got, allDay)
		}
		for _, id := range allDay {
			weekdays := 0
			for _, o := range r9.Opening[id] {
				if o.Minutes == [2]int16{0, 24 * 60} {
					weekdays++
				}
			}
			overridden := slices.ContainsFunc(r9.Holidays.Overrides, func(h dataimport.HolidayHours) bool { return h.PlaceID == id })
			if weekdays != 7 || overridden {
				t.Errorf("%s does not stay open all day: %v", id, r9.Opening[id])
			}
		}
	})

	t.Run("every counted place has an establishing option", func(t *testing.T) {
		// The trips and windows above filled counted.
		ids := slices.Sorted(maps.Keys(counted))
		for batch := range slices.Chunk(ids, 12) {
			content, rejection := ask(t, anyTrip, "get_menu", map[string][]string{"places": batch})
			var reply struct{ Menus []coverageMenu }
			if rejection != "" {
				t.Fatalf("menu of %v rejected: %s", batch, rejection)
			}
			if err := json.Unmarshal([]byte(content), &reply); err != nil {
				t.Fatal(err)
			}
			for _, menu := range reply.Menus {
				establishes := false
				for _, o := range menu.Options {
					establishes = establishes || o.VisitChargeRelation == places.CoversVisit || !menu.AdmissionRequired && o.PriceVnd == 0
				}
				if !establishes {
					t.Errorf("%s: no option establishes the visit cost: %+v", menu.Place, menu)
				}
			}
		}

		// Places whose reviews are all unresolved are never candidates.
		checked := map[string]bool{}
		for _, review := range r9.Prices.Options {
			if review.Effect != "unresolved" {
				index := slices.IndexFunc(r9.Options, func(o dataimport.Option) bool { return o.ID == review.ItemID })
				checked[r9.Options[index].PlaceID] = true
			}
		}
		var unresolved []string
		for _, p := range r9.Places {
			if checked[p.ID] {
				continue
			}
			unresolved = append(unresolved, p.ID)
			if _, listed := eligible[p.ID]; listed {
				t.Errorf("unresolved place %s is eligible", p.ID)
			}
		}
		if len(unresolved) == 0 {
			t.Fatal("hcm-r9 has no unresolved place to exclude")
		}
		if _, rejection := ask(t, anyTrip, "get_menu", map[string]string{"place": unresolved[0]}); rejection != planning.AgentToolResourceNotAllowed {
			t.Errorf("menu of unresolved place %s: rejection %q", unresolved[0], rejection)
		}

		var eateries []string
		for id, kind := range eligible {
			if slices.Contains([]string{"cafe", "street_food", "restaurant", "nightlife"}, kind) {
				eateries = append(eateries, id)
			}
		}
		slices.Sort(eateries)
		// These three are streets with verified free entry.
		if !slices.Equal(eateries, []string{"p099", "p108", "p144"}) {
			t.Errorf("eligible eateries and nightlife venues: %v", eateries)
		}
		t.Logf("checked %d counted places; %d unresolved places excluded", len(ids), len(unresolved))
	})
}
