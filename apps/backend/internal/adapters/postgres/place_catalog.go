package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/placesql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// PlaceCatalog reads checked places of the active release from PostgreSQL.
// Every read after ActiveRelease is scoped by the release it returned.
type PlaceCatalog struct {
	Pool *pgxpool.Pool
	// tx, when set, runs every read on that transaction instead of the pool. A
	// Save reads the release facts on its own transaction so that a second
	// connection is not held for the same Save.
	tx pgx.Tx
}

// db is what the catalog's queries run on.
func (c PlaceCatalog) db() placesql.DBTX {
	if c.tx != nil {
		return c.tx
	}
	return c.Pool
}

// ActiveRelease returns the active checked release, or places.ErrUnavailable
// when no release is active.
func (c PlaceCatalog) ActiveRelease(ctx context.Context) (places.Release, error) {
	row, err := placesql.New(c.db()).FindActiveRelease(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return places.Release{}, places.ErrUnavailable
	}
	if err != nil {
		return places.Release{}, err
	}
	return places.Release{ID: row.ID.String(), Version: row.Version}, nil
}

// FilterValues returns the types ordered by code in byte order and the
// districts ordered by Vietnamese collation for one release.
func (c PlaceCatalog) FilterValues(ctx context.Context, releaseID string) ([]places.PlaceType, []string, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, nil, err
	}
	queries := placesql.New(c.db())
	typeRows, err := queries.ListReleaseTypes(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	districts, err := queries.ListReleaseDistricts(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	types := make([]places.PlaceType, len(typeRows))
	for i, row := range typeRows {
		types[i] = places.PlaceType{Code: row.Code, LabelVI: row.LabelVi}
	}
	return types, districts, nil
}

// SearchPlaces returns the places of one release in the order the contract
// defines for the parameters.
func (c PlaceCatalog) SearchPlaces(ctx context.Context, params places.SearchParams) ([]places.PlaceRecord, error) {
	id, err := parseUUID(params.ReleaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).SearchPlaces(ctx, placesql.SearchPlacesParams{
		ReleaseID: id, Keyword: params.Keyword, Types: params.Types, Districts: params.Districts, PriceLevels: priceLevels(params.PriceLevels),
		Weekday: int32(params.Weekday), Minute: int32(params.Minute), Lang: params.Lang, RowOffset: int32(params.Offset), RowLimit: int32(params.Limit),
	})
	if err != nil {
		return nil, err
	}
	records := make([]places.PlaceRecord, len(rows))
	for i, row := range rows {
		records[i] = places.PlaceRecord{
			ID: row.ID, NameVI: row.NameVi, NameEN: row.NameEn, TypeCode: row.TypeCode, TypeLabelVI: row.TypeLabelVi,
			District: row.District, PriceLevel: int(row.PriceLevel),
		}
		if row.ImageObjectKey != nil && row.ImageAuthor != nil && row.ImageLicense != nil && row.ImageSourcePageUrl != nil {
			records[i].Image = &places.ImageRecord{
				ObjectKey: *row.ImageObjectKey, Author: *row.ImageAuthor, License: *row.ImageLicense,
				LicenseURL: row.ImageLicenseUrl, SourcePageURL: *row.ImageSourcePageUrl,
			}
		}
	}
	return records, nil
}

// PlaceFacts returns the checked facts of one place of one release.
func (c PlaceCatalog) PlaceFacts(ctx context.Context, releaseID, placeID string) (places.PlaceDetails, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return places.PlaceDetails{}, err
	}
	row, err := placesql.New(c.db()).FindPlaceFacts(ctx, placesql.FindPlaceFactsParams{ReleaseID: id, PlaceID: placeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return places.PlaceDetails{}, places.ErrPlaceNotFound
	}
	if err != nil {
		return places.PlaceDetails{}, err
	}
	var stored []struct {
		URL    string   `json:"url"`
		Covers []string `json:"covers"`
	}
	if err := json.Unmarshal(row.Sources, &stored); err != nil {
		return places.PlaceDetails{}, fmt.Errorf("decode sources of place %s: %w", placeID, err)
	}
	sources := make([]places.Source, len(stored))
	for i, source := range stored {
		sources[i] = places.Source{URL: source.URL, Covers: source.Covers}
	}
	return places.PlaceDetails{
		ID: row.ID, NameVI: row.NameVi, NameEN: row.NameEn,
		Type: places.PlaceType{Code: row.TypeCode, LabelVI: row.TypeLabelVi}, District: row.District,
		Address: row.Address, Description: row.Description,
		Location:         places.Location{Latitude: row.Latitude, Longitude: row.Longitude, Precision: row.CoordPrecision},
		OpeningHoursNote: row.OpeningHoursNote, ListedVisitPriceVND: row.ListedVisitPriceVnd, PriceLevel: int(row.PriceLevel),
		TypicalDurationMin: int(row.TypicalDurationMin), Sources: sources, CheckedOn: row.CheckedAt.Time.Format(time.DateOnly),
	}, nil
}

// OpeningPeriods returns the regular opening periods of one place of one
// release.
func (c PlaceCatalog) OpeningPeriods(ctx context.Context, releaseID, placeID string) ([]places.OpeningPeriod, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).ListPlaceOpeningPeriods(ctx, placesql.ListPlaceOpeningPeriodsParams{ReleaseID: id, PlaceID: placeID})
	if err != nil {
		return nil, err
	}
	periods := make([]places.OpeningPeriod, len(rows))
	for i, row := range rows {
		periods[i] = places.OpeningPeriod{Weekday: int(row.Weekday), OpensAt: int(row.OpensAtMinute), ClosesAt: int(row.ClosesAtMinute)}
	}
	return periods, nil
}

// PlaceImages returns the approved images of one place of one release in
// recorded order.
func (c PlaceCatalog) PlaceImages(ctx context.Context, releaseID, placeID string) ([]places.ImageRecord, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).ListPlaceImages(ctx, placesql.ListPlaceImagesParams{ReleaseID: id, PlaceID: placeID})
	if err != nil {
		return nil, err
	}
	images := make([]places.ImageRecord, len(rows))
	for i, row := range rows {
		images[i] = places.ImageRecord{
			ObjectKey: row.ObjectKey, Author: row.Author, License: row.License, LicenseURL: row.LicenseUrl, SourcePageURL: row.SourcePageUrl,
		}
	}
	return images, nil
}

// PricedOptions returns the priced options of one place of one release
// ordered by identifier in byte order.
func (c PlaceCatalog) PricedOptions(ctx context.Context, releaseID, placeID string) ([]places.PricedOption, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, err
	}
	rows, err := placesql.New(c.db()).ListPlacePricedOptions(ctx, placesql.ListPlacePricedOptionsParams{ReleaseID: id, PlaceID: placeID})
	if err != nil {
		return nil, err
	}
	options := make([]places.PricedOption, len(rows))
	for i, row := range rows {
		relation, ok := visitChargeRelations[row.VisitPriceEffect]
		if !ok {
			return nil, fmt.Errorf("option %s of place %s has visit price effect %q", row.OptionID, placeID, row.VisitPriceEffect)
		}
		options[i] = places.PricedOption{ID: row.OptionID, Name: row.Name, Kind: row.Kind, PriceVND: row.PriceVnd, VisitChargeRelation: relation}
	}
	return options, nil
}

// visitChargeRelations maps the stored visit price effect to the relation the
// contract names.
var visitChargeRelations = map[string]string{
	"covers_visit": places.CoversVisit,
	"add_on":       places.AddOn,
	"unresolved":   places.Unresolved,
}

func parseUUID(value string) (pgtype.UUID, error) {
	var id pgtype.UUID
	err := id.Scan(value)
	return id, err
}

func priceLevels(levels []int) []int16 {
	out := make([]int16, len(levels))
	for i, level := range levels {
		out[i] = int16(level)
	}
	return out
}
