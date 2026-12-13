package places

import (
	"context"
	"errors"
	"fmt"
)

// CatalogRecord is what a release records about one place for searching,
// beside its planning facts.
type CatalogRecord struct {
	PlaceID, TypeCode, District, Description string
	PriceLevel                               int
}

// CatalogPlace is one place of a release with its planning facts, what it is
// searched by and its priced options.
type CatalogPlace struct {
	Place                           PlanningPlace
	TypeCode, District, Description string
	PriceLevel                      int
	Options                         []PlanningOption
}

// PlanningCatalogStore reads the places of one release.
type PlanningCatalogStore interface {
	// CatalogPlaces returns every place of the release, ordered by ID.
	CatalogPlaces(ctx context.Context, releaseID string) ([]CatalogRecord, error)
	PlanningPlaces(ctx context.Context, releaseID string, placeIDs []string) ([]PlanningPlaceRecord, error)
	// ReleaseOptions returns every priced option of the release, ordered by ID.
	ReleaseOptions(ctx context.Context, releaseID string) ([]PlanningOption, error)
	TravelLegs(ctx context.Context, releaseID string, placeIDs []string) ([]TravelRecord, error)
}

// PlanningCatalog supplies a whole release to Itinerary Planning in process. It
// reads the release it is given, active or not.
type PlanningCatalog struct {
	Store PlanningCatalogStore
}

// Places returns every place of the release, ordered by ID. A release that
// holds nothing has no places.
func (c PlanningCatalog) Places(ctx context.Context, releaseID string) ([]CatalogPlace, error) {
	if c.Store == nil {
		return nil, errors.New("planning catalog store is not configured")
	}
	records, err := c.Store.CatalogPlaces(ctx, releaseID)
	if err != nil {
		return nil, fmt.Errorf("read the places of release %s: %w", releaseID, err)
	}
	if len(records) == 0 {
		return nil, nil
	}
	ids := make([]string, len(records))
	for i, record := range records {
		ids[i] = record.PlaceID
	}
	planned, err := c.Store.PlanningPlaces(ctx, releaseID, ids)
	if err != nil {
		return nil, fmt.Errorf("read the facts of release %s: %w", releaseID, err)
	}
	facts := make(map[string]PlanningPlace, len(planned))
	for _, record := range planned {
		place := record.Place
		if place.WeeklyHours, err = weeklyHours(record.Periods); err != nil {
			return nil, fmt.Errorf("place %q of release %s: %w", place.ID, releaseID, err)
		}
		facts[place.ID] = place
	}
	options, err := c.Store.ReleaseOptions(ctx, releaseID)
	if err != nil {
		return nil, fmt.Errorf("read the options of release %s: %w", releaseID, err)
	}
	byPlace := map[string][]PlanningOption{}
	for _, option := range options {
		byPlace[option.PlaceID] = append(byPlace[option.PlaceID], option)
	}
	out := make([]CatalogPlace, len(records))
	for i, record := range records {
		place, found := facts[record.PlaceID]
		if !found {
			return nil, fmt.Errorf("release %s holds no facts for place %q", releaseID, record.PlaceID)
		}
		out[i] = CatalogPlace{Place: place, TypeCode: record.TypeCode, District: record.District,
			Description: record.Description, PriceLevel: record.PriceLevel, Options: byPlace[record.PlaceID]}
	}
	return out, nil
}

// TravelMinutes returns the directed motorbike minutes of the release between
// the listed places. A leg the release does not hold has no entry.
func (c PlanningCatalog) TravelMinutes(ctx context.Context, releaseID string, placeIDs []string) (map[TravelLeg]int, error) {
	if c.Store == nil {
		return nil, errors.New("planning catalog store is not configured")
	}
	legs, err := c.Store.TravelLegs(ctx, releaseID, placeIDs)
	if err != nil {
		return nil, fmt.Errorf("read the travel legs of release %s: %w", releaseID, err)
	}
	minutes := make(map[TravelLeg]int, len(legs))
	for _, leg := range legs {
		minutes[TravelLeg{From: leg.From, To: leg.To}] = leg.Minutes
	}
	return minutes, nil
}
