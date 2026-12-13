package domain_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// FEAT-006-T03.4-AC-01: the opening of a civil date follows the rules of a stop
// check: overnight periods carry over, verified holiday hours replace them and
// nothing runs past midnight.
func TestOpeningOn(t *testing.T) {
	// 2026-12-20 is a Sunday.
	sunday := domain.NewLocalDate(2026, time.December, 20)
	monday, tuesday := sunday.AddDays(1), sunday.AddDays(2)
	night := domain.PlaceFacts{
		WeeklyPeriods: map[time.Weekday][]domain.OpeningPeriod{
			time.Sunday: {period(1080, 1560)}, time.Monday: {period(600, 720)}, time.Tuesday: {period(1320, 1500)},
		},
	}
	holiday := func(hours ...domain.OpeningPeriod) (domain.PlaceFacts, []domain.HolidayCalendar) {
		facts := night
		facts.HolidayHours = map[domain.LocalDate][]domain.OpeningPeriod{monday: hours}
		return facts, []domain.HolidayCalendar{{
			Version: "VN-2026-r1", CoversFrom: domain.NewLocalDate(2026, time.January, 1),
			CoversTo: domain.NewLocalDate(2026, time.December, 31), Holidays: []domain.LocalDate{monday},
		}}
	}
	closed, calendar := holiday()
	special, _ := holiday(period(840, 900))
	cases := map[string]struct {
		facts     domain.PlaceFacts
		calendars []domain.HolidayCalendar
		date      domain.LocalDate
		want      []domain.OpeningPeriod
	}{
		"an overnight period ends at midnight":  {night, nil, sunday, []domain.OpeningPeriod{period(1080, 1440)}},
		"the carried part opens the next date":  {night, nil, monday, []domain.OpeningPeriod{period(0, 120), period(600, 720)}},
		"an uncovered date uses weekly hours":   {closed, nil, monday, []domain.OpeningPeriod{period(0, 120), period(600, 720)}},
		"a verified closure drops carried time": {closed, calendar, monday, nil},
		"verified holiday hours replace":        {special, calendar, monday, []domain.OpeningPeriod{period(840, 900)}},
		"the day after keeps its own period":    {closed, calendar, tuesday, []domain.OpeningPeriod{period(1320, 1440)}},
		"a day without periods is closed":       {domain.PlaceFacts{}, nil, sunday, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := domain.OpeningOn("p1", tc.facts, tc.calendars, tc.date)
			if len(got) != len(tc.want) || (len(got) > 0 && !reflect.DeepEqual(got, tc.want)) {
				t.Errorf("opening = %v, want %v", got, tc.want)
			}
		})
	}
}
