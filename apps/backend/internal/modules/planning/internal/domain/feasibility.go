package domain

import "time"

// LocalDate is a civil date in Ho Chi Minh City, which is UTC+7 all year.
// The rules work in civil dates and minutes and never load a time zone.
// The zero value is no date.
type LocalDate struct {
	Year  int
	Month time.Month
	Day   int
}

// NewLocalDate returns the civil date of the given year, month and day.
func NewLocalDate(year int, month time.Month, day int) LocalDate {
	return LocalDate{Year: year, Month: month, Day: day}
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
		for _, stop := range itineraryDate.Stops {
			c := stopCheck{in: in, date: itineraryDate.Date, stop: stop, res: &res}
			if !isTripDate {
				c.add(ViolationOutsideTripDates, "", "")
			} else if stop.StartMinute < window.OpensAtMinute || stop.EndMinute > window.ClosesAtMinute {
				c.add(ViolationOutsideDailyWindow, "", "")
			}
			c.checkReferences()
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
	c.res.Violations = append(c.res.Violations, Violation{
		Code:          code,
		StopID:        c.stop.ID,
		ParticipantID: participant,
		OptionID:      option,
		Date:          c.date,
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
