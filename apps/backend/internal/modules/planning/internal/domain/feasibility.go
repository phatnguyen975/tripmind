package domain

import (
	"slices"
	"time"
)

// LocalDate is a civil date in Ho Chi Minh City, which is UTC+7 all year.
// The rules work in civil dates and minutes and never load a time zone.
// The zero value is no date.
type LocalDate struct {
	Year  int
	Month time.Month
	Day   int
}

const minutesPerDay = 1440

// NewLocalDate returns the civil date of the given year, month and day.
func NewLocalDate(year int, month time.Month, day int) LocalDate {
	return LocalDate{Year: year, Month: month, Day: day}
}

// AddDays returns the civil date n days after d, or before it when n is
// negative.
func (d LocalDate) AddDays(n int) LocalDate {
	t := time.Date(d.Year, d.Month, d.Day+n, 0, 0, 0, 0, time.UTC)
	return LocalDate{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// Weekday returns the day of the week of d.
func (d LocalDate) Weekday() time.Weekday {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Weekday()
}

const (
	// ViolationOutsideTripDates means a stop is on a date that is no longer
	// a trip date.
	ViolationOutsideTripDates ViolationCode = "outsideTripDates"
	// ViolationOutsideDailyWindow means a stop does not lie within its
	// date's daily window.
	ViolationOutsideDailyWindow ViolationCode = "outsideDailyWindow"
	// ViolationPlaceNotInRelease means a stop's place, or the starting
	// place, is not in the active release.
	ViolationPlaceNotInRelease ViolationCode = "placeNotInRelease"
	// ViolationOptionNotInRelease means a selected option is not in the
	// active release.
	ViolationOptionNotInRelease ViolationCode = "optionNotInRelease"
	// ViolationOpeningPeriod means a stop does not fit one applicable
	// opening period of its place, including a break or a closed day.
	ViolationOpeningPeriod ViolationCode = "openingPeriod"
	// ViolationTravelGap means the gap from the starting point or the
	// previous stop is shorter than the motorbike travel time.
	ViolationTravelGap ViolationCode = "travelGap"
	// ViolationOptionWrongPlace means a selected option belongs to another
	// place than its stop's.
	ViolationOptionWrongPlace ViolationCode = "optionWrongPlace"
)

// TripDay is one trip date and its daily window. Minutes count from midnight
// at the start of Date, and a close above 1440 falls on the next civil date.
type TripDay struct {
	Date           LocalDate
	OpensAtMinute  int
	ClosesAtMinute int
}

// ItineraryDate holds the stops of one itinerary date in visit order.
type ItineraryDate struct {
	Date  LocalDate
	Stops []Stop
}

// FeasibilityInput is everything the feasibility rules read.
type FeasibilityInput struct {
	// Days are the trip dates with their daily windows.
	Days []TripDay
	// Itinerary is the draft, in date order.
	Itinerary []ItineraryDate
	// StartPlaceID is the starting point of every trip date.
	StartPlaceID PlaceID
	// Participants are the trip participants in their display order.
	Participants []ParticipantID
	// Facts are the release facts, the same maps the spending calculation
	// reads.
	Facts PriceFacts
}

// FeasibilityResult is the outcome of the feasibility rules.
type FeasibilityResult struct {
	// Violations are in a deterministic order: the starting place first,
	// then each itinerary date in order and each stop in visit order.
	Violations []Violation
}

// CheckFeasibility reports every feasibility rule the draft breaks. It reads
// only its input: no database, network, file or clock.
func CheckFeasibility(in FeasibilityInput) FeasibilityResult {
	var res FeasibilityResult
	if _, ok := in.Facts.Places[in.StartPlaceID]; !ok {
		res.Violations = append(res.Violations, Violation{Code: ViolationPlaceNotInRelease})
	}
	windows := make(map[LocalDate]TripDay, len(in.Days))
	for _, d := range in.Days {
		windows[d.Date] = d
	}
	for _, itineraryDate := range in.Itinerary {
		window, isTripDate := windows[itineraryDate.Date]
		var previous *Stop
		for i := range itineraryDate.Stops {
			stop := itineraryDate.Stops[i]
			c := stopCheck{in: in, date: itineraryDate.Date, stop: stop, res: &res}
			if !isTripDate {
				c.add(ViolationOutsideTripDates, "", "")
			} else if stop.StartMinute < window.OpensAtMinute || stop.EndMinute > window.ClosesAtMinute {
				c.add(ViolationOutsideDailyWindow, "", "")
			}
			c.checkReferences()
			if _, known := in.Facts.Places[stop.PlaceID]; isTripDate && known {
				c.checkOpeningPeriods()
				c.checkTravelGap(previous, window)
			}
			previous = &itineraryDate.Stops[i]
		}
	}
	return res
}

// stopCheck collects the violations of one stop.
type stopCheck struct {
	in   FeasibilityInput
	date LocalDate
	stop Stop
	res  *FeasibilityResult
}

func (c stopCheck) add(code ViolationCode, participant ParticipantID, option OptionID) {
	c.addOn(code, participant, option, LocalDate{})
}

// addOn adds a violation that occurs on a civil date. The civil date is
// recorded only when it differs from the trip date.
func (c stopCheck) addOn(code ViolationCode, participant ParticipantID, option OptionID, civil LocalDate) {
	if civil == c.date {
		civil = LocalDate{}
	}
	c.res.Violations = append(c.res.Violations, Violation{
		Code:          code,
		StopID:        c.stop.ID,
		ParticipantID: participant,
		OptionID:      option,
		Date:          c.date,
		CivilDate:     civil,
	})
}

// checkReferences reports a place or option that is not in the active
// release and an option that belongs to another place. It reads the same
// fact maps as the spending calculation, so the two cannot disagree. Options
// follow the participant order, then the selection order.
func (c stopCheck) checkReferences() {
	facts := c.in.Facts
	if _, ok := facts.Places[c.stop.PlaceID]; !ok {
		c.add(ViolationPlaceNotInRelease, "", "")
	}
	for _, participant := range c.in.Participants {
		for _, id := range c.stop.Selections[participant] {
			opt, ok := facts.Options[id]
			switch {
			case !ok:
				c.add(ViolationOptionNotInRelease, participant, id)
			case opt.PlaceID != c.stop.PlaceID:
				c.add(ViolationOptionWrongPlace, participant, id)
			}
		}
	}
}

// span is a half-open range of minutes counted from midnight at the start of
// a trip date.
type span struct{ start, end int }

// checkOpeningPeriods reports a stop that does not fit one applicable
// opening period of its place. The civil date is that of the first minute of
// the stop the place is not open.
func (c stopCheck) checkOpeningPeriods() {
	open := c.openSpans()
	minute, covered := firstUncovered(open, c.stop.StartMinute, c.stop.EndMinute)
	if covered {
		return
	}
	c.addOn(ViolationOpeningPeriod, "", "", c.date.AddDays(minute/minutesPerDay))
}

// openSpans are the merged spans during which the stop's place is open,
// counted from midnight at the start of the trip date. They come from the
// weekly periods of the civil dates before, of and after the trip date, so a
// period from the previous civil date that extends past midnight applies.
// Periods that touch form one continuous span.
func (c stopCheck) openSpans() []span {
	var spans []span
	place := c.in.Facts.Places[c.stop.PlaceID]
	for offset := -1; offset <= 1; offset++ {
		shift := offset * minutesPerDay
		for _, p := range place.WeeklyPeriods[c.date.AddDays(offset).Weekday()] {
			spans = append(spans, span{p.OpensAtMinute + shift, p.ClosesAtMinute + shift})
		}
	}
	slices.SortFunc(spans, func(a, b span) int { return a.start - b.start })
	var merged []span
	for _, s := range spans {
		if n := len(merged); n > 0 && s.start <= merged[n-1].end {
			merged[n-1].end = max(merged[n-1].end, s.end)
			continue
		}
		merged = append(merged, s)
	}
	return merged
}

// firstUncovered returns the first minute of [start, end) outside the merged
// spans, or false for covered when every minute is inside them.
func firstUncovered(open []span, start, end int) (minute int, covered bool) {
	for _, s := range open {
		if s.start <= start && start < s.end {
			if end <= s.end {
				return 0, true
			}
			return s.end, false
		}
	}
	return start, false
}

// checkTravelGap reports a gap shorter than the motorbike travel time from
// the starting point, for a date's first stop, or from the previous stop. The
// gap from the starting point is not checked when the stop starts before the
// window opens, and no gap is checked from or to a place absent from the
// release or without a travel time.
func (c stopCheck) checkTravelGap(previous *Stop, window TripDay) {
	from, gapStart := c.in.StartPlaceID, window.OpensAtMinute
	if previous != nil {
		from, gapStart = previous.PlaceID, previous.EndMinute
	}
	if previous == nil && c.stop.StartMinute < window.OpensAtMinute {
		return
	}
	_, fromKnown := c.in.Facts.Places[from]
	travel, ok := c.in.Facts.TravelMinutes[Leg{From: from, To: c.stop.PlaceID}]
	if !fromKnown || !ok || c.stop.StartMinute-gapStart >= travel {
		return
	}
	c.add(ViolationTravelGap, "", "")
}
