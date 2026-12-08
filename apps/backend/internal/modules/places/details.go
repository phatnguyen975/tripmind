package places

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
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

// weekdayCount is the number of weekdays. WeeklyHours is indexed from zero,
// so Monday is index 0 and Sunday index 6.
const weekdayCount = 7

// OpeningPeriod is one regular opening period. It belongs to the weekday it
// starts on, numbered from Monday (1) to Sunday (7); ClosesAt can pass 1440
// (24:00) for an overnight period.
type OpeningPeriod struct {
	Weekday           int
	OpensAt, ClosesAt int // minutes after midnight of Weekday
}

// Period is an opening period within one weekday's list.
type Period struct {
	OpensAt, ClosesAt int // minutes after midnight; ClosesAt can pass 1440
}

// Visit-charge relations of a priced option, as the contract names them.
const (
	CoversVisit = "coversVisit"
	AddOn       = "addOn"
	Unresolved  = "unresolved"
)

// PricedOption is a checked menu item, ticket or service of one place.
type PricedOption struct {
	ID, Name            string
	Kind                string // ticket, food, drink or service
	PriceVND            int64
	VisitChargeRelation string // CoversVisit, AddOn or Unresolved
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
	WeeklyHours         [weekdayCount][]Period // Monday first; an empty day is closed
	Images              []PlaceImage           // approved images in recorded order
	PricedOptions       []PricedOption         // options of this place by ID in byte order
	OpeningHoursNote    *string
	ListedVisitPriceVND int64
	PriceLevel          int
	TypicalDurationMin  int // typical visit duration in minutes, positive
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
	// OpeningPeriods returns every regular opening period of the place in the
	// release, in no particular order.
	OpeningPeriods(ctx context.Context, releaseID, placeID string) ([]OpeningPeriod, error)
	// PlaceImages returns the approved images of the place in the release in
	// recorded order, the lowest position first.
	PlaceImages(ctx context.Context, releaseID, placeID string) ([]ImageRecord, error)
	// PricedOptions returns every priced option of the place in the release,
	// ordered by identifier in byte order.
	PricedOptions(ctx context.Context, releaseID, placeID string) ([]PricedOption, error)
}

// DetailsReader serves public place details.
type DetailsReader struct {
	Store DetailsStore
	Media MediaURLs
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
	periods, err := r.Store.OpeningPeriods(ctx, release.ID, placeID)
	if err != nil {
		return PlaceDetails{}, fmt.Errorf("read opening periods of place %q of release %s: %w", placeID, release.Version, err)
	}
	images, err := r.Store.PlaceImages(ctx, release.ID, placeID)
	if err != nil {
		return PlaceDetails{}, fmt.Errorf("read images of place %q of release %s: %w", placeID, release.Version, err)
	}
	options, err := r.Store.PricedOptions(ctx, release.ID, placeID)
	if err != nil {
		return PlaceDetails{}, fmt.Errorf("read priced options of place %q of release %s: %w", placeID, release.Version, err)
	}
	details.Release = release
	details.PricedOptions = append(make([]PricedOption, 0, len(options)), options...)
	details.Images = make([]PlaceImage, len(images))
	for i, image := range images {
		details.Images[i] = publishedImage(r.Media, image)
	}
	details.WeeklyHours, err = weeklyHours(periods)
	if err != nil {
		return PlaceDetails{}, fmt.Errorf("place %q of release %s: %w", placeID, release.Version, err)
	}
	return details, nil
}

// publishedImage gives a stored image its public URL, built from its object
// key by the same builder search uses.
func publishedImage(media MediaURLs, image ImageRecord) PlaceImage {
	return PlaceImage{
		URL: media.ImageURL(image.ObjectKey), Author: image.Author, License: image.License,
		LicenseURL: image.LicenseURL, SourcePageURL: image.SourcePageURL,
	}
}

// weeklyHours lists each period only on the weekday where it starts, ordered
// by opening time. An overnight period keeps its closing time after 24:00
// and is not repeated on the next weekday.
func weeklyHours(periods []OpeningPeriod) ([weekdayCount][]Period, error) {
	var week [weekdayCount][]Period
	for _, period := range periods {
		if period.Weekday < 1 || period.Weekday > weekdayCount {
			return week, fmt.Errorf("opening period on weekday %d", period.Weekday)
		}
		day := period.Weekday - 1
		week[day] = append(week[day], Period{OpensAt: period.OpensAt, ClosesAt: period.ClosesAt})
	}
	for _, day := range week {
		slices.SortFunc(day, func(a, b Period) int { return cmp.Compare(a.OpensAt, b.OpensAt) })
	}
	return week, nil
}

// storablePlaceID reports whether a place identifier could exist. PostgreSQL
// rejects text with a NUL character or invalid UTF-8, so such a value must
// never be sent as a query parameter; it names no place.
func storablePlaceID(id string) bool {
	return strings.TrimSpace(id) != "" && utf8.ValidString(id) && !strings.ContainsRune(id, 0) &&
		utf8.RuneCountInString(id) <= maxPlaceIDLength
}
