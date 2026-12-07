package places

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// PlaceActivity is the member's own activity summary for one published place.
type PlaceActivity struct {
	PlaceID         string
	Available       bool
	SavedAt         *time.Time
	VisitCount      int
	LastCheckedInAt *time.Time
	CheckedInToday  bool
	MyRating        *MyRating
	CanRate         bool
}

// ActivityReadStore reads one account's activity for a single place.
type ActivityReadStore interface {
	// ReadPlaceActivity returns the account's saved state, visit summary,
	// today's check-in flag evaluated in Asia/Ho_Chi_Minh at now, and current
	// rating for any place published in at least one release. It returns
	// ErrPlaceNotFound when no release has ever published the place.
	ReadPlaceActivity(ctx context.Context, accountID, placeID string, now time.Time) (PlaceActivity, error)
}

// PlaceActivityReader reads a member's own activity for a place.
type PlaceActivityReader struct {
	Store ActivityReadStore
	Now   func() time.Time
}

// Read returns the actor's activity for any place published in at least one
// release. It does not require an active release.
func (r PlaceActivityReader) Read(ctx context.Context, actor Actor, placeID string) (PlaceActivity, error) {
	if !EligibleMember(actor) {
		return PlaceActivity{}, ErrAccessDenied
	}
	if r.Store == nil {
		return PlaceActivity{}, errors.New("place activity read store is not configured")
	}
	if !storablePlaceID(placeID) {
		return PlaceActivity{}, ErrPlaceNotFound
	}
	activity, err := r.Store.ReadPlaceActivity(ctx, actor.AccountID, placeID, serverTime(r.Now))
	if err != nil {
		if errors.Is(err, ErrAccessDenied) || errors.Is(err, ErrPlaceNotFound) {
			return PlaceActivity{}, err
		}
		return PlaceActivity{}, fmt.Errorf("read place activity %q: %w", placeID, err)
	}
	activity.CanRate = activity.Available && activity.VisitCount > 0
	return activity, nil
}
