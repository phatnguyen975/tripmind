package planning

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

// ErrReleaseUnavailable reports that no checked release is active, so a draft
// cannot be evaluated. The HTTP layer maps it to places-unavailable.
var ErrReleaseUnavailable = errors.New("no checked release is active")

// ErrIncompleteRelease reports a data-integrity fault of the active release:
// facts that the release importer guarantees are missing. It is neither a
// violation of the draft nor something to skip.
var ErrIncompleteRelease = errors.New("the active release is incomplete")

// ReleaseFactsSource reads the checked facts of a draft's places and options.
// It is bound to the places-owned planning operation.
type ReleaseFactsSource interface {
	Read(ctx context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error)
}

// HolidayCalendarRelease is one active public holiday calendar release.
type HolidayCalendarRelease struct {
	Year int
	// Calendar carries the release version, its coverage and its holidays.
	Calendar HolidayCalendar
}

// HolidayCalendarSource reads the active holiday calendar release of each
// requested civil year.
type HolidayCalendarSource interface {
	// ActiveHolidayCalendars returns the active release of each requested year
	// that has one. A year without a published calendar is omitted.
	ActiveHolidayCalendars(ctx context.Context, years []int) ([]HolidayCalendarRelease, error)
}

// DisplayFactsSource reads the facts of a session's references for display. Unlike
// ReleaseFactsSource it succeeds when no release is active: it then names
// every reference from the most recently published release that holds it. It
// is bound to the places-owned planning operation.
type DisplayFactsSource interface {
	ReadForDisplay(ctx context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error)
}

// Evidence resolves the checked facts and calendars that evaluate a draft.
type Evidence struct {
	Releases  ReleaseFactsSource
	Calendars HolidayCalendarSource
	// Display names the references of a session that is not evaluated.
	Display DisplayFactsSource
}

// EvidenceRequest names what a draft refers to.
type EvidenceRequest struct {
	// Days are the trip dates with their daily windows.
	Days []TripDay
	// Itinerary is the draft, by itinerary date.
	Itinerary []ItineraryDate
	// StartPlaceID is the starting place of every trip date.
	StartPlaceID PlaceID
}

// Names are the display names of a place or option.
type Names struct {
	VI string
	// EN is nil when no English name is recorded.
	EN *string
	// Available is false for a place or option that is not in the active
	// release and is named from an earlier release.
	Available bool
	// Outdoor is true for an outdoor place. An option has no such setting.
	Outdoor bool
}

// Coordinates locate a place for forecasts.
type Coordinates struct{ Latitude, Longitude float64 }

// EvidenceResult is the evidence one evaluation reads.
type EvidenceResult struct {
	// ReleaseID and ReleaseVersion identify the active checked release.
	ReleaseID      string
	ReleaseVersion string
	// Facts are the active release's facts for the draft's places and options.
	Facts ReleaseFacts
	// Coordinates locate each requested place of the active release.
	Coordinates map[PlaceID]Coordinates
	// Calendars are the active holiday calendar releases of the covered years.
	Calendars []HolidayCalendar
	// PlaceNames and OptionNames name every requested place and option that
	// some published release contains.
	PlaceNames  map[PlaceID]Names
	OptionNames map[OptionID]Names
}

// Resolve reads the evidence for a draft from the active checked release and
// the active holiday calendars. With no active release it returns
// ErrReleaseUnavailable. A missing travel leg between two places of the active
// release fails with ErrIncompleteRelease, because the importer rejects an
// incomplete matrix.
func (e Evidence) Resolve(ctx context.Context, request EvidenceRequest) (EvidenceResult, error) {
	if e.Releases == nil || e.Calendars == nil {
		return EvidenceResult{}, errors.New("planning evidence sources are not configured")
	}
	read, err := e.Releases.Read(ctx, referencesOf(request))
	if err != nil {
		if errors.Is(err, places.ErrUnavailable) {
			return EvidenceResult{}, ErrReleaseUnavailable
		}
		return EvidenceResult{}, fmt.Errorf("read release facts: %w", err)
	}
	result, err := evidenceOf(read)
	if err != nil {
		return EvidenceResult{}, err
	}
	if years := coveredYears(request); len(years) > 0 {
		releases, err := e.Calendars.ActiveHolidayCalendars(ctx, years)
		if err != nil {
			return EvidenceResult{}, fmt.Errorf("read holiday calendars: %w", err)
		}
		slices.SortFunc(releases, func(a, b HolidayCalendarRelease) int { return cmp.Compare(a.Year, b.Year) })
		for _, release := range releases {
			result.Calendars = append(result.Calendars, release.Calendar)
		}
	}
	return result, nil
}

// Describe reads the names and facts of the references of a session without
// evaluating it: with no active release it still succeeds, and every place and
// option is then named from an earlier release and marked unavailable. It reads
// no calendar and checks no travel leg.
func (e Evidence) Describe(ctx context.Context, request EvidenceRequest) (EvidenceResult, error) {
	if e.Display == nil {
		return EvidenceResult{}, errors.New("planning display source is not configured")
	}
	read, err := e.Display.ReadForDisplay(ctx, referencesOf(request))
	if err != nil {
		return EvidenceResult{}, fmt.Errorf("read display facts: %w", err)
	}
	return evidenceOf(read)
}

// evidenceOf maps what the places operation read to the evidence of one
// evaluation or description, without calendars.
func evidenceOf(read places.PlanningFactsResult) (EvidenceResult, error) {
	facts, err := releaseFacts(read)
	if err != nil {
		return EvidenceResult{}, err
	}
	return EvidenceResult{
		ReleaseID:      read.Release.ID,
		ReleaseVersion: read.Release.Version,
		Facts:          facts,
		Coordinates:    coordinates(read),
		PlaceNames:     placeNames(read),
		OptionNames:    optionNames(read),
	}, nil
}

// referencesOf lists the starting place, the stop places and the selected
// options of a draft, each once, in draft order.
func referencesOf(request EvidenceRequest) places.PlanningFactsRequest {
	var out places.PlanningFactsRequest
	seenPlaces, seenOptions := map[PlaceID]bool{}, map[OptionID]bool{}
	addPlace := func(id PlaceID) {
		if !seenPlaces[id] {
			seenPlaces[id] = true
			out.PlaceIDs = append(out.PlaceIDs, string(id))
		}
	}
	addPlace(request.StartPlaceID)
	for _, date := range request.Itinerary {
		for _, stop := range date.Stops {
			addPlace(stop.PlaceID)
			for _, participant := range slices.Sorted(maps.Keys(stop.Selections)) {
				for _, option := range stop.Selections[participant] {
					if !seenOptions[option] {
						seenOptions[option] = true
						out.OptionIDs = append(out.OptionIDs, string(option))
					}
				}
			}
		}
	}
	return out
}

// releaseFacts maps the places operation's result to the rules' inputs and
// checks that the release holds every directed leg between its places.
func releaseFacts(read places.PlanningFactsResult) (ReleaseFacts, error) {
	facts := ReleaseFacts{
		Places:        make(map[PlaceID]domain.PlaceFacts, len(read.Places)),
		Options:       make(map[OptionID]domain.OptionFacts, len(read.Options)),
		TravelMinutes: make(map[Leg]int, len(read.TravelMinutes)),
	}
	for _, id := range slices.Sorted(maps.Keys(read.Places)) {
		place, err := placeFacts(read.Places[id])
		if err != nil {
			return ReleaseFacts{}, fmt.Errorf("place %s of release %s: %w", id, read.Release.Version, err)
		}
		facts.Places[PlaceID(id)] = place
	}
	for id, option := range read.Options {
		facts.Options[OptionID(id)] = domain.OptionFacts{
			PlaceID: PlaceID(option.PlaceID), PriceVnd: Vnd(option.PriceVND), Effect: visitEffect(option.VisitChargeRelation),
		}
	}
	for leg, minutes := range read.TravelMinutes {
		facts.TravelMinutes[Leg{From: PlaceID(leg.From), To: PlaceID(leg.To)}] = minutes
	}
	ids := slices.Sorted(maps.Keys(read.Places))
	for _, from := range ids {
		for _, to := range ids {
			if _, ok := read.TravelMinutes[places.TravelLeg{From: from, To: to}]; !ok && from != to {
				return ReleaseFacts{}, fmt.Errorf("%w: release %s has no travel leg from %s to %s", ErrIncompleteRelease, read.Release.Version, from, to)
			}
		}
	}
	return facts, nil
}

func placeFacts(place places.PlanningPlace) (domain.PlaceFacts, error) {
	facts := domain.PlaceFacts{
		Outdoor:       place.Outdoor,
		WeeklyPeriods: make(map[time.Weekday][]domain.OpeningPeriod, len(place.WeeklyHours)),
		HolidayHours:  make(map[LocalDate][]domain.OpeningPeriod, len(place.HolidayHours)),
	}
	if place.DefaultVisitChargeVND != nil {
		charge := Vnd(*place.DefaultVisitChargeVND)
		facts.DefaultVisitChargeVnd = &charge
	}
	// places numbers the weekdays from Monday, the rules from Sunday.
	for i, periods := range place.WeeklyHours {
		if len(periods) > 0 {
			facts.WeeklyPeriods[time.Weekday((i+1)%7)] = openingPeriods(periods)
		}
	}
	for key, periods := range place.HolidayHours {
		date, err := time.Parse(time.DateOnly, key)
		if err != nil {
			return domain.PlaceFacts{}, fmt.Errorf("%w: holiday hours date %q", ErrIncompleteRelease, key)
		}
		facts.HolidayHours[NewLocalDate(date.Year(), date.Month(), date.Day())] = openingPeriods(periods)
	}
	return facts, nil
}

func openingPeriods(periods []places.Period) []domain.OpeningPeriod {
	out := make([]domain.OpeningPeriod, len(periods))
	for i, p := range periods {
		out[i] = domain.OpeningPeriod{OpensAtMinute: p.OpensAt, ClosesAtMinute: p.ClosesAt}
	}
	return out
}

func visitEffect(relation string) domain.VisitEffect {
	switch relation {
	case places.AddOn:
		return domain.VisitEffectAddOn
	case places.CoversVisit:
		return domain.VisitEffectCoversVisit
	default:
		return domain.VisitEffectUnresolved
	}
}

func coordinates(read places.PlanningFactsResult) map[PlaceID]Coordinates {
	out := make(map[PlaceID]Coordinates, len(read.Places))
	for id, place := range read.Places {
		out[PlaceID(id)] = Coordinates{Latitude: place.Latitude, Longitude: place.Longitude}
	}
	return out
}

func placeNames(read places.PlanningFactsResult) map[PlaceID]Names {
	names := make(map[PlaceID]Names, len(read.Places)+len(read.RetiredPlaces))
	for id, place := range read.RetiredPlaces {
		names[PlaceID(id)] = Names{VI: place.NameVI, EN: place.NameEN, Outdoor: place.Outdoor}
	}
	for id, place := range read.Places {
		names[PlaceID(id)] = Names{VI: place.NameVI, EN: place.NameEN, Available: true, Outdoor: place.Outdoor}
	}
	return names
}

func optionNames(read places.PlanningFactsResult) map[OptionID]Names {
	names := make(map[OptionID]Names, len(read.Options)+len(read.RetiredOptions))
	for id, option := range read.RetiredOptions {
		names[OptionID(id)] = Names{VI: option.Name}
	}
	for id, option := range read.Options {
		names[OptionID(id)] = Names{VI: option.Name, Available: true}
	}
	return names
}

// coveredYears lists the calendar years of every civil date the trip days and
// the stops occupy, including the dates an overnight window or stop runs into.
func coveredYears(request EvidenceRequest) []int {
	years := map[int]bool{}
	span := func(date LocalDate, endMinute int) {
		for offset := 0; offset <= max(endMinute-1, 0)/1440; offset++ {
			years[date.AddDays(offset).Year] = true
		}
	}
	for _, day := range request.Days {
		span(day.Date, day.ClosesAtMinute)
	}
	for _, date := range request.Itinerary {
		span(date.Date, 0)
		for _, stop := range date.Stops {
			span(date.Date, stop.EndMinute)
		}
	}
	return slices.Sorted(maps.Keys(years))
}
