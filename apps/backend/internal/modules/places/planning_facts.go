package places

import (
	"context"
	"errors"
	"fmt"
)

// PlanningFactsRequest names the places and options a draft refers to,
// including the starting place. Repeated identifiers are read once.
type PlanningFactsRequest struct {
	PlaceIDs  []string
	OptionIDs []string
}

// PlanningPlace is the checked facts of one place of the active release that
// Itinerary Planning reads.
type PlanningPlace struct {
	ID     string
	NameVI string
	NameEN *string
	// Latitude and Longitude locate the place for forecasts.
	Latitude, Longitude float64
	// Outdoor is true for an outdoor place.
	Outdoor bool
	// WeeklyHours lists the regular opening periods of each weekday, Monday
	// first. An overnight period keeps its closing time after 24:00.
	WeeklyHours [weekdayCount][]Period
	// HolidayHours are the verified opening periods by local date
	// (YYYY-MM-DD). A date with a key replaces the weekly periods on that date,
	// and a key with no periods is a verified closure.
	HolidayHours map[string][]Period
	// DefaultVisitChargeVND is nil when the release establishes no default
	// visit charge. A verified free place has a non-nil 0.
	DefaultVisitChargeVND *int64
	// TypicalDurationMin is the typical visit duration in minutes.
	TypicalDurationMin int
}

// PlanningOption is one priced option of the active release.
type PlanningOption struct {
	ID string
	// PlaceID is the place the option belongs to, which can differ from the
	// place of the stop that selected it.
	PlaceID             string
	Name                string
	PriceVND            int64
	VisitChargeRelation string // CoversVisit, AddOn or Unresolved
}

// TravelLeg is a directed pair of places.
type TravelLeg struct{ From, To string }

// RetiredPlace holds the display facts of a place that is not in the active
// release, from the most recently published release that contains it.
type RetiredPlace struct {
	ID     string
	NameVI string
	NameEN *string
	// Outdoor is true for an outdoor place.
	Outdoor bool
}

// RetiredOption holds the display facts of an option that is not in the
// active release, from the most recently published release that contains it.
type RetiredOption struct {
	ID      string
	PlaceID string
	Name    string
}

// PlanningFactsResult is what the active release says about the requested
// places and options.
type PlanningFactsResult struct {
	Release Release
	// Places holds the requested places that are in the active release.
	Places map[string]PlanningPlace
	// Options holds the requested options that are in the active release,
	// looked up by option ID whatever place they belong to.
	Options map[string]PlanningOption
	// TravelMinutes are the directed motorbike travel times of the active
	// release between the places in Places.
	TravelMinutes map[TravelLeg]int
	// RetiredPlaces and RetiredOptions hold the requested identifiers that
	// are not in the active release but are in an earlier published one. An
	// identifier no release contains is in neither.
	RetiredPlaces  map[string]RetiredPlace
	RetiredOptions map[string]RetiredOption
}

// PlanningPlaceRecord is a stored place with its regular opening periods.
type PlanningPlaceRecord struct {
	Place   PlanningPlace
	Periods []OpeningPeriod
}

// TravelRecord is one stored directed travel time.
type TravelRecord struct {
	From, To string
	Minutes  int
}

// PlanningFactsStore reads the facts planning needs. Every read of the active
// release is scoped by the release the operation resolved first.
type PlanningFactsStore interface {
	ReleaseStore
	// PlanningPlaces returns the requested places that the release holds,
	// with their regular opening periods and verified holiday hours.
	PlanningPlaces(ctx context.Context, releaseID string, placeIDs []string) ([]PlanningPlaceRecord, error)
	// PlanningOptions returns the requested options that the release holds,
	// looked up by option ID.
	PlanningOptions(ctx context.Context, releaseID string, optionIDs []string) ([]PlanningOption, error)
	// TravelLegs returns every directed leg of the release between the
	// listed places.
	TravelLegs(ctx context.Context, releaseID string, placeIDs []string) ([]TravelRecord, error)
	// RetiredPlaces returns, for each listed place, its display facts from
	// the most recently published release other than the given one that
	// contains it. A place no other release contains is omitted.
	RetiredPlaces(ctx context.Context, activeReleaseID string, placeIDs []string) ([]RetiredPlace, error)
	// RetiredOptions is RetiredPlaces for options.
	RetiredOptions(ctx context.Context, activeReleaseID string, optionIDs []string) ([]RetiredOption, error)
}

// PlanningFacts supplies the checked facts of a draft's places and options to
// Itinerary Planning in process. It is not an HTTP operation and has no route.
type PlanningFacts struct {
	Store PlanningFactsStore
}

// Read returns the facts of the active release for the requested places and
// options, resolving the release once so one result never mixes releases. With
// no active release it returns ErrUnavailable. Identifiers that no place or
// option can have are skipped, and identifiers the active release lacks come
// back as display facts of the most recently published release that holds
// them.
func (p PlanningFacts) Read(ctx context.Context, request PlanningFactsRequest) (PlanningFactsResult, error) {
	if p.Store == nil {
		return PlanningFactsResult{}, errors.New("planning facts store is not configured")
	}
	release, err := ResolveActiveRelease(ctx, p.Store)
	if err != nil {
		return PlanningFactsResult{}, err
	}
	result := newPlanningFactsResult(release)
	placeIDs, optionIDs := storableIDs(request.PlaceIDs), storableIDs(request.OptionIDs)
	if len(placeIDs) > 0 {
		records, err := p.Store.PlanningPlaces(ctx, release.ID, placeIDs)
		if err != nil {
			return PlanningFactsResult{}, fmt.Errorf("read places of release %s: %w", release.Version, err)
		}
		for _, record := range records {
			place := record.Place
			if place.WeeklyHours, err = weeklyHours(record.Periods); err != nil {
				return PlanningFactsResult{}, fmt.Errorf("place %q of release %s: %w", place.ID, release.Version, err)
			}
			result.Places[place.ID] = place
		}
	}
	if len(optionIDs) > 0 {
		options, err := p.Store.PlanningOptions(ctx, release.ID, optionIDs)
		if err != nil {
			return PlanningFactsResult{}, fmt.Errorf("read options of release %s: %w", release.Version, err)
		}
		for _, option := range options {
			result.Options[option.ID] = option
		}
	}
	if err := p.readTravel(ctx, release, placeIDs, &result); err != nil {
		return PlanningFactsResult{}, err
	}
	if err := p.readRetired(ctx, release, placeIDs, optionIDs, &result); err != nil {
		return PlanningFactsResult{}, err
	}
	return result, nil
}

// ReadRelease returns the requested places and options as the release with the
// given identifier holds them, whether or not it is the active one, so a
// schedule accepted against a release keeps its names after later releases. It
// reads no travel legs and names nothing from another release: an identifier
// the release lacks is simply absent.
func (p PlanningFacts) ReadRelease(ctx context.Context, releaseID string, request PlanningFactsRequest) (PlanningFactsResult, error) {
	if p.Store == nil {
		return PlanningFactsResult{}, errors.New("planning facts store is not configured")
	}
	result := newPlanningFactsResult(Release{ID: releaseID})
	if placeIDs := storableIDs(request.PlaceIDs); len(placeIDs) > 0 {
		records, err := p.Store.PlanningPlaces(ctx, releaseID, placeIDs)
		if err != nil {
			return PlanningFactsResult{}, fmt.Errorf("read places of release %s: %w", releaseID, err)
		}
		for _, record := range records {
			place := record.Place
			if place.WeeklyHours, err = weeklyHours(record.Periods); err != nil {
				return PlanningFactsResult{}, fmt.Errorf("place %q of release %s: %w", place.ID, releaseID, err)
			}
			result.Places[place.ID] = place
		}
	}
	if optionIDs := storableIDs(request.OptionIDs); len(optionIDs) > 0 {
		options, err := p.Store.PlanningOptions(ctx, releaseID, optionIDs)
		if err != nil {
			return PlanningFactsResult{}, fmt.Errorf("read options of release %s: %w", releaseID, err)
		}
		for _, option := range options {
			result.Options[option.ID] = option
		}
	}
	return result, nil
}

// NoRelease stands for the active release in a read of retired display facts
// when no release is active: it matches no stored release, so every published
// release counts as an earlier one.
const NoRelease = "00000000-0000-0000-0000-000000000000"

// ReadForDisplay returns the facts Read does and, with no active release,
// names every requested identifier from the most recently published release
// that contains it instead of failing. The result then has no release and
// holds no place or option as available.
func (p PlanningFacts) ReadForDisplay(ctx context.Context, request PlanningFactsRequest) (PlanningFactsResult, error) {
	result, err := p.Read(ctx, request)
	if !errors.Is(err, ErrUnavailable) {
		return result, err
	}
	result = newPlanningFactsResult(Release{})
	if err := p.readRetired(ctx, Release{ID: NoRelease}, storableIDs(request.PlaceIDs), storableIDs(request.OptionIDs), &result); err != nil {
		return PlanningFactsResult{}, err
	}
	return result, nil
}

func newPlanningFactsResult(release Release) PlanningFactsResult {
	return PlanningFactsResult{
		Release:        release,
		Places:         map[string]PlanningPlace{},
		Options:        map[string]PlanningOption{},
		TravelMinutes:  map[TravelLeg]int{},
		RetiredPlaces:  map[string]RetiredPlace{},
		RetiredOptions: map[string]RetiredOption{},
	}
}

// readTravel adds the directed legs between the places the release holds.
func (p PlanningFacts) readTravel(ctx context.Context, release Release, requested []string, result *PlanningFactsResult) error {
	found := requested[:0:0]
	for _, id := range requested {
		if _, ok := result.Places[id]; ok {
			found = append(found, id)
		}
	}
	if len(found) == 0 {
		return nil
	}
	legs, err := p.Store.TravelLegs(ctx, release.ID, found)
	if err != nil {
		return fmt.Errorf("read travel legs of release %s: %w", release.Version, err)
	}
	for _, leg := range legs {
		result.TravelMinutes[TravelLeg{From: leg.From, To: leg.To}] = leg.Minutes
	}
	return nil
}

// readRetired adds the display facts of the requested identifiers that the
// active release lacks.
func (p PlanningFacts) readRetired(ctx context.Context, release Release, placeIDs, optionIDs []string, result *PlanningFactsResult) error {
	var missingPlaces, missingOptions []string
	for _, id := range placeIDs {
		if _, ok := result.Places[id]; !ok {
			missingPlaces = append(missingPlaces, id)
		}
	}
	for _, id := range optionIDs {
		if _, ok := result.Options[id]; !ok {
			missingOptions = append(missingOptions, id)
		}
	}
	if len(missingPlaces) > 0 {
		retired, err := p.Store.RetiredPlaces(ctx, release.ID, missingPlaces)
		if err != nil {
			return fmt.Errorf("read retired places: %w", err)
		}
		for _, place := range retired {
			result.RetiredPlaces[place.ID] = place
		}
	}
	if len(missingOptions) > 0 {
		retired, err := p.Store.RetiredOptions(ctx, release.ID, missingOptions)
		if err != nil {
			return fmt.Errorf("read retired options: %w", err)
		}
		for _, option := range retired {
			result.RetiredOptions[option.ID] = option
		}
	}
	return nil
}

// storableIDs returns the distinct identifiers that a place or option could
// have, in request order. The others name nothing and never reach storage.
func storableIDs(ids []string) []string {
	var out []string
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if storablePlaceID(id) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
