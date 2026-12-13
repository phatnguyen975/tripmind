package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/placesql"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var (
	_ places.PlanningCatalogStore = PlaceCatalog{}
	_ planning.AgentCalendars     = PlanningCalendars{}
)

// CatalogPlaces returns every place of one release, ordered by ID.
func (c PlaceCatalog) CatalogPlaces(ctx context.Context, releaseID string) ([]places.CatalogRecord, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).ListCatalogPlaces(ctx, id)
	if err != nil {
		return nil, err
	}
	records := make([]places.CatalogRecord, len(rows))
	for i, row := range rows {
		records[i] = places.CatalogRecord{PlaceID: row.PlaceID, TypeCode: row.Category, District: row.District,
			Description: row.Description, PriceLevel: int(row.PriceLevel)}
	}
	return records, nil
}

// ReleaseOptions returns every priced option of one release, ordered by ID.
func (c PlaceCatalog) ReleaseOptions(ctx context.Context, releaseID string) ([]places.PlanningOption, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).ListReleaseOptions(ctx, id)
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

// PinnedCalendars returns the holiday calendar releases with the given
// identifiers, whether or not they are active. A holiday's names are joined.
func (c PlanningCalendars) PinnedCalendars(ctx context.Context, releaseIDs []string) ([]planning.AgentHolidayCalendar, error) {
	ids := make([]pgtype.UUID, len(releaseIDs))
	for i, releaseID := range releaseIDs {
		id, err := parseUUID(releaseID)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	q := planningsql.New(c.db())
	rows, err := q.ListHolidayCalendarReleases(ctx, ids)
	if err != nil {
		return nil, err
	}
	index := make(map[pgtype.UUID]int, len(rows))
	calendars := make([]planning.AgentHolidayCalendar, len(rows))
	for i, row := range rows {
		index[row.ID] = i
		calendars[i] = planning.AgentHolidayCalendar{ReleaseID: row.ID.String(), Version: row.Version,
			CoversFrom: localDate(row.CoverageStart), CoversTo: localDate(row.CoverageEnd),
			Holidays: map[planning.LocalDate]string{}}
	}
	holidays, err := q.ListPublicHolidayNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, holiday := range holidays {
		calendars[index[holiday.ReleaseID]].Holidays[localDate(holiday.HolidayDate)] = strings.Join(holiday.Names, ", ")
	}
	return calendars, nil
}
