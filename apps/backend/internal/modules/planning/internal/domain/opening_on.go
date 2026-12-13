package domain

// OpeningOn lists the periods during which a place is open on one civil date,
// in minutes from that date's midnight and none past the next one. It applies
// the rules of a stop check: overnight periods carry over, verified holiday
// hours replace them and periods that touch form one.
func OpeningOn(place PlaceID, facts PlaceFacts, calendars []HolidayCalendar, date LocalDate) []OpeningPeriod {
	check := stopCheck{
		in:   FeasibilityInput{Facts: ReleaseFacts{Places: map[PlaceID]PlaceFacts{place: facts}}, HolidayCalendars: calendars},
		date: date, stop: Stop{PlaceID: place},
	}
	var open []OpeningPeriod
	for _, s := range check.openSpans() {
		if from, to := max(s.start, 0), min(s.end, minutesPerDay); from < to {
			open = append(open, OpeningPeriod{OpensAtMinute: from, ClosesAtMinute: to})
		}
	}
	return open
}
