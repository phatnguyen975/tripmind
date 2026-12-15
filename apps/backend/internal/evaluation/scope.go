package evaluation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// The identifiers of the one checked release a scope holds.
const (
	releaseID      = "evaluation-dataset"
	releaseVersion = "evaluation"
)

// hoChiMinh is the zone of the planning clock, UTC+7 all year. It is built
// from its offset, so no time zone database is needed.
var hoChiMinh = time.FixedZone("ICT", 7*60*60)

// Scope is the isolated planner state of one request: the supplied dataset,
// weather, calendars and request behind the read ports of the shared planner.
// It does not change after NewScope, and every read returns its own copy, so
// it is safe for concurrent use.
type Scope struct {
	data  *scopeData
	clock func() time.Time
}

// scopeData is what the ports read. Nothing writes to it.
type scopeData struct {
	// release holds the places of the dataset in ID order.
	release   []planning.AgentPlace
	travel    map[planning.Leg]int
	calendars []calendar
	rain      map[planning.LocalHour]int
	request   Request
	// now is 00:00 of asOf, the instant the request is planned at.
	now time.Time
}

// NewScope builds the scope of one request of a validated batch. The clock
// measures processing time and takes no part in any rule; nil uses time.Now.
func NewScope(batch Batch, request Request, clock func() time.Time) (*Scope, error) {
	seen := map[string]bool{}
	for _, member := range request.Budget.Members {
		// The profile tool compares accounts without letter case.
		key := strings.ToLower(member.ID)
		if seen[key] {
			return nil, errors.New("two member ids differ only in letter case")
		}
		seen[key] = true
	}
	if clock == nil {
		clock = time.Now
	}
	asOf := request.AsOf
	data := &scopeData{
		release:   releaseOf(batch),
		travel:    travelOf(batch.Travel),
		calendars: calendarsOf(batch.Calendars),
		rain:      rainOf(batch.Weather),
		request:   copyRequest(request),
		now:       time.Date(asOf.Year, asOf.Month, asOf.Day, 0, 0, 0, 0, hoChiMinh),
	}
	return &Scope{data: data, clock: clock}, nil
}

// releaseOf maps the dataset to the facts of a checked release. A ticket item
// covers the visit and every other item is an add-on, so each place has a
// default visit charge of zero and the listed ticket price adds nothing.
func releaseOf(batch Batch) []planning.AgentPlace {
	options := map[planning.PlaceID][]places.PlanningOption{}
	for _, item := range batch.Items {
		relation := places.AddOn
		if item.Kind == "ticket" {
			relation = places.CoversVisit
		}
		options[item.PlaceID] = append(options[item.PlaceID], places.PlanningOption{
			ID: string(item.ID), PlaceID: string(item.PlaceID), Name: item.Name,
			PriceVND: int64(item.PriceVnd), VisitChargeRelation: relation,
		})
	}
	release := make([]planning.AgentPlace, len(batch.Places))
	for i, place := range batch.Places {
		facts := places.PlanningPlace{
			ID: string(place.ID), NameVI: place.Name, NameEN: copyOf(place.NameEN), Latitude: place.Lat, Longitude: place.Lon,
			Outdoor: place.Outdoor, TypicalDurationMin: place.DurationMinutes, DefaultVisitChargeVND: new(int64),
		}
		for weekday, periods := range place.Opening {
			// The planner numbers the weekdays from Monday.
			day := (int(weekday) + 6) % 7
			for _, period := range periods {
				facts.WeeklyHours[day] = append(facts.WeeklyHours[day], places.Period{OpensAt: period.OpensAt, ClosesAt: period.ClosesAt})
			}
		}
		release[i] = planning.AgentPlace{
			Facts: facts, Type: place.Category, District: place.District, Description: place.Description,
			PriceLevel: place.PriceLevel, Options: options[place.ID],
		}
	}
	slices.SortFunc(release, func(a, b planning.AgentPlace) int { return strings.Compare(a.Facts.ID, b.Facts.ID) })
	return release
}

// travelOf keeps each known leg in its direction.
func travelOf(travel Travel) map[planning.Leg]int {
	legs := map[planning.Leg]int{}
	for i, row := range travel.Minutes {
		for j, minutes := range row {
			if minutes != nil {
				legs[planning.Leg{From: travel.PlaceIDs[i], To: travel.PlaceIDs[j]}] = *minutes
			}
		}
	}
	return legs
}

// rainOf lists the hours that have a value.
func rainOf(weather map[planning.LocalDate]HourlyRain) map[planning.LocalHour]int {
	rain := map[planning.LocalHour]int{}
	for date, day := range weather {
		for hour, percent := range day {
			if percent != nil {
				rain[planning.LocalHour{Date: date, Hour: hour}] = *percent
			}
		}
	}
	return rain
}

func copyRequest(request Request) Request {
	request.Dates = slices.Clone(request.Dates)
	slices.SortFunc(request.Dates, func(a, b planning.LocalDate) int { return strings.Compare(a.String(), b.String()) })
	request.Budget.Members = slices.Clone(request.Budget.Members)
	for i, member := range request.Budget.Members {
		request.Budget.Members[i].CapVnd = copyOf(member.CapVnd)
	}
	interests := make(map[string][]string, len(request.Interests))
	for id, list := range request.Interests {
		interests[id] = slices.Clone(list)
	}
	request.Interests = interests
	return request
}

func copyOf[T any](value *T) *T {
	if value == nil {
		return nil
	}
	out := *value
	return &out
}

// Now is the planning instant: 00:00 of asOf in Ho Chi Minh City.
func (s *Scope) Now() time.Time { return s.data.now }

// Clock reads the clock that measures processing time.
func (s *Scope) Clock() time.Time { return s.clock() }

// Evaluator evaluates drafts of the request.
func (s *Scope) Evaluator() planning.Evaluator {
	return planning.Evaluator{
		Evidence:  planning.Evidence{Releases: releaseFacts{s.data}, Calendars: calendarReleases{s.data}, Display: releaseFacts{s.data}},
		Groups:    groupInputs{s.data},
		Forecasts: frozenForecast{s.data},
		Now:       s.Now,
	}
}

// EvaluationRequest is the request of the Evaluator for a draft, in Agent
// Mode.
func (s *Scope) EvaluationRequest(itinerary []planning.ItineraryDate) planning.EvaluationRequest {
	request := s.data.request
	out := planning.EvaluationRequest{
		PlanningMode: planning.AgentMode,
		StartPlaceID: request.StartingPoint,
		Itinerary:    itinerary,
		Language:     planning.English,
		Actor:        s.data.actor(),
	}
	for _, date := range request.Dates {
		out.Days = append(out.Days, planning.TripDay{Date: date, OpensAtMinute: request.FromMinute, ClosesAtMinute: request.ToMinute})
	}
	for _, member := range request.Budget.Members {
		out.Participants = append(out.Participants, planning.ParticipantID(member.ID))
	}
	if request.Budget.Kind == GroupBudget {
		out.Mode, out.GroupID = planning.GroupTrip, request.ID
	} else {
		out.Mode, out.IndividualBudgetVnd = planning.IndividualTrip, copyOf(&request.Budget.LimitVnd)
	}
	return out
}

// Places serves search_places, get_menu and get_travel_time.
func (s *Scope) Places() planning.AgentPlaces {
	return planning.AgentPlaces{Catalog: releaseFacts{s.data}, Calendars: calendarReleases{s.data}}
}

// Weather serves get_weather for the places a stage names.
func (s *Scope) Weather(forecastPlaces func(context.Context, planning.AgentToolScope) ([]string, error)) planning.AgentWeather {
	return planning.AgentWeather{
		Catalog: releaseFacts{s.data}, Calendars: calendarReleases{s.data}, ForecastPlaces: forecastPlaces,
		Forecasts: frozenForecast{s.data}, Now: s.Now,
	}
}

// Profiles serves get_profile.
func (s *Scope) Profiles() planning.AgentProfiles {
	return planning.AgentProfiles{
		Parties: runParty{s.data}, Groups: groupInputs{s.data},
		Interests: interestTags{s.data}, Visits: visitedPlaces{},
	}
}

// Checks serves compute_cost and validate_plan.
func (s *Scope) Checks() planning.AgentChecks {
	return planning.AgentChecks{
		Catalog: releaseFacts{s.data}, Calendars: calendarReleases{s.data}, Limits: s.data.limits,
		Forecasts: frozenForecast{s.data}, Now: s.Now,
	}
}

// ToolScope is the tool scope of one run of the request. Participants keep the
// IDs of the request.
func (s *Scope) ToolScope(runID string) planning.AgentToolScope {
	request := s.data.request
	scope := planning.AgentToolScope{
		RunID: runID, SessionID: request.ID, ActorID: s.data.actor().AccountID,
		CheckedReleaseID: releaseID, StartingPlaceID: string(request.StartingPoint),
	}
	for _, calendar := range s.data.calendars {
		scope.CalendarPins = append(scope.CalendarPins, planning.AgentCalendarPin{Year: calendar.year, ReleaseID: calendar.version})
	}
	for _, member := range request.Budget.Members {
		scope.ParticipantRefs = append(scope.ParticipantRefs, member.ID)
	}
	for _, date := range request.Dates {
		scope.Days = append(scope.Days, planning.DayDocument{
			Date: date.String(), OpensAtMinute: request.FromMinute, ClosesAtMinute: request.ToMinute,
		})
	}
	return scope
}

// actor is the first participant, on whose behalf the group is read.
func (d *scopeData) actor() planning.Actor {
	return planning.Actor{AccountID: d.request.Budget.Members[0].ID, Role: "member", Status: "active"}
}

func (d *scopeData) limits(context.Context, planning.AgentToolScope) (planning.AgentSpendingLimits, error) {
	budget := d.request.Budget
	limits := planning.AgentSpendingLimits{Mode: planning.IndividualTrip, BudgetVnd: copyOf(&budget.LimitVnd)}
	if budget.Kind != GroupBudget {
		return limits, nil
	}
	limits.Mode = planning.GroupTrip
	for _, member := range budget.Members {
		limits.Members = append(limits.Members, planning.AgentMemberLimit{Ref: member.ID, Eligible: true, CapVnd: copyOf(member.CapVnd)})
	}
	return limits, nil
}
