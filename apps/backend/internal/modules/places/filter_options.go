package places

import (
	"context"
	"fmt"
	"slices"
)

// priceLevels are the four spending bands every release supports.
var priceLevels = []int{1, 2, 3, 4}

// PlaceType is a place type of a checked release with its Vietnamese label.
type PlaceType struct {
	Code    string
	LabelVI string
}

// FilterOptions holds the filter values of the active release.
type FilterOptions struct {
	Release     Release
	Types       []PlaceType
	Districts   []string
	PriceLevels []int
}

// FilterValueStore reads the filter values of one resolved release.
type FilterValueStore interface {
	ReleaseStore
	// FilterValues returns the types ordered by code in byte order and the
	// districts ordered by Vietnamese collation, both from the given release.
	FilterValues(ctx context.Context, releaseID string) ([]PlaceType, []string, error)
}

// FilterOptionsReader serves the values a traveler can filter places by.
type FilterOptionsReader struct {
	Store FilterValueStore
}

// Read returns the filter values of the active release.
func (r FilterOptionsReader) Read(ctx context.Context) (FilterOptions, error) {
	release, err := ResolveActiveRelease(ctx, r.Store)
	if err != nil {
		return FilterOptions{}, err
	}
	types, districts, err := r.Store.FilterValues(ctx, release.ID)
	if err != nil {
		return FilterOptions{}, fmt.Errorf("read filter values of release %s: %w", release.Version, err)
	}
	return FilterOptions{Release: release, Types: types, Districts: districts, PriceLevels: slices.Clone(priceLevels)}, nil
}
