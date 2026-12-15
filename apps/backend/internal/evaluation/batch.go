// Package evaluation adapts the published evaluation inputs of the
// Evaluation Runner to the shared planner.
package evaluation

import (
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// Inputs are the paths of one evaluation batch.
type Inputs struct {
	// DataDir holds the shared checked dataset and weather.json.
	DataDir       string
	RequestsFile  string
	CalendarFiles []string
}

// Batch is one validated evaluation batch.
type Batch struct {
	Places    []Place
	Items     []Item
	Travel    Travel
	Weather   map[planning.LocalDate]HourlyRain
	Calendars []dataimport.Calendar
	// Requests keeps the order of the requests file.
	Requests []Request
}

// Place is one checked place of the shared dataset.
type Place struct {
	ID   planning.PlaceID
	Name string
	// NameEN is nil when the dataset has no English name.
	NameEN     *string
	Category   string
	CategoryVI string
	District   string
	Address    string
	// Description is what search_places tells the model about the place.
	Description     string
	Lat, Lon        float64
	Outdoor         bool
	PriceLevel      int
	DurationMinutes int
	Interests       []string
	// Opening holds the published periods of each weekday.
	Opening map[time.Weekday][]Period
}

// Period is one opening period in minutes from 00:00 of its weekday. ClosesAt
// exceeds 24 hours when the period closes on the next day.
type Period struct {
	OpensAt, ClosesAt int
}

// Item is one priced item of a place.
type Item struct {
	ID       planning.OptionID
	PlaceID  planning.PlaceID
	Name     string
	Kind     string
	PriceVnd planning.Vnd
}

// Travel holds directed motorbike times. Minutes[i][j] goes from PlaceIDs[i]
// to PlaceIDs[j] and is nil when no route is known.
type Travel struct {
	PlaceIDs []planning.PlaceID
	Minutes  [][]*int
}

// HourlyRain is the rain probability of each hour of one day in percent. A nil
// hour has no value.
type HourlyRain [24]*int

// Request is one evaluation request.
type Request struct {
	// Line is the line of the request in the requests file, counted from 1.
	Line          int
	ID            string
	AsOf          planning.LocalDate
	Dates         []planning.LocalDate
	FromMinute    int
	ToMinute      int
	StartingPoint planning.PlaceID
	Budget        Budget
	// Interests lists the interests of each member by member ID.
	Interests map[string][]string
}

// BudgetKind tells an individual budget from a group budget.
type BudgetKind string

// The budget kinds of the request format.
const (
	IndividualBudget BudgetKind = "individual"
	GroupBudget      BudgetKind = "group"
)

// IndividualMemberID is the only participant of an individual request.
const IndividualMemberID = "me"

// Budget is the spending limit of a request.
type Budget struct {
	Kind BudgetKind
	// LimitVnd is the amount of an individual or the total of a group.
	LimitVnd planning.Vnd
	// Members keeps the order of the request.
	Members []Member
}

// Member is one participant. CapVnd is nil without a personal cap.
type Member struct {
	ID     string
	CapVnd *planning.Vnd
}

// LoadBatch reads and validates one batch. It only reads the input files. A
// rejected batch returns an *InputError that lists the violations.
func LoadBatch(in Inputs) (Batch, error) {
	var batch Batch
	var r report
	loadDataset(in.DataDir, &batch, &r)
	weather := loadWeather(in.DataDir, &r)
	batch.Weather = weather.days
	loadCalendars(in.CalendarFiles, &batch, &r)
	loadRequests(in.RequestsFile, batch.Travel.PlaceIDs, &batch, &r)
	checkRain(in.RequestsFile, batch.Requests, weather, &r)
	if len(r.violations) > 0 {
		return Batch{}, &InputError{Violations: r.violations}
	}
	return batch, nil
}
