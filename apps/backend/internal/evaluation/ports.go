package evaluation

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// The read ports of the shared planner, over the data of one scope.
var (
	_ planning.ReleaseFactsSource    = releaseFacts{}
	_ planning.DisplayFactsSource    = releaseFacts{}
	_ planning.AgentCatalog          = releaseFacts{}
	_ planning.HolidayCalendarSource = calendarReleases{}
	_ planning.AgentCalendars        = calendarReleases{}
	_ planning.ForecastSource        = frozenForecast{}
	_ planning.AgentRunParties       = runParty{}
	_ planning.GroupInputsSource     = groupInputs{}
	_ planning.AgentInterestSource   = interestTags{}
	_ planning.AgentVisitedPlaces    = visitedPlaces{}
)

// releaseFacts serves the checked facts, catalog and travel times.
type releaseFacts struct{ data *scopeData }

func (f releaseFacts) Read(_ context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	result := places.PlanningFactsResult{
		Release: places.Release{ID: releaseID, Version: releaseVersion},
		Places:  map[string]places.PlanningPlace{},
		Options: map[string]places.PlanningOption{},
	}
	for _, place := range f.data.release {
		if slices.Contains(request.PlaceIDs, place.Facts.ID) {
			result.Places[place.Facts.ID] = copyPlace(place).Facts
		}
		for _, option := range place.Options {
			if slices.Contains(request.OptionIDs, option.ID) {
				result.Options[option.ID] = option
			}
		}
	}
	result.TravelMinutes = f.data.legs(slices.Collect(maps.Keys(result.Places)))
	return result, nil
}

// ReadForDisplay is Read: the scope has one release, so no place is retired.
func (f releaseFacts) ReadForDisplay(ctx context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	return f.Read(ctx, request)
}

func (f releaseFacts) Places(_ context.Context, id string) ([]planning.AgentPlace, error) {
	if id != releaseID {
		return nil, nil
	}
	out := make([]planning.AgentPlace, len(f.data.release))
	for i, place := range f.data.release {
		out[i] = copyPlace(place)
	}
	return out, nil
}

func (f releaseFacts) TravelMinutes(_ context.Context, id string, placeIDs []string) (map[planning.Leg]int, error) {
	out := map[planning.Leg]int{}
	if id != releaseID {
		return out, nil
	}
	for leg, minutes := range f.data.legs(placeIDs) {
		out[planning.Leg{From: planning.PlaceID(leg.From), To: planning.PlaceID(leg.To)}] = minutes
	}
	return out, nil
}

// legs are the known legs between the listed places.
func (d *scopeData) legs(placeIDs []string) map[places.TravelLeg]int {
	out := map[places.TravelLeg]int{}
	for _, from := range placeIDs {
		for _, to := range placeIDs {
			if minutes, known := d.travel[planning.Leg{From: planning.PlaceID(from), To: planning.PlaceID(to)}]; known {
				out[places.TravelLeg{From: from, To: to}] = minutes
			}
		}
	}
	return out
}

func copyPlace(place planning.AgentPlace) planning.AgentPlace {
	for day, periods := range place.Facts.WeeklyHours {
		place.Facts.WeeklyHours[day] = slices.Clone(periods)
	}
	place.Facts.NameEN = copyOf(place.Facts.NameEN)
	place.Facts.DefaultVisitChargeVND = copyOf(place.Facts.DefaultVisitChargeVND)
	place.Options = slices.Clone(place.Options)
	return place
}

// calendar is one supplied holiday calendar release.
type calendar struct {
	year     int
	version  string
	from, to planning.LocalDate
	// holidays names each public holiday.
	holidays map[planning.LocalDate]string
}

// calendarsOf reads the dates of the supplied releases, in year order.
// LoadBatch has accepted every date.
func calendarsOf(supplied []dataimport.Calendar) []calendar {
	out := make([]calendar, len(supplied))
	for i, release := range supplied {
		from, _ := civilDate(release.Coverage.Start)
		to, _ := civilDate(release.Coverage.End)
		out[i] = calendar{year: int(release.Year), version: release.Version, from: from, to: to,
			holidays: map[planning.LocalDate]string{}}
		for _, holiday := range release.Holidays {
			date, _ := civilDate(holiday.Date)
			out[i].holidays[date] = strings.Join(holiday.Names, ", ")
		}
	}
	slices.SortFunc(out, func(a, b calendar) int { return a.year - b.year })
	return out
}

// calendarReleases serves the supplied calendars. A release is identified by
// its version.
type calendarReleases struct{ data *scopeData }

func (c calendarReleases) ActiveHolidayCalendars(_ context.Context, years []int) ([]planning.HolidayCalendarRelease, error) {
	var out []planning.HolidayCalendarRelease
	for _, release := range c.data.calendars {
		if !slices.Contains(years, release.year) {
			continue
		}
		out = append(out, planning.HolidayCalendarRelease{Year: release.year, Calendar: planning.HolidayCalendar{
			Version: release.version, CoversFrom: release.from, CoversTo: release.to,
			Holidays: slices.Collect(maps.Keys(release.holidays)),
		}})
	}
	return out, nil
}

func (c calendarReleases) PinnedCalendars(_ context.Context, releaseIDs []string) ([]planning.AgentHolidayCalendar, error) {
	var out []planning.AgentHolidayCalendar
	for _, release := range c.data.calendars {
		if !slices.Contains(releaseIDs, release.version) {
			continue
		}
		out = append(out, planning.AgentHolidayCalendar{
			ReleaseID: release.version, Version: release.version, CoversFrom: release.from, CoversTo: release.to,
			Holidays: maps.Clone(release.holidays),
		})
	}
	return out, nil
}

// frozenForecast answers every coordinate with the supplied weather and calls
// no provider.
type frozenForecast struct{ data *scopeData }

func (f frozenForecast) Forecast(_ context.Context, latitude, longitude float64) (planning.CellForecast, error) {
	return planning.CellForecast{
		Provider:          "frozen-weather",
		RequestedLatitude: latitude, RequestedLongitude: longitude,
		GridLatitude: latitude, GridLongitude: longitude,
		RetrievedAt: f.data.now, RainPercent: maps.Clone(f.data.rain),
	}, nil
}

// runParty names the participants of the run by their request IDs.
type runParty struct{ data *scopeData }

func (p runParty) FindAgentRunParty(context.Context, string) (planning.AgentRunParty, error) {
	party := planning.AgentRunParty{Creator: p.data.actor(), Accounts: map[string]string{}}
	if p.data.request.Budget.Kind == GroupBudget {
		id := p.data.request.ID
		party.GroupID = &id
	}
	for _, member := range p.data.request.Budget.Members {
		party.Accounts[member.ID] = member.ID
	}
	return party, nil
}

// groupInputs serves the group of a group request: every member is eligible
// and has no name.
type groupInputs struct{ data *scopeData }

func (g groupInputs) Read(_ context.Context, _ planning.Actor, groupID string) (planning.GroupInputs, error) {
	request := g.data.request
	if request.Budget.Kind != GroupBudget || groupID != request.ID {
		return planning.GroupInputs{}, planning.ErrGroupNotFound
	}
	total := int64(request.Budget.LimitVnd)
	inputs := planning.GroupInputs{GroupBudgetVnd: &total}
	for _, member := range request.Budget.Members {
		read := planning.GroupMember{AccountID: member.ID, Eligible: true}
		if member.CapVnd != nil {
			limit := int64(*member.CapVnd)
			read.PersonalCapVnd = &limit
		}
		inputs.Members = append(inputs.Members, read)
	}
	return inputs, nil
}

// interestTags returns the supplied interests as data, keyed by lowercase
// account ID.
type interestTags struct{ data *scopeData }

func (t interestTags) Read(_ context.Context, accountIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, member := range t.data.request.Budget.Members {
		if key := strings.ToLower(member.ID); slices.Contains(accountIDs, key) {
			out[key] = slices.Clone(t.data.request.Interests[member.ID])
		}
	}
	return out, nil
}

// visitedPlaces is empty: a request states no visit.
type visitedPlaces struct{}

func (visitedPlaces) Read(context.Context, []string) (map[string][]string, error) {
	return map[string][]string{}, nil
}
