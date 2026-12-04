package postgres

import (
	"context"
	"errors"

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
}

// ActiveRelease returns the active checked release, or places.ErrUnavailable
// when no release is active.
func (c PlaceCatalog) ActiveRelease(ctx context.Context) (places.Release, error) {
	row, err := placesql.New(c.Pool).FindActiveRelease(ctx)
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
	var id pgtype.UUID
	if err := id.Scan(releaseID); err != nil {
		return nil, nil, err
	}
	queries := placesql.New(c.Pool)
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
