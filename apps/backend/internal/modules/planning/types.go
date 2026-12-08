// Package planning is Itinerary Planning: it evaluates a draft itinerary
// against the checked release, the holiday calendars, the forecast and the
// group's limits. The pure rules live in the private domain package; this
// package supplies their inputs through consumer-owned ports.
package planning

import "github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"

// The draft and result types are those of the Schedule Rules. They are
// aliased here because the rules package is private to Itinerary Planning and
// its callers still have to name the values they pass and read.
type (
	// LocalDate is a civil date in Ho Chi Minh City.
	LocalDate = domain.LocalDate
	// TripDay is one trip date with its daily window in minutes.
	TripDay = domain.TripDay
	// ItineraryDate holds the stops of one itinerary date in visit order.
	ItineraryDate = domain.ItineraryDate
	// Stop is one draft stop with the options each participant selected.
	Stop = domain.Stop
	// StopID identifies a draft stop.
	StopID = domain.StopID
	// PlaceID identifies a checked place.
	PlaceID = domain.PlaceID
	// OptionID identifies a priced option of a checked place.
	OptionID = domain.OptionID
	// ParticipantID identifies a trip participant.
	ParticipantID = domain.ParticipantID
	// Vnd is an amount of Vietnamese dong.
	Vnd = domain.Vnd
	// ReleaseFacts are the facts of the active release the rules read.
	ReleaseFacts = domain.ReleaseFacts
	// Leg is a directed pair of places.
	Leg = domain.Leg
	// Violation is one broken rule. Any violation prevents Save.
	Violation = domain.Violation
	// ViolationCode names the kind of a violation.
	ViolationCode = domain.ViolationCode
	// Warning is uncertain evidence that does not prevent Save.
	Warning = domain.Warning
	// WarningCode names the kind of a warning.
	WarningCode = domain.WarningCode
	// StopSpending is the cost of one stop for every participant.
	StopSpending = domain.StopSpending
	// CalendarUse is the holiday calendar release used for one civil date.
	CalendarUse = domain.CalendarUse
	// HolidayCalendar is the active public holiday calendar release of one year.
	HolidayCalendar = domain.HolidayCalendar
)

// NewLocalDate returns the civil date of the given year, month and day.
var NewLocalDate = domain.NewLocalDate
