package domain

import (
	"fmt"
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

// Before reports whether d is an earlier date than o.
func (d LocalDate) Before(o LocalDate) bool {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Before(time.Date(o.Year, o.Month, o.Day, 0, 0, 0, 0, time.UTC))
}

// dayNumber counts the civil dates since 1970-01-01.
func (d LocalDate) dayNumber() int {
	return int(time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Unix() / (minutesPerDay * 60))
}

// AddDays returns the civil date n days after d, or before it when n is
// negative.
func (d LocalDate) AddDays(n int) LocalDate {
	t := time.Date(d.Year, d.Month, d.Day+n, 0, 0, 0, 0, time.UTC)
	return LocalDate{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// String formats d as YYYY-MM-DD.
func (d LocalDate) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// Weekday returns the day of the week of d.
func (d LocalDate) Weekday() time.Weekday {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Weekday()
}

const (
	// ViolationScheduleEmpty means the draft has no stop on any date.
	ViolationScheduleEmpty ViolationCode = "scheduleEmpty"
	// ViolationTripDatePast means the first trip date is before the
	// evaluation instant's local date.
	ViolationTripDatePast ViolationCode = "tripDatePast"
	// ViolationStopOrder means a stop starts before the previous stop in
	// visit order starts.
	ViolationStopOrder ViolationCode = "stopOrder"
	// ViolationStopOverlap means a stop starts before the previous stop ends
	// but not before it starts.
	ViolationStopOverlap ViolationCode = "stopOverlap"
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
	// ViolationRain means an outdoor stop overlaps an hour inside the
	// forecast horizon whose rain probability is above 60%.
	ViolationRain ViolationCode = "rain"
	// ViolationHolidayClosure means the place has a verified closure on a
	// public holiday on which the stop occurs.
	ViolationHolidayClosure ViolationCode = "holidayClosure"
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

// HolidayCalendar is the active public holiday calendar release of one year.
type HolidayCalendar struct {
	// Version identifies the release, such as VN-2027-r1.
	Version string
	// CoversFrom and CoversTo are the first and last dates, inclusive, that
	// the release states holidays for. A date inside them that Holidays does
	// not list is not a holiday.
	CoversFrom LocalDate
	CoversTo   LocalDate
	Holidays   []LocalDate
}

// LocalInstant is a local date and a minute counted from its midnight.
type LocalInstant struct {
	Date   LocalDate
	Minute int
}

// minutes counts the minutes from 1970-01-01 00:00 local time.
func (i LocalInstant) minutes() int { return i.Date.dayNumber()*minutesPerDay + i.Minute }

// ForecastHour identifies the forecast for one clock hour at a place.
type ForecastHour struct {
	PlaceID PlaceID
	// Date is the civil date of the hour.
	Date LocalDate
	// Hour is the local clock hour that starts the hour, from 0 to 23.
	Hour int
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
	Facts ReleaseFacts
	// HolidayCalendars are the active calendar releases. A date no calendar
	// covers is a date without calendar coverage.
	HolidayCalendars []HolidayCalendar
	// Now is the evaluation instant, which starts the seven day forecast
	// horizon. The rules never read the clock.
	Now LocalInstant
	// RainPercent is the forecast rain probability, in percent, of each
	// clock hour that has a forecast.
	RainPercent map[ForecastHour]int
}

// WarningCode names the kind of a rule warning.
type WarningCode string

const (
	// WarningHolidayHoursUnverified means a stop falls on a public holiday
	// and its place has no verified holiday hours, so weekly hours were used.
	WarningHolidayHoursUnverified WarningCode = "holidayHoursUnverified"
	// WarningForecastUnavailable means an outdoor stop overlaps an hour
	// inside the forecast horizon that has no forecast.
	WarningForecastUnavailable WarningCode = "forecastUnavailable"
	// WarningHolidayCalendarUnavailable means no holiday calendar covers a
	// civil date on which a stop occurs, so weekly hours were used.
	WarningHolidayCalendarUnavailable WarningCode = "holidayCalendarUnavailable"
)

// Warning is uncertain evidence that does not prevent Save. StopID is empty
// when the warning concerns a whole civil date.
type Warning struct {
	Code   WarningCode
	StopID StopID
	// Date is the trip date that owns the stop or window.
	Date LocalDate
	// CivilDate is the local date on which the condition occurs when it
	// differs from Date, and is zero otherwise.
	CivilDate LocalDate
}

// CalendarUse is the holiday calendar release used for one civil date.
type CalendarUse struct {
	Date    LocalDate
	Version string
}

// FeasibilityResult is the outcome of the feasibility rules.
type FeasibilityResult struct {
	// Violations are in a deterministic order: the starting place first,
	// then each itinerary date in order and each stop in visit order.
	Violations []Violation
	// Warnings follow the same date and stop order.
	Warnings []Warning
	// HolidayCalendars lists the calendar release used for each covered
	// civil date on which a stop occurs, in order of first use.
	HolidayCalendars []CalendarUse
}

// CheckFeasibility reports every feasibility rule the draft breaks. It reads
// only its input: no database, network, file or clock.
func CheckFeasibility(in FeasibilityInput) FeasibilityResult {
	var res FeasibilityResult
	ev := &evaluation{unavailable: map[LocalDate]bool{}, used: map[LocalDate]bool{}}
	if !hasStops(in.Itinerary) {
		res.Violations = append(res.Violations, Violation{Code: ViolationScheduleEmpty})
	}
	if first, ok := firstTripDate(in.Days); ok && first.Before(in.Now.Date) {
		res.Violations = append(res.Violations, Violation{Code: ViolationTripDatePast, Date: first})
	}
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
			c := stopCheck{in: in, date: itineraryDate.Date, stop: stop, res: &res, ev: ev}
			if !isTripDate {
				c.add(ViolationOutsideTripDates, "", "")
			} else if stop.StartMinute < window.OpensAtMinute || stop.EndMinute > window.ClosesAtMinute {
				c.add(ViolationOutsideDailyWindow, "", "")
			}
			c.checkReferences()
			inOrder := !isTripDate || c.checkOrder(previous)
			if _, known := in.Facts.Places[stop.PlaceID]; isTripDate && known {
				c.checkHolidayWarnings()
				c.checkOpeningPeriods()
				if inOrder {
					c.checkTravelGap(previous, window)
				}
				c.checkRain()
			}
			previous = &itineraryDate.Stops[i]
		}
	}
	return res
}

// hasStops reports whether any date of the itinerary has a stop.
func hasStops(itinerary []ItineraryDate) bool {
	for _, date := range itinerary {
		if len(date.Stops) > 0 {
			return true
		}
	}
	return false
}

// evaluation holds what is reported once per civil date across the draft.
type evaluation struct {
	unavailable map[LocalDate]bool
	used        map[LocalDate]bool
}

// firstTripDate is the earliest trip date.
func firstTripDate(days []TripDay) (LocalDate, bool) {
	if len(days) == 0 {
		return LocalDate{}, false
	}
	first := days[0].Date
	for _, d := range days[1:] {
		if d.Date.Before(first) {
			first = d.Date
		}
	}
	return first, true
}

// stopCheck collects the violations and warnings of one stop.
type stopCheck struct {
	in   FeasibilityInput
	date LocalDate
	stop Stop
	res  *FeasibilityResult
	ev   *evaluation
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
// opening period of its place, and a stop on a verified holiday closure. The
// civil date of an opening period violation is that of the first minute of
// the stop at which the place is not open. A minute on a verified closure is
// reported as the closure only.
func (c stopCheck) checkOpeningPeriods() {
	minute, covered := firstUncovered(c.openSpans(), c.stop.StartMinute, c.stop.EndMinute)
	if !covered {
		civil := c.date.AddDays(minute / minutesPerDay)
		if !c.dayOf(civil).closed() {
			c.addOn(ViolationOpeningPeriod, "", "", civil)
		}
	}
	for _, civil := range c.civilDates() {
		if c.dayOf(civil).closed() {
			c.addOn(ViolationHolidayClosure, "", "", civil)
			break
		}
	}
}

// civilDates are the civil dates on which the stop occurs, in order.
func (c stopCheck) civilDates() []LocalDate {
	var dates []LocalDate
	for offset := c.stop.StartMinute / minutesPerDay; offset <= (c.stop.EndMinute-1)/minutesPerDay; offset++ {
		dates = append(dates, c.date.AddDays(offset))
	}
	return dates
}

// calendarDay is what the holiday calendars say about one civil date for the
// stop's place.
type calendarDay struct {
	// version is the calendar release that covers the date, empty when none.
	version string
	// holiday is true when that calendar lists the date as a holiday.
	holiday bool
	// verified is true when the place has verified hours for the holiday,
	// and hours are those hours.
	verified bool
	hours    []OpeningPeriod
}

func (d calendarDay) covered() bool { return d.version != "" }

// closed is true for a verified closure.
func (d calendarDay) closed() bool { return d.holiday && d.verified && len(d.hours) == 0 }

// dayOf reads the holiday calendars for a civil date. A date no calendar
// covers, or inside coverage and not listed, is not a holiday, and hours
// recorded for such a date are ignored.
func (c stopCheck) dayOf(civil LocalDate) calendarDay {
	var day calendarDay
	for _, cal := range c.in.HolidayCalendars {
		if civil.Before(cal.CoversFrom) || cal.CoversTo.Before(civil) {
			continue
		}
		day.version = cal.Version
		if slices.Contains(cal.Holidays, civil) {
			day.holiday = true
			day.hours, day.verified = c.in.Facts.Places[c.stop.PlaceID].HolidayHours[civil]
		}
		break
	}
	return day
}

// checkHolidayWarnings records the calendar release used for each civil date
// of the stop and reports uncertain holiday evidence. A date no calendar
// covers is reported once per civil date. A holiday without verified hours is
// reported at most once per stop.
func (c stopCheck) checkHolidayWarnings() {
	unverified := false
	for _, civil := range c.civilDates() {
		day := c.dayOf(civil)
		switch {
		case !day.covered():
			if !c.ev.unavailable[civil] {
				c.ev.unavailable[civil] = true
				c.warn(WarningHolidayCalendarUnavailable, "", civil)
			}
		case day.holiday && !day.verified && !unverified:
			unverified = true
			c.warn(WarningHolidayHoursUnverified, c.stop.ID, civil)
		}
		if day.covered() && !c.ev.used[civil] {
			c.ev.used[civil] = true
			c.res.HolidayCalendars = append(c.res.HolidayCalendars, CalendarUse{Date: civil, Version: day.version})
		}
	}
}

func (c stopCheck) warn(code WarningCode, stop StopID, civil LocalDate) {
	if civil == c.date {
		civil = LocalDate{}
	}
	c.res.Warnings = append(c.res.Warnings, Warning{Code: code, StopID: stop, Date: c.date, CivilDate: civil})
}

// openSpans are the merged spans during which the stop's place is open,
// counted from midnight at the start of the trip date. They come from the
// periods of the civil dates before, of and after the trip date: weekly
// periods, or the verified hours of a holiday, which replace the weekly
// periods of their date including periods carried over from the previous
// date. A period that extends past midnight applies on the next civil date.
// Periods that touch form one continuous span.
func (c stopCheck) openSpans() []span {
	var spans []span
	place := c.in.Facts.Places[c.stop.PlaceID]
	for offset := -1; offset <= 1; offset++ {
		civil := c.date.AddDays(offset)
		shift := offset * minutesPerDay
		periods := place.WeeklyPeriods[civil.Weekday()]
		if day := c.dayOf(civil); day.holiday && day.verified {
			periods = day.hours
		}
		limit := 3 * minutesPerDay
		if next := c.dayOf(civil.AddDays(1)); next.holiday && next.verified {
			limit = (offset + 1) * minutesPerDay
		}
		for _, p := range periods {
			if s := (span{p.OpensAtMinute + shift, min(p.ClosesAtMinute+shift, limit)}); s.start < s.end {
				spans = append(spans, s)
			}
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

const (
	// forecastHorizonMinutes is the seven days after the evaluation instant.
	forecastHorizonMinutes = 7 * minutesPerDay
	// rainLimitPercent is the highest rain probability a stop may overlap.
	rainLimitPercent = 60
)

// checkRain rejects an outdoor stop that overlaps a clock hour inside the
// forecast horizon with a rain probability above 60%, and warns when such an
// hour has no forecast. Stops and hours are half-open, an hour that overlaps
// the horizon counts as inside it, and each result is reported at most once
// per stop for its first hour. Indoor stops are not checked.
func (c stopCheck) checkRain() {
	if !c.in.Facts.Places[c.stop.PlaceID].Outdoor {
		return
	}
	var rainDate, missingDate LocalDate
	var rain, missing bool
	for _, hour := range ForecastHoursInHorizon(c.stop.PlaceID, c.in.Now, c.date, c.stop) {
		percent, forecast := c.in.RainPercent[hour]
		switch {
		case !forecast && !missing:
			missing, missingDate = true, hour.Date
		case forecast && percent > rainLimitPercent && !rain:
			rain, rainDate = true, hour.Date
		}
	}
	if rain {
		c.addOn(ViolationRain, "", "", rainDate)
	}
	if missing {
		c.warn(WarningForecastUnavailable, c.stop.ID, missingDate)
	}
}

// ForecastHoursInHorizon lists, in order, the clock hours of the stop that
// overlap the forecast horizon, which is the seven days after now. The date
// is the trip date that owns the stop, and an hour that overlaps the horizon
// counts as inside it. Both the rain rule and the retrieval of forecasts use
// it, so the rule and the forecasts requested for it cannot disagree.
func ForecastHoursInHorizon(place PlaceID, now LocalInstant, date LocalDate, stop Stop) []ForecastHour {
	horizonStart := now.minutes()
	horizonEnd := horizonStart + forecastHorizonMinutes
	tripStart := date.dayNumber() * minutesPerDay
	var hours []ForecastHour
	for hour := stop.StartMinute / 60; hour <= (stop.EndMinute-1)/60; hour++ {
		start := tripStart + hour*60
		if start+60 <= horizonStart || start >= horizonEnd {
			continue
		}
		hours = append(hours, ForecastHour{
			PlaceID: place, Date: date.AddDays(hour * 60 / minutesPerDay), Hour: hour * 60 % minutesPerDay / 60,
		})
	}
	return hours
}

// checkOrder reports a stop that starts before the previous stop in visit
// order starts, or that starts before it ends. It reports whether the pair is
// in order, because a pair that is not in order gets no travel gap.
func (c stopCheck) checkOrder(previous *Stop) bool {
	switch {
	case previous == nil || c.stop.StartMinute >= previous.EndMinute:
		return true
	case c.stop.StartMinute < previous.StartMinute:
		c.add(ViolationStopOrder, "", "")
	default:
		c.add(ViolationStopOverlap, "", "")
	}
	return false
}
