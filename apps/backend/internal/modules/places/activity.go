package places

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Account role and status values the activity operations admit. They mirror
// the account records; this package does not import the accounts or groups
// capabilities.
const (
	roleMember   = "member"
	statusActive = "active"
)

// ErrAccessDenied reports that the account may not keep personal place
// activity: it is not an active member.
var ErrAccessDenied = errors.New("access denied")

// Actor is the signed-in account that performs an activity operation. The
// owner of every entry comes from it and from nowhere else.
type Actor struct {
	AccountID string
	Role      string
	Status    string
}

// EligibleMember reports whether the actor may keep personal place activity:
// an active account with the member role. Pending and suspended accounts,
// business accounts and administrators are not eligible.
func EligibleMember(actor Actor) bool {
	return actor.AccountID != "" && actor.Role == roleMember && actor.Status == statusActive
}

// SavedPlace is one entry of a member's want-to-go list with the place facts
// to display. Facts come from the active release, or from the most recently
// published release that contains the place when Available is false.
type SavedPlace struct {
	ID           string
	NameVI       string
	NameEN       *string
	Type         PlaceType
	District     string
	PrimaryImage *PlaceImage // first approved image, or nil
	SavedAt      time.Time
	Available    bool // the place is in the active release
}

// SavedRecord is a stored entry with the facts of the release it was read
// from.
type SavedRecord struct {
	ID          string
	NameVI      string
	NameEN      *string
	TypeCode    string
	TypeLabelVI string
	District    string
	Image       *ImageRecord
	SavedAt     time.Time
	Available   bool
}

// savedPlace turns a stored record into an entry. Without a media base URL no
// image URL can be built, so the entry has no primary image.
func savedPlace(media MediaURLs, record SavedRecord) SavedPlace {
	place := SavedPlace{
		ID: record.ID, NameVI: record.NameVI, NameEN: record.NameEN,
		Type: PlaceType{Code: record.TypeCode, LabelVI: record.TypeLabelVI}, District: record.District,
		SavedAt: record.SavedAt, Available: record.Available,
	}
	if record.Image != nil && media != nil {
		image := publishedImage(media, *record.Image)
		place.PrimaryImage = &image
	}
	return place
}

// SaveStore saves places for a member.
type SaveStore interface {
	ReleaseStore
	// SaveInActiveRelease adds the place to the account's want-to-go list in
	// one transaction that also checks, in this order, that the account is
	// still an active member (ErrAccessDenied), that a release is active
	// (ErrUnavailable) and that the release contains the place
	// (ErrPlaceNotFound). created is false when the place was already saved;
	// the record then holds the original saved time. The record is filled
	// from the active release, with Available true. It returns ErrSaveRaced,
	// having written nothing, when the entry it found already saved was removed
	// before its saved time could be read.
	SaveInActiveRelease(ctx context.Context, accountID, placeID string, savedAt time.Time) (record SavedRecord, created bool, err error)
}

// ErrSaveRaced reports that a save found the place already saved and a
// concurrent removal deleted that entry before its saved time could be read.
var ErrSaveRaced = errors.New("saved entry removed while the save was reading it")

// maxSaveAttempts bounds how often one save is tried while it keeps losing
// that race.
const maxSaveAttempts = 20

// SaveResult is the outcome of a save.
type SaveResult struct {
	Place   SavedPlace
	Created bool // false when the place was already saved
}

// PlaceSaver lets a member save a place of the active release.
type PlaceSaver struct {
	Store SaveStore
	Media MediaURLs // nil leaves entries without an image
	Now   func() time.Time
}

// Save adds the place to the actor's want-to-go list. Repeating it changes
// nothing and returns the original entry. The checks run in the contract's
// order: access, an active release, then the place in that release. A repeat
// that loses its entry to a concurrent removal is tried again, up to
// maxSaveAttempts times; every attempt repeats the checks.
func (s PlaceSaver) Save(ctx context.Context, actor Actor, placeID string) (SaveResult, error) {
	if !EligibleMember(actor) {
		return SaveResult{}, ErrAccessDenied
	}
	if s.Store == nil {
		return SaveResult{}, errors.New("place save store is not configured")
	}
	if !storablePlaceID(placeID) {
		return SaveResult{}, unstorablePlace(ctx, s.Store)
	}
	savedAt := serverTime(s.Now)
	var record SavedRecord
	var created bool
	var err error
	for range maxSaveAttempts {
		record, created, err = s.Store.SaveInActiveRelease(ctx, actor.AccountID, placeID, savedAt)
		if !errors.Is(err, ErrSaveRaced) {
			break
		}
	}
	if err != nil {
		if refusedWrite(err) {
			return SaveResult{}, err
		}
		return SaveResult{}, fmt.Errorf("save place %q: %w", placeID, err)
	}
	record.Available = true
	return SaveResult{Place: savedPlace(s.Media, record), Created: created}, nil
}

// unstorablePlace answers a write for an identifier no place can have. An
// unavailable catalog still outranks a missing place.
func unstorablePlace(ctx context.Context, releases ReleaseStore) error {
	if _, err := ResolveActiveRelease(ctx, releases); err != nil {
		return err
	}
	return ErrPlaceNotFound
}

// serverTime reads the clock, or the system one when now is nil. PostgreSQL
// keeps microseconds, so a store is offered exactly what it keeps.
func serverTime(now func() time.Time) time.Time {
	if now == nil {
		now = time.Now
	}
	return now().UTC().Truncate(time.Microsecond)
}

// refusedWrite reports an error that is the documented answer of an activity
// write, to be returned as it is.
func refusedWrite(err error) bool {
	return errors.Is(err, ErrAccessDenied) || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrPlaceNotFound)
}

// RemoveStore removes entries from a member's want-to-go list.
type RemoveStore interface {
	// RemoveSavedPlace deletes the account's entry for the place. A place that
	// is not saved, unknown or retired is not an error. It reads no release.
	RemoveSavedPlace(ctx context.Context, accountID, placeID string) error
}

// PlaceRemover lets a member remove a place from their want-to-go list.
type PlaceRemover struct {
	Store RemoveStore
}

// Remove deletes the actor's entry for the place. It never consults the
// active release, so it works while none is active and for a retired place.
// Every outcome for an eligible member is success: an identifier that no place
// can have names no entry and is not sent to storage.
func (r PlaceRemover) Remove(ctx context.Context, actor Actor, placeID string) error {
	if !EligibleMember(actor) {
		return ErrAccessDenied
	}
	if r.Store == nil {
		return errors.New("place remove store is not configured")
	}
	if !storablePlaceID(placeID) {
		return nil
	}
	if err := r.Store.RemoveSavedPlace(ctx, actor.AccountID, placeID); err != nil {
		return fmt.Errorf("remove saved place %q: %w", placeID, err)
	}
	return nil
}

const (
	// DefaultListLimit and MaxListLimit bound the page size of an activity
	// list; MinListLimit is its smallest page.
	DefaultListLimit = 20
	MinListLimit     = 1
	MaxListLimit     = 50
)

// ErrInvalidListQuery reports a page size outside the allowed range.
var ErrInvalidListQuery = errors.New("invalid place list query")

// ErrMalformedListCursor reports a cursor this API did not issue.
var ErrMalformedListCursor = errors.New("malformed place list cursor")

// ListPosition is where the next page of an activity list starts: after the
// entry with this time and place identifier, in list order. At is the time the
// list is ordered by.
type ListPosition struct {
	At      time.Time
	PlaceID string
}

// ListQuery is a validated request for one page of the want-to-go list.
type ListQuery struct {
	// Limit is the page size, from MinListLimit to MaxListLimit.
	Limit int
	// After is the position decoded from the previous page's cursor, or nil.
	After *ListPosition
}

// SavedPage is one page of a member's want-to-go list.
type SavedPage struct {
	Items []SavedPlace
	// NextCursor is empty on the last page.
	NextCursor string
}

// ListStore reads one account's want-to-go list.
type ListStore interface {
	// ListSavedPlaces returns at most limit of the account's entries after the
	// position, most recently saved first and then by place identifier. A nil
	// position starts at the first entry. Each record carries the facts of the
	// active release when it holds the place, with Available true. Otherwise it
	// carries the facts of the most recently published release that holds the
	// place, with Available false. It needs no active release.
	ListSavedPlaces(ctx context.Context, accountID string, after *ListPosition, limit int) ([]SavedRecord, error)
}

// PlaceLister lets a member page through their want-to-go list.
type PlaceLister struct {
	Store ListStore
	Media MediaURLs // nil leaves entries without an image
}

// List returns one page of the actor's want-to-go list. It reads one entry
// more than the page size: that entry is not returned, and its presence is
// what says another page follows.
func (l PlaceLister) List(ctx context.Context, actor Actor, query ListQuery) (SavedPage, error) {
	if !EligibleMember(actor) {
		return SavedPage{}, ErrAccessDenied
	}
	if query.Limit < MinListLimit || query.Limit > MaxListLimit {
		return SavedPage{}, ErrInvalidListQuery
	}
	if l.Store == nil {
		return SavedPage{}, errors.New("saved place list store is not configured")
	}
	records, err := l.Store.ListSavedPlaces(ctx, actor.AccountID, query.After, query.Limit+1)
	if err != nil {
		return SavedPage{}, fmt.Errorf("list saved places: %w", err)
	}
	page := SavedPage{Items: []SavedPlace{}}
	for i, record := range records {
		if i == query.Limit {
			last := records[i-1]
			page.NextCursor = EncodeListCursor(ListPosition{At: last.SavedAt, PlaceID: last.ID})
			break
		}
		page.Items = append(page.Items, savedPlace(l.Media, record))
	}
	return page, nil
}

// listCursor is what an opaque cursor carries: the ordering time and
// identifier of the last entry on the page. Because it names a position and not
// an offset, an entry added after the first page cannot shift later pages. The
// cursor is not signed: a forged position can only move its sender within
// their own entries.
type listCursor struct {
	At      string `json:"t"`
	PlaceID string `json:"p"`
}

// Activity times are stored with microsecond precision, so a cursor carries them
// that precisely. The bounds keep a forged position inside what PostgreSQL
// and the clock can represent.
var (
	earliestCursorTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	latestCursorTime   = time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC)
)

// EncodeListCursor returns the opaque cursor for a list position.
func EncodeListCursor(position ListPosition) string {
	raw, _ := json.Marshal(listCursor{
		At: position.At.UTC().Format(time.RFC3339Nano), PlaceID: position.PlaceID,
	}) // a struct of two strings always marshals
	return base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeListCursor reads a cursor from a previous page. It accepts only the
// exact form EncodeListCursor writes, so one position has one cursor.
func DecodeListCursor(raw string) (ListPosition, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return ListPosition{}, ErrMalformedListCursor
	}
	var token listCursor
	if err := json.Unmarshal(decoded, &token); err != nil {
		return ListPosition{}, ErrMalformedListCursor
	}
	at, err := time.Parse(time.RFC3339Nano, token.At)
	if err != nil || !storablePlaceID(token.PlaceID) ||
		!at.Equal(at.Truncate(time.Microsecond)) ||
		at.Before(earliestCursorTime) || at.After(latestCursorTime) {
		return ListPosition{}, ErrMalformedListCursor
	}
	// Reading JSON is lenient about key order and case, spacing, unknown keys
	// and trailing text, and a time has many spellings. Only the text the
	// encoder writes for this position is accepted.
	position := ListPosition{At: at, PlaceID: token.PlaceID}
	if EncodeListCursor(position) != raw {
		return ListPosition{}, ErrMalformedListCursor
	}
	return position, nil
}
