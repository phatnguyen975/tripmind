package places

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// maxPlaceIDLength is the longest identifier the contract accepts, in
// characters.
const maxPlaceIDLength = 64

// ErrPlaceNotFound reports that no place with the requested identifier is in
// the active release. A malformed identifier is the same outcome: it cannot
// name a place, so it never reaches storage.
var ErrPlaceNotFound = errors.New("the place is not in the active release")

// Location is a WGS 84 map position. Precision is "poi" for the place itself
// and "street" for an approximate street position.
type Location struct {
	Latitude, Longitude float64
	Precision           string
}

// Source is a page that supports checked facts, with the topics it covers.
type Source struct {
	URL    string
	Covers []string
}

// PlaceDetails is the checked facts of one place in one release.
type PlaceDetails struct {
	Release             Release
	ID, NameVI          string
	NameEN              *string
	Type                PlaceType
	District            string
	Address             string
	Description         string
	Location            Location
	OpeningHoursNote    *string
	ListedVisitPriceVND int64
	PriceLevel          int
	Sources             []Source
	CheckedOn           string // YYYY-MM-DD
}

// DetailsStore reads one place of one release.
type DetailsStore interface {
	ReleaseStore
	// PlaceFacts returns the checked facts of the place in the release, or
	// ErrPlaceNotFound when the release holds no such place. The Release field
	// of the result is not filled.
	PlaceFacts(ctx context.Context, releaseID, placeID string) (PlaceDetails, error)
}

// DetailsReader serves public place details.
type DetailsReader struct {
	Store DetailsStore
}

// Read returns one place of the active release. It resolves the release
// first, so no active release is ErrUnavailable for every identifier. An
// identifier that no place can have is ErrPlaceNotFound without a read; any
// other read is scoped by the resolved release and the place.
func (r DetailsReader) Read(ctx context.Context, placeID string) (PlaceDetails, error) {
	release, err := ResolveActiveRelease(ctx, r.Store)
	if err != nil {
		return PlaceDetails{}, err
	}
	if !storablePlaceID(placeID) {
		return PlaceDetails{}, ErrPlaceNotFound
	}
	details, err := r.Store.PlaceFacts(ctx, release.ID, placeID)
	if err != nil {
		if errors.Is(err, ErrPlaceNotFound) {
			return PlaceDetails{}, ErrPlaceNotFound
		}
		return PlaceDetails{}, fmt.Errorf("read place %q of release %s: %w", placeID, release.Version, err)
	}
	details.Release = release
	return details, nil
}

// storablePlaceID reports whether a place identifier could exist. PostgreSQL
// rejects text with a NUL character or invalid UTF-8, so such a value must
// never be sent as a query parameter; it names no place.
func storablePlaceID(id string) bool {
	return strings.TrimSpace(id) != "" && utf8.ValidString(id) && !strings.ContainsRune(id, 0) &&
		utf8.RuneCountInString(id) <= maxPlaceIDLength
}
