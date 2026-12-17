package planning

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// The most candidates one search returns and the most civil dates of a result.
const (
	agentSearchLimit = 12
	agentDateLimit   = 8
)

// AgentPlace is one place of the run's pinned release as the evidence tools
// read it.
type AgentPlace struct {
	Facts                       places.PlanningPlace
	Type, District, Description string
	PriceLevel                  int
	Options                     []places.PlanningOption
}

// AgentCatalog reads one checked release, active or not.
type AgentCatalog interface {
	// Places returns every place of the release, ordered by ID. A release that
	// cannot be read has none.
	Places(ctx context.Context, releaseID string) ([]AgentPlace, error)
	// TravelMinutes returns the release's directed motorbike minutes between
	// the listed places. A leg without a checked route has no entry.
	TravelMinutes(ctx context.Context, releaseID string, placeIDs []string) (map[Leg]int, error)
}

// AgentHolidayCalendar is one pinned holiday calendar release.
type AgentHolidayCalendar struct {
	ReleaseID, Version   string
	CoversFrom, CoversTo LocalDate
	// Holidays names each public holiday.
	Holidays map[LocalDate]string
}

// AgentCalendars reads holiday calendar releases by their identifiers, active
// or not. An identifier without a release is omitted.
type AgentCalendars interface {
	PinnedCalendars(ctx context.Context, releaseIDs []string) ([]AgentHolidayCalendar, error)
}

// AgentPlaces serves search_places, get_menu and get_travel_time from the run's
// pinned release.
type AgentPlaces struct {
	Catalog   AgentCatalog
	Calendars AgentCalendars
}

type agentOpeningPeriod struct {
	OpensAt  string `json:"opensAt"`
	ClosesAt string `json:"closesAt"`
}

type agentOpening struct {
	Date    string               `json:"date"`
	Periods []agentOpeningPeriod `json:"periods"`
}

type agentCandidate struct {
	Place       string         `json:"place"`
	Name        string         `json:"name"`
	Type        string         `json:"type"`
	District    string         `json:"district"`
	Setting     string         `json:"setting"`
	Description string         `json:"description"`
	PriceLevel  int            `json:"priceLevel"`
	Opening     []agentOpening `json:"opening"`
}

// agentCandidateOf is what a model is told about a place.
func agentCandidateOf(place AgentPlace, opening []agentOpening) agentCandidate {
	return agentCandidate{
		Place: place.Facts.ID, Name: place.Facts.NameVI, Type: place.Type, District: place.District,
		Setting: agentSetting(place), Description: place.Description, PriceLevel: place.PriceLevel, Opening: opening,
	}
}

func agentOpeningOf(date LocalDate, periods []domain.OpeningPeriod) agentOpening {
	opening := agentOpening{Date: date.String(), Periods: []agentOpeningPeriod{}}
	for _, period := range periods {
		opening.Periods = append(opening.Periods,
			agentOpeningPeriod{OpensAt: agentClock(period.OpensAtMinute), ClosesAt: agentClock(period.ClosesAtMinute)})
	}
	return opening
}

// agentSearch holds the optional filters. PriceLevel is a float because the
// schema also accepts an integer written with a fraction.
type agentSearch struct {
	Type       *string  `json:"type"`
	District   *string  `json:"district"`
	Setting    *string  `json:"setting"`
	Date       *string  `json:"date"`
	Time       *string  `json:"time"`
	PriceLevel *float64 `json:"priceLevel"`
}

func (f agentSearch) matches(place AgentPlace) bool {
	differs := func(filter *string, value string) bool { return filter != nil && *filter != value }
	return !differs(f.Type, place.Type) && !differs(f.District, place.District) &&
		!differs(f.Setting, agentSetting(place)) &&
		(f.PriceLevel == nil || *f.PriceLevel == float64(place.PriceLevel))
}

// SearchPlaces is the AgentToolHandler of search_places. It returns the first
// eligible places in ID order that pass the filters. With a date, only places
// open on it, or at the given time, pass and their opening is of that date;
// otherwise the opening is of the trip's civil dates.
func (p AgentPlaces) SearchPlaces(ctx context.Context, scope AgentToolScope, arguments json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
	var filter agentSearch
	if err := json.Unmarshal(arguments, &filter); err != nil {
		return nil, "", fmt.Errorf("decode search arguments: %w", err)
	}
	calendars, pinned, err := pinnedHolidays(ctx, p.Calendars, scope)
	if err != nil || !pinned {
		return nil, unavailable(err), err
	}
	release, err := releasePlaces(ctx, p.Catalog, scope)
	if err != nil || len(release) == 0 {
		return nil, unavailable(err), err
	}
	eligible, err := tripEligiblePlaces(release, scope.Days, calendars)
	if err != nil {
		return nil, "", err
	}

	var dates []LocalDate
	if filter.Date != nil {
		date, err := parseLocalDate(*filter.Date)
		if err != nil {
			return nil, "", fmt.Errorf("search date: %w", err)
		}
		dates = []LocalDate{date}
	} else if dates, err = agentTripDates(scope.Days); err != nil {
		return nil, "", err
	}
	at := -1
	if filter.Time != nil {
		var hour, minute int
		if _, err := fmt.Sscanf(*filter.Time, "%d:%d", &hour, &minute); err != nil {
			return nil, "", fmt.Errorf("search time: %w", err)
		}
		at = hour*60 + minute
	}

	result := struct {
		Candidates        []agentCandidate `json:"candidates"`
		EligibleTripCount int              `json:"eligibleTripCount"`
	}{[]agentCandidate{}, len(eligible)}
	for _, place := range eligible {
		if len(result.Candidates) == agentSearchLimit {
			break
		}
		if !filter.matches(place) {
			continue
		}
		facts, err := placeFacts(place.Facts)
		if err != nil {
			return nil, "", err
		}
		opening := make([]agentOpening, len(dates))
		open := filter.Date == nil
		for i, date := range dates {
			periods := domain.OpeningOn(PlaceID(place.Facts.ID), facts, calendars, date)
			opening[i] = agentOpeningOf(date, periods)
			for _, period := range periods {
				open = open || at < 0 || (period.OpensAtMinute <= at && at < period.ClosesAtMinute)
			}
		}
		if !open {
			continue
		}
		result.Candidates = append(result.Candidates, agentCandidateOf(place, opening))
	}
	return agentResult(result)
}

type agentMenuOption struct {
	Item                string `json:"item"`
	Name                string `json:"name"`
	PriceVnd            int64  `json:"priceVnd"`
	VisitChargeRelation string `json:"visitChargeRelation"`
}

type agentMenu struct {
	Place             string            `json:"place"`
	AdmissionRequired bool              `json:"admissionRequired"`
	Options           []agentMenuOption `json:"options"`
}

// Menu is the AgentToolHandler of get_menu. It rejects the whole call when a
// place is not an eligible place of the pinned release.
func (p AgentPlaces) Menu(ctx context.Context, scope AgentToolScope, arguments json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
	var named struct {
		Place string `json:"place"`
	}
	if err := json.Unmarshal(arguments, &named); err != nil {
		return nil, "", fmt.Errorf("decode menu arguments: %w", err)
	}
	ids := scope.CandidatePlaceIDs
	if ids == nil {
		ids = []string{named.Place}
	} else if !slices.Contains(ids, named.Place) {
		return nil, AgentToolResourceNotAllowed, nil
	}
	if len(ids) > agentSearchLimit {
		ids = append([]string{named.Place}, slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
			return id == named.Place
		})...)
		ids = ids[:agentSearchLimit]
	}
	release, err := releasePlaces(ctx, p.Catalog, scope)
	if err != nil || len(release) == 0 {
		return nil, unavailable(err), err
	}
	eligible := map[string]AgentPlace{}
	for _, place := range eligiblePlaces(release) {
		eligible[place.Facts.ID] = place
	}
	result := struct {
		Menus []agentMenu `json:"menus"`
	}{make([]agentMenu, len(ids))}
	for i, id := range ids {
		place, found := eligible[id]
		if !found {
			return nil, AgentToolResourceNotAllowed, nil
		}
		charge := place.Facts.DefaultVisitChargeVND
		menu := agentMenu{Place: id, AdmissionRequired: charge == nil || *charge > 0}
		for _, option := range selectableOptions(place) {
			menu.Options = append(menu.Options, agentMenuOption{Item: option.ID, Name: option.Name,
				PriceVnd: option.PriceVND, VisitChargeRelation: option.VisitChargeRelation})
		}
		slices.SortFunc(menu.Options, func(a, b agentMenuOption) int { return strings.Compare(a.Item, b.Item) })
		result.Menus[i] = menu
	}
	return agentResult(result)
}

type agentLeg struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Minutes *int   `json:"minutes"`
}

// TravelTime is the AgentToolHandler of get_travel_time. Every node must be the
// run's starting place or an eligible place of the pinned release.
func (p AgentPlaces) TravelTime(ctx context.Context, scope AgentToolScope, arguments json.RawMessage) (json.RawMessage, AgentToolRejection, error) {
	var named struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := json.Unmarshal(arguments, &named); err != nil {
		return nil, "", fmt.Errorf("decode travel arguments: %w", err)
	}
	release, err := releasePlaces(ctx, p.Catalog, scope)
	if err != nil || len(release) == 0 {
		return nil, unavailable(err), err
	}
	allowed := map[string]bool{scope.StartingPlaceID: true}
	for _, place := range eligiblePlaces(release) {
		allowed[place.Facts.ID] = true
	}
	var legs []agentLeg
	var nodes []string
	if scope.CandidatePlaceIDs == nil {
		nodes, legs = []string{named.From, named.To}, []agentLeg{{From: named.From, To: named.To}}
	} else {
		nodes = slices.Clone(scope.CandidatePlaceIDs)
		nodes = slices.DeleteFunc(nodes, func(id string) bool { return id == scope.StartingPlaceID })
		nodes = append([]string{scope.StartingPlaceID}, nodes...)
		if !slices.Contains(nodes, named.From) || !slices.Contains(nodes, named.To) {
			return nil, AgentToolResourceNotAllowed, nil
		}
		for _, from := range nodes {
			for _, to := range nodes {
				if from != to {
					legs = append(legs, agentLeg{From: from, To: to})
				}
			}
		}
	}
	for _, node := range nodes {
		if !allowed[node] {
			return nil, AgentToolResourceNotAllowed, nil
		}
	}
	minutes, err := p.Catalog.TravelMinutes(ctx, scope.CheckedReleaseID, nodes)
	if err != nil {
		return nil, "", fmt.Errorf("read travel legs: %w", err)
	}
	for i, leg := range legs {
		if duration, checked := minutes[Leg{From: PlaceID(leg.From), To: PlaceID(leg.To)}]; checked {
			legs[i].Minutes = &duration
		} else if leg.From == leg.To {
			legs[i].Minutes = new(int)
		}
	}
	return agentResult(struct {
		Legs []agentLeg `json:"legs"`
	}{legs})
}

// releasePlaces reads the pinned release. No places means it cannot be read.
func releasePlaces(ctx context.Context, catalog AgentCatalog, scope AgentToolScope) ([]AgentPlace, error) {
	if catalog == nil {
		return nil, fmt.Errorf("planning catalog: %w", errAgentToolNotConfigured)
	}
	all, err := catalog.Places(ctx, scope.CheckedReleaseID)
	if err != nil {
		return nil, fmt.Errorf("read the pinned release: %w", err)
	}
	return all, nil
}

// pinnedHolidays reads the run's holiday calendar releases. It reports false
// when one of the pinned releases cannot be read.
func pinnedHolidays(ctx context.Context, source AgentCalendars, scope AgentToolScope) ([]HolidayCalendar, bool, error) {
	read, err := agentCalendarReleases(ctx, source, scope)
	if err != nil {
		return nil, false, err
	}
	calendars := make([]HolidayCalendar, len(read))
	for i, calendar := range read {
		calendars[i] = HolidayCalendar{Version: calendar.Version, CoversFrom: calendar.CoversFrom,
			CoversTo: calendar.CoversTo, Holidays: slices.Collect(maps.Keys(calendar.Holidays))}
	}
	return calendars, len(read) == len(scope.CalendarPins), nil
}

func agentCalendarReleases(ctx context.Context, source AgentCalendars, scope AgentToolScope) ([]AgentHolidayCalendar, error) {
	if len(scope.CalendarPins) == 0 {
		return nil, nil
	}
	if source == nil {
		return nil, fmt.Errorf("planning calendar source: %w", errAgentToolNotConfigured)
	}
	ids := make([]string, len(scope.CalendarPins))
	for i, pin := range scope.CalendarPins {
		ids[i] = pin.ReleaseID
	}
	read, err := source.PinnedCalendars(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read pinned calendars: %w", err)
	}
	return read, nil
}

// unavailable is the rejection of a call whose pinned evidence cannot be read.
// A failed read is an error instead.
func unavailable(err error) AgentToolRejection {
	if err != nil {
		return ""
	}
	return AgentToolEvidenceUnavailable
}

// selectableOptions are the options a participant can select: those whose
// relation to the visit charge is checked.
func selectableOptions(place AgentPlace) []places.PlanningOption {
	return slices.DeleteFunc(slices.Clone(place.Options), func(option places.PlanningOption) bool {
		return option.VisitChargeRelation != places.CoversVisit && option.VisitChargeRelation != places.AddOn
	})
}

// eligiblePlaces are the places with checked opening hours whose mandatory cost
// checked options can establish: an option covering the visit, or for a
// verified free visit an option priced zero. They are in ID order.
func eligiblePlaces(release []AgentPlace) []AgentPlace {
	eligible := slices.DeleteFunc(slices.Clone(release), func(place AgentPlace) bool {
		open := slices.ContainsFunc(place.Facts.WeeklyHours[:], func(day []places.Period) bool { return len(day) > 0 })
		charge := place.Facts.DefaultVisitChargeVND
		free := charge != nil && *charge == 0
		return !open || !slices.ContainsFunc(selectableOptions(place), func(option places.PlanningOption) bool {
			return option.VisitChargeRelation == places.CoversVisit || (free && option.PriceVND == 0)
		})
	})
	slices.SortFunc(eligible, func(a, b AgentPlace) int { return cmp.Compare(a.Facts.ID, b.Facts.ID) })
	return eligible
}

func tripEligiblePlaces(release []AgentPlace, days []DayDocument, calendars []HolidayCalendar) ([]AgentPlace, error) {
	eligible := eligiblePlaces(release)
	if len(days) == 0 {
		return eligible, nil
	}
	dates := make([]LocalDate, len(days))
	for i, day := range days {
		date, err := parseLocalDate(day.Date)
		if err != nil {
			return nil, err
		}
		dates[i] = date
	}
	open := []AgentPlace{}
	for _, place := range eligible {
		facts, err := placeFacts(place.Facts)
		if err != nil {
			return nil, err
		}
		fits := false
		for i, day := range days {
			date := dates[i]
			for offset := 0; offset*1440 < day.ClosesAtMinute; offset++ {
				for _, period := range domain.OpeningOn(PlaceID(place.Facts.ID), facts, calendars, date.AddDays(offset)) {
					fits = fits || max(period.OpensAtMinute+offset*1440, day.OpensAtMinute) <
						min(period.ClosesAtMinute+offset*1440, day.ClosesAtMinute)
				}
			}
		}
		if fits {
			open = append(open, place)
		}
	}
	return open, nil
}

// agentTripDates are the civil dates the trip windows occupy, in order.
func agentTripDates(days []DayDocument) ([]LocalDate, error) {
	var dates []LocalDate
	for _, day := range days {
		date, err := parseLocalDate(day.Date)
		if err != nil {
			return nil, fmt.Errorf("trip date: %w", err)
		}
		dates = append(dates, date)
		if day.ClosesAtMinute > 24*60 {
			dates = append(dates, date.AddDays(1))
		}
	}
	slices.SortFunc(dates, func(a, b LocalDate) int { return strings.Compare(a.String(), b.String()) })
	dates = slices.Compact(dates)
	return dates[:min(len(dates), agentDateLimit)], nil
}

func agentSetting(place AgentPlace) string {
	if place.Facts.Outdoor {
		return "outdoor"
	}
	return "indoor"
}

// agentClock writes minutes from midnight as a clock time, up to 24:00.
func agentClock(minute int) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }

func agentResult(result any) (json.RawMessage, AgentToolRejection, error) {
	content, err := json.Marshal(result)
	if err != nil {
		return nil, "", fmt.Errorf("encode tool result: %w", err)
	}
	return content, "", nil
}
