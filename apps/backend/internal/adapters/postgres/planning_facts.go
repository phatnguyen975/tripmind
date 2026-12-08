package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/placesql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

var _ places.PlanningFactsStore = PlaceCatalog{}

// PlanningPlaces returns the requested places of one release with their
// regular opening periods and verified holiday hours.
func (c PlaceCatalog) PlanningPlaces(ctx context.Context, releaseID string, placeIDs []string) ([]places.PlanningPlaceRecord, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, err
	}
	q := placesql.New(c.db())
	rows, err := q.ListPlanningPlaces(ctx, placesql.ListPlanningPlacesParams{ReleaseID: id, PlaceIds: placeIDs})
	if err != nil {
		return nil, err
	}
	records := make([]places.PlanningPlaceRecord, len(rows))
	index := make(map[string]int, len(rows))
	for i, row := range rows {
		place := places.PlanningPlace{
			ID: row.ID, NameVI: row.NameVi, NameEN: row.NameEn,
			Latitude: row.Latitude, Longitude: row.Longitude, Outdoor: row.IndoorOutdoor == "outdoor",
			TypicalDurationMin: int(row.TypicalDurationMin),
		}
		if row.HasDefaultVisitPrice {
			price := row.ListedVisitPriceVnd
			place.DefaultVisitChargeVND = &price
		}
		records[i].Place = place
		index[row.ID] = i
	}
	periods, err := q.ListPlanningOpeningPeriods(ctx, placesql.ListPlanningOpeningPeriodsParams{ReleaseID: id, PlaceIds: placeIDs})
	if err != nil {
		return nil, err
	}
	for _, row := range periods {
		i, ok := index[row.PlaceID]
		if !ok {
			return nil, fmt.Errorf("opening period of place %s that the release read did not return", row.PlaceID)
		}
		records[i].Periods = append(records[i].Periods, places.OpeningPeriod{
			Weekday: int(row.Weekday), OpensAt: int(row.OpensAtMinute), ClosesAt: int(row.ClosesAtMinute),
		})
	}
	holidays, err := q.ListPlanningHolidayHours(ctx, placesql.ListPlanningHolidayHoursParams{ReleaseID: id, PlaceIds: placeIDs})
	if err != nil {
		return nil, err
	}
	for _, row := range holidays {
		i, ok := index[row.PlaceID]
		if !ok {
			return nil, fmt.Errorf("holiday hours of place %s that the release read did not return", row.PlaceID)
		}
		var pairs [][2]int
		if err := json.Unmarshal(row.Periods, &pairs); err != nil {
			return nil, fmt.Errorf("decode holiday hours of place %s: %w", row.PlaceID, err)
		}
		hours := make([]places.Period, len(pairs))
		for j, pair := range pairs {
			hours[j] = places.Period{OpensAt: pair[0], ClosesAt: pair[1]}
		}
		if records[i].Place.HolidayHours == nil {
			records[i].Place.HolidayHours = map[string][]places.Period{}
		}
		records[i].Place.HolidayHours[row.LocalDate.Time.Format(time.DateOnly)] = hours
	}
	return records, nil
}

// PlanningOptions returns the requested options of one release by option ID.
func (c PlaceCatalog) PlanningOptions(ctx context.Context, releaseID string, optionIDs []string) ([]places.PlanningOption, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).ListPlanningOptions(ctx, placesql.ListPlanningOptionsParams{ReleaseID: id, OptionIds: optionIDs})
	if err != nil {
		return nil, err
	}
	options := make([]places.PlanningOption, len(rows))
	for i, row := range rows {
		relation, ok := visitChargeRelations[row.VisitPriceEffect]
		if !ok {
			return nil, fmt.Errorf("option %s of place %s has visit price effect %q", row.OptionID, row.PlaceID, row.VisitPriceEffect)
		}
		options[i] = places.PlanningOption{ID: row.OptionID, PlaceID: row.PlaceID, Name: row.Name, PriceVND: row.PriceVnd, VisitChargeRelation: relation}
	}
	return options, nil
}

// TravelLegs returns the directed legs of one release between the listed
// places.
func (c PlaceCatalog) TravelLegs(ctx context.Context, releaseID string, placeIDs []string) ([]places.TravelRecord, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).ListPlanningTravelLegs(ctx, placesql.ListPlanningTravelLegsParams{ReleaseID: id, PlaceIds: placeIDs})
	if err != nil {
		return nil, err
	}
	legs := make([]places.TravelRecord, len(rows))
	for i, row := range rows {
		legs[i] = places.TravelRecord{From: row.OriginPlaceID, To: row.DestinationPlaceID, Minutes: int(row.DurationMinutes)}
	}
	return legs, nil
}

// RetiredPlaces returns the display facts of each listed place from the most
// recently published release other than the active one that contains it.
func (c PlaceCatalog) RetiredPlaces(ctx context.Context, activeReleaseID string, placeIDs []string) ([]places.RetiredPlace, error) {
	id, err := parseUUID(activeReleaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).ListRetiredPlaces(ctx, placesql.ListRetiredPlacesParams{PlaceIds: placeIDs, ActiveReleaseID: id})
	if err != nil {
		return nil, err
	}
	retired := make([]places.RetiredPlace, len(rows))
	for i, row := range rows {
		retired[i] = places.RetiredPlace{ID: row.ID, NameVI: row.NameVi, NameEN: row.NameEn, Outdoor: row.IndoorOutdoor == "outdoor"}
	}
	return retired, nil
}

// RetiredOptions returns the display facts of each listed option from the
// most recently published release other than the active one that contains it.
func (c PlaceCatalog) RetiredOptions(ctx context.Context, activeReleaseID string, optionIDs []string) ([]places.RetiredOption, error) {
	id, err := parseUUID(activeReleaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).ListRetiredOptions(ctx, placesql.ListRetiredOptionsParams{OptionIds: optionIDs, ActiveReleaseID: id})
	if err != nil {
		return nil, err
	}
	retired := make([]places.RetiredOption, len(rows))
	for i, row := range rows {
		retired[i] = places.RetiredOption{ID: row.OptionID, PlaceID: row.PlaceID, Name: row.Name}
	}
	return retired, nil
}
