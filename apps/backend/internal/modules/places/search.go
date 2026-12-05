package places

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Page sizes of a place search.
const (
	DefaultLimit = 20
	MaxLimit     = 50
)

// Display languages that order browse results.
const (
	LangVI = "vi"
	LangEN = "en"
)

// Reason codes of a rejected query parameter, as the contract documents them.
const (
	CodeUnknownParameter = "unknownParameter"
	CodeUnknownValue     = "unknownValue"
	CodeInvalidFormat    = "invalidFormat"
	CodeOutOfRange       = "outOfRange"
	CodeTooLong          = "tooLong"
	CodeRepeated         = "repeated"
	CodeCursorMismatch   = "cursorMismatch"
)

// ErrStaleCursor reports a cursor issued under a release that is no longer
// active. The traveler starts again from the first page.
var ErrStaleCursor = errors.New("the cursor belongs to another release")

// InvalidParameter names one rejected query parameter and the reason.
type InvalidParameter struct {
	Name    string
	Code    string
	Message string
}

// InvalidQueryError lists every rejected query parameter of one search.
type InvalidQueryError struct {
	Parameters []InvalidParameter
}

func (e *InvalidQueryError) Error() string {
	names := make([]string, len(e.Parameters))
	for i, parameter := range e.Parameters {
		names[i] = parameter.Name
	}
	return "invalid place query: " + strings.Join(names, ", ")
}

// SearchQuery is a place search whose values the transport has read. Rejected
// carries what the transport could not accept; Search adds the value and
// cursor checks that need the active release and rejects all of them together.
type SearchQuery struct {
	Keyword     string // trimmed; blank browses
	Types       []string
	Districts   []string
	PriceLevels []int
	Weekday     int  // 1 (Monday) to 7 (Sunday); 0 for any weekday
	Minute      *int // minutes after midnight; nil for any time
	Lang        string
	Limit       int
	Cursor      string
	Rejected    []InvalidParameter
}

// PlaceSummary is one search result.
type PlaceSummary struct {
	ID           string
	NameVI       string
	NameEN       *string
	Type         PlaceType
	District     string
	PriceLevel   int
	PrimaryImage *PlaceImage
}

// PlaceImage is a published image with its attribution.
type PlaceImage struct {
	URL           string
	Author        string
	License       string
	LicenseURL    *string
	SourcePageURL string
}

// SearchPage is one page of matching places from a single release.
type SearchPage struct {
	Release    Release
	Items      []PlaceSummary
	NextCursor *string
}

// PlaceRecord is a stored search result before its image URL is derived.
type PlaceRecord struct {
	ID, NameVI  string
	NameEN      *string
	TypeCode    string
	TypeLabelVI string
	District    string
	PriceLevel  int
	Image       *ImageRecord
}

// ImageRecord is the first published image of a place.
type ImageRecord struct {
	ObjectKey     string
	Author        string
	License       string
	LicenseURL    *string
	SourcePageURL string
}

// SearchParams is a normalized search over one resolved release.
type SearchParams struct {
	ReleaseID   string
	Keyword     string
	Types       []string
	Districts   []string
	PriceLevels []int
	Weekday     int
	Minute      int // -1 for any time
	Lang        string
	Offset      int
	Limit       int
}

// SearchStore reads matching places of one release.
type SearchStore interface {
	FilterValueStore
	// SearchPlaces returns up to Limit places from Offset, ordered as the
	// contract defines for the parameters.
	SearchPlaces(ctx context.Context, params SearchParams) ([]PlaceRecord, error)
}

// MediaURLs derives public image URLs from release-scoped object keys.
type MediaURLs interface {
	ImageURL(objectKey string) string
}

// Searcher serves public place search.
type Searcher struct {
	Store SearchStore
	Media MediaURLs
}

// Search returns one page of the active release. It resolves the release
// once, then checks a cursor and the filter values against it before reading.
// The checks run in a fixed order: no active release is ErrUnavailable, a
// cursor of another release is ErrStaleCursor, and every other rejection is
// one InvalidQueryError that lists each rejected parameter once.
func (s Searcher) Search(ctx context.Context, query SearchQuery) (SearchPage, error) {
	release, err := ResolveActiveRelease(ctx, s.Store)
	if err != nil {
		return SearchPage{}, err
	}
	rejected := slices.Clone(query.Rejected)

	offset := 0
	var issued *cursorToken
	if query.Cursor != "" {
		token, err := decodeCursor(query.Cursor)
		if err != nil {
			rejected = append(rejected, invalid("cursor", CodeInvalidFormat, "The cursor is not valid. Search again without it."))
		} else {
			if token.Release != release.ID {
				return SearchPage{}, ErrStaleCursor
			}
			issued, offset = &token, token.Offset
		}
	}
	if len(query.Types) > 0 || len(query.Districts) > 0 {
		types, districts, err := s.Store.FilterValues(ctx, release.ID)
		if err != nil {
			return SearchPage{}, fmt.Errorf("read filter values of release %s: %w", release.Version, err)
		}
		typeCodes := make([]string, len(types))
		for i, placeType := range types {
			typeCodes[i] = placeType.Code
		}
		if unknown(query.Types, typeCodes) {
			rejected = append(rejected, invalid("type", CodeUnknownValue, "Choose a place type from the filter options."))
		}
		if unknown(query.Districts, districts) {
			rejected = append(rejected, invalid("district", CodeUnknownValue, "Choose a district from the filter options."))
		}
	}
	if issued != nil && issued.Query != fingerprint(query) {
		rejected = append(rejected, invalid("cursor", CodeCursorMismatch, "The cursor belongs to a different search. Search again without it."))
	}
	if len(rejected) > 0 {
		return SearchPage{}, invalidQuery(rejected)
	}

	limit := query.Limit
	if limit < 1 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	minute := -1
	if query.Minute != nil {
		minute = *query.Minute
	}
	records, err := s.Store.SearchPlaces(ctx, SearchParams{
		ReleaseID: release.ID, Keyword: query.Keyword, Types: query.Types, Districts: query.Districts,
		PriceLevels: query.PriceLevels, Weekday: query.Weekday, Minute: minute, Lang: language(query.Lang),
		Offset: offset, Limit: limit + 1,
	})
	if err != nil {
		return SearchPage{}, fmt.Errorf("search places of release %s: %w", release.Version, err)
	}

	page := SearchPage{Release: release, Items: make([]PlaceSummary, 0, min(len(records), limit))}
	for _, record := range records[:min(len(records), limit)] {
		page.Items = append(page.Items, s.summarize(record))
	}
	if len(records) > limit {
		next := encodeCursor(cursorToken{Release: release.ID, Query: fingerprint(query), Offset: offset + limit})
		page.NextCursor = &next
	}
	return page, nil
}

func (s Searcher) summarize(record PlaceRecord) PlaceSummary {
	summary := PlaceSummary{
		ID: record.ID, NameVI: record.NameVI, NameEN: record.NameEN,
		Type: PlaceType{Code: record.TypeCode, LabelVI: record.TypeLabelVI}, District: record.District, PriceLevel: record.PriceLevel,
	}
	if image := record.Image; image != nil {
		summary.PrimaryImage = &PlaceImage{
			URL: s.Media.ImageURL(image.ObjectKey), Author: image.Author, License: image.License,
			LicenseURL: image.LicenseURL, SourcePageURL: image.SourcePageURL,
		}
	}
	return summary
}

// unknown reports whether any requested value is missing from the options.
func unknown(requested, options []string) bool {
	return slices.ContainsFunc(requested, func(value string) bool { return !slices.Contains(options, value) })
}

func invalid(name, code, message string) InvalidParameter {
	return InvalidParameter{Name: name, Code: code, Message: message}
}

// invalidQuery reports the rejected parameters once each, in name order.
func invalidQuery(parameters []InvalidParameter) error {
	seen := map[string]bool{}
	unique := make([]InvalidParameter, 0, len(parameters))
	for _, parameter := range parameters {
		if !seen[parameter.Name] {
			seen[parameter.Name] = true
			unique = append(unique, parameter)
		}
	}
	sort.SliceStable(unique, func(i, j int) bool { return unique[i].Name < unique[j].Name })
	return &InvalidQueryError{Parameters: unique}
}
