package places

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Visit is a member's check-in at a place on one Ho Chi Minh City day.
type Visit struct {
	CheckedInAt time.Time
	LocalDate   string // calendar day in Ho Chi Minh City, YYYY-MM-DD
	VisitCount  int    // the member's check-ins at the place, this one included
}

// CheckInStore records visits.
type CheckInStore interface {
	ReleaseStore
	// CheckInActiveRelease records a visit at the time in one transaction that
	// also checks, in this order, that the account is still an active member
	// (ErrAccessDenied), that a release is active (ErrUnavailable) and that the
	// release contains the place (ErrPlaceNotFound). It returns the stored
	// visit, with the count of the account's visits to the place, and whether
	// this call added it. It never changes the want-to-go list.
	CheckInActiveRelease(ctx context.Context, accountID, placeID string, at time.Time) (visit Visit, newVisit bool, err error)
}

// CheckInResult is the outcome of a check-in.
type CheckInResult struct {
	Visit    Visit
	NewVisit bool
}

// CheckInRecorder lets a member check in at a place of the active release.
type CheckInRecorder struct {
	Store CheckInStore
	Now   func() time.Time
}

// CheckIn records the actor's visit to the place at the server's time. The
// checks run in the contract's order: access, an active release, then the place
// in that release.
func (r CheckInRecorder) CheckIn(ctx context.Context, actor Actor, placeID string) (CheckInResult, error) {
	if !EligibleMember(actor) {
		return CheckInResult{}, ErrAccessDenied
	}
	if r.Store == nil {
		return CheckInResult{}, errors.New("check-in store is not configured")
	}
	if !storablePlaceID(placeID) {
		return CheckInResult{}, unstorablePlace(ctx, r.Store)
	}
	visit, newVisit, err := r.Store.CheckInActiveRelease(ctx, actor.AccountID, placeID, serverTime(r.Now))
	if err != nil {
		if refusedWrite(err) {
			return CheckInResult{}, err
		}
		return CheckInResult{}, fmt.Errorf("check in at place %q: %w", placeID, err)
	}
	return CheckInResult{Visit: visit, NewVisit: newVisit}, nil
}
