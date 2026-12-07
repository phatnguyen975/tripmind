package places

import (
	"context"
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
	// from the active release, with Available true.
	SaveInActiveRelease(ctx context.Context, accountID, placeID string, savedAt time.Time) (record SavedRecord, created bool, err error)
}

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
// order: access, an active release, then the place in that release.
func (s PlaceSaver) Save(ctx context.Context, actor Actor, placeID string) (SaveResult, error) {
	if !EligibleMember(actor) {
		return SaveResult{}, ErrAccessDenied
	}
	if s.Store == nil {
		return SaveResult{}, errors.New("place save store is not configured")
	}
	if !storablePlaceID(placeID) {
		// No place can have this identifier, but an unavailable catalog still
		// outranks a missing place.
		if _, err := ResolveActiveRelease(ctx, s.Store); err != nil {
			return SaveResult{}, err
		}
		return SaveResult{}, ErrPlaceNotFound
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	// PostgreSQL keeps microseconds; offer the store exactly what it keeps.
	record, created, err := s.Store.SaveInActiveRelease(ctx, actor.AccountID, placeID, now().UTC().Truncate(time.Microsecond))
	if err != nil {
		if errors.Is(err, ErrAccessDenied) || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrPlaceNotFound) {
			return SaveResult{}, err
		}
		return SaveResult{}, fmt.Errorf("save place %q: %w", placeID, err)
	}
	record.Available = true
	return SaveResult{Place: savedPlace(s.Media, record), Created: created}, nil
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
