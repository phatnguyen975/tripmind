//go:build integration

package placesintegration

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

var weekdayNames = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

// minutes reads "HH:MM", where the closing time of an overnight period can
// exceed 24:00.
func minutes(t *testing.T, clock string) int {
	t.Helper()
	hours, mins, ok := strings.Cut(clock, ":")
	h, errH := strconv.Atoi(hours)
	m, errM := strconv.Atoi(mins)
	if !ok || errH != nil || errM != nil {
		t.Fatalf("bad time %q", clock)
	}
	return h*60 + m
}

// openAt is an independent statement of the weekly predicate of the data
// impact record. weekday 0 means any weekday and minute -1 any time. A
// period includes its opening minute, excludes its closing minute and, when
// it closes after 24:00, also covers the start of the following weekday.
func openAt(t *testing.T, place dataimport.Place, weekday, minute int) bool {
	t.Helper()
	for day, name := range weekdayNames {
		for _, period := range place.Hours[name] {
			opens, closes := minutes(t, period[0]), minutes(t, period[1])
			today, tomorrow := day+1, (day+1)%7+1
			// The period on its own weekday.
			if weekday == 0 || weekday == today {
				if minute < 0 || (opens <= minute && minute < closes) {
					return true
				}
			}
			// The part of an overnight period that falls on the next weekday.
			if closes > 1440 && (weekday == 0 || weekday == tomorrow) {
				if minute < 0 || minute+1440 < closes {
					return true
				}
			}
		}
	}
	return false
}

func clock(minute int) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }

func (s *placesStore) openIDs(query string) []string {
	s.t.Helper()
	ids := idsOf(s.traverse(query, 50))
	if unique := slices.Compact(sorted(ids)); len(unique) != len(ids) {
		s.t.Fatalf("%s: a place appears more than once in %v", query, ids)
	}
	return ids
}

func contains(ids []string, id string) bool { return slices.Contains(ids, id) }

// TestOpeningFilterNamedExamples covers T02.4-A to T02.4-D on hcm-r1.
func TestOpeningFilterNamedExamples(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()

	// T02.4-A: p002 opens on Tuesday 08:00-11:30 and 13:00-17:00.
	for _, at := range []struct {
		time string
		open bool
	}{{"08:00", true}, {"11:29", true}, {"13:00", true}, {"07:59", false}, {"11:30", false}, {"12:00", false}, {"17:00", false}} {
		if got := contains(store.openIDs("weekday=tue&time="+at.time), "p002"); got != at.open {
			t.Fatalf("p002 on Tuesday at %s: listed = %v, want %v", at.time, got, at.open)
		}
	}
	// T02.4-B: p008 has no period on Monday.
	if contains(store.openIDs("weekday=mon&time=10:00"), "p008") {
		t.Fatal("p008 is closed on Monday but was listed at 10:00")
	}
	// T02.4-C: p144 opens 19:00-26:00 every day.
	for _, at := range []struct {
		query string
		open  bool
	}{{"weekday=mon&time=01:59", true}, {"weekday=mon&time=02:00", false}, {"weekday=mon&time=19:00", true}, {"weekday=sun&time=19:00", true}, {"weekday=tue&time=01:00", true}} {
		if got := contains(store.openIDs(at.query), "p144"); got != at.open {
			t.Fatalf("p144 for %s: listed = %v, want %v", at.query, got, at.open)
		}
	}
	// T02.4-D: museums in Quận 1.
	museums := "type=museum&district=Qu%E1%BA%ADn+1"
	for query, want := range map[string][]string{
		museums + "&weekday=mon": {"p003", "p004", "p006"},
		museums + "&time=20:00":  {"p006"},
		museums + "&priceLevel=1&priceLevel=2&weekday=mon&time=10:00": {"p003", "p004"},
	} {
		if got := sorted(store.openIDs(query)); !slices.Equal(got, want) {
			t.Fatalf("%s = %v, want %v", query, got, want)
		}
	}
}

// TestOpeningFilterMatchesTheStoredPeriods covers T02.4-E: the 49 overnight
// periods of hcm-r1 and every weekday and boundary time are checked against
// the stored periods, not only the named examples.
func TestOpeningFilterMatchesTheStoredPeriods(t *testing.T) {
	store := newPlacesStore(t)
	base := store.seedHcmR1()

	overnight := 0
	for _, p := range base.Places {
		for day, name := range weekdayNames {
			for _, period := range p.Hours[name] {
				closes := minutes(t, period[1])
				if closes <= 1440 {
					continue
				}
				overnight++
				next, last := weekdayNames[(day+1)%7], closes-1440-1
				// The final covered minute of the following weekday matches.
				query := fmt.Sprintf("type=%s&district=%s&weekday=%s&time=%s", p.Category, url.QueryEscape(p.District), next, clock(last))
				if !contains(store.openIDs(query), p.ID) {
					t.Fatalf("%s is open until %s on %s, but %s %s did not list it", p.ID, clock(closes-1440), next, next, clock(last))
				}
			}
		}
	}
	if overnight != 49 {
		t.Fatalf("hcm-r1 has %d overnight periods, want 49", overnight)
	}

	times := []int{-1}
	for hour := range 24 {
		times = append(times, hour*60, hour*60+30)
	}
	times = append(times, 59, 60, 61, 89, 90, 91, 119, 120, 121, 1439)
	for weekday := 0; weekday <= 7; weekday++ {
		for _, minute := range times {
			if weekday == 0 && minute < 0 {
				continue
			}
			var query []string
			if weekday > 0 {
				query = append(query, "weekday="+weekdayNames[weekday-1])
			}
			if minute >= 0 {
				query = append(query, "time="+clock(minute))
			}
			var want []string
			for _, id := range store.browseOrder("vi") {
				for _, p := range base.Places {
					if p.ID == id && openAt(t, p, weekday, minute) {
						want = append(want, id)
					}
				}
			}
			if got := store.openIDs(strings.Join(query, "&")); !slices.Equal(got, want) {
				t.Fatalf("%s returned %d places, want %d:\n got %v\nwant %v", strings.Join(query, "&"), len(got), len(want), got, want)
			}
		}
	}
}

// TestOpeningFilterRejectsMalformedValues covers T02.4-E.
func TestOpeningFilterRejectsMalformedValues(t *testing.T) {
	store := newPlacesStore(t)
	store.seedHcmR1()
	for query, want := range map[string]string{
		"weekday=funday": "weekday", "weekday=Mon": "weekday", "time=24:30": "time", "time=24:00": "time", "time=9:00": "time", "time=10:60": "time",
	} {
		response := store.getPlaces(query, "")
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"name":"`+want+`"`) ||
			strings.Contains(response.Body.String(), `"items"`) {
			t.Fatalf("%s: status=%d body=%s", query, response.Code, response.Body.String())
		}
	}
}

// TestOpeningFilterEdgeCasesOnFixturePlaces covers the T02.4-A and T02.4-C
// cases that hcm-r1 does not contain: a period that closes exactly at 24:00
// with nothing after it, and a place open on Monday only through Sunday's
// overnight period.
func TestOpeningFilterEdgeCasesOnFixturePlaces(t *testing.T) {
	store := newPlacesStore(t)
	release := cloneRelease(t, loadRepositoryRelease(t))
	release.Version = "hcm-fx-r1"
	release.Prices.Version, release.Holidays.Version = release.Version, release.Version
	closedAtMidnight, sundayNight := &release.Places[0], &release.Places[1]
	closedAtMidnight.Hours = weeklyHours(map[string][][]string{"tue": {{"08:00", "24:00"}}})
	sundayNight.Hours = weeklyHours(map[string][][]string{"sun": {{"20:00", "26:00"}}})
	store.publishRelease(release)
	midnightID, nightID := closedAtMidnight.ID, sundayNight.ID

	for _, tt := range []struct {
		query string
		id    string
		want  bool
	}{
		{"weekday=tue&time=23:59", midnightID, true},
		{"weekday=wed&time=00:00", midnightID, false}, // closes exactly at 24:00 and does not spill
		{"weekday=wed", midnightID, false},
		{"time=00:00", midnightID, false},
		{"weekday=mon&time=00:00", nightID, true}, // Sunday's period reaches into Monday
		{"weekday=mon&time=01:59", nightID, true},
		{"weekday=mon&time=02:00", nightID, false},
		{"weekday=mon", nightID, true}, // open on Monday only through Sunday's period
		{"weekday=sun&time=19:59", nightID, false},
		{"weekday=sun&time=20:00", nightID, true},
		{"time=01:00", nightID, true},
	} {
		if got := contains(store.openIDs(tt.query), tt.id); got != tt.want {
			t.Fatalf("%s: %s listed = %v, want %v", tt.query, tt.id, got, tt.want)
		}
	}
}

// weeklyHours adds the empty weekdays a release requires.
func weeklyHours(open map[string][][]string) map[string][][]string {
	hours := map[string][][]string{}
	for _, name := range weekdayNames {
		hours[name] = open[name]
		if hours[name] == nil {
			hours[name] = [][]string{}
		}
	}
	return hours
}
