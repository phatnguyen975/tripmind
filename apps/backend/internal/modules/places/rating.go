package places

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	// MinRatingStars and MaxRatingStars bound a place rating's whole stars.
	MinRatingStars = 1
	MaxRatingStars = 5
)

// ErrCheckInRequired reports that the member has not checked in at the place
// yet and therefore cannot rate it.
var ErrCheckInRequired = errors.New("check-in required before rating")

// ErrInvalidRating reports that a rating's star value is outside 1..5.
var ErrInvalidRating = errors.New("invalid rating stars")

// RateInput carries a decoded rating request. InputError holds any HTTP-layer
// field validation failure so it can be returned only after active-release
// and active-place checks succeed.
type RateInput struct {
	Stars      int
	InputError error
}

// RateStore persists a member's rating for a place.
type RateStore interface {
	ReleaseStore
	// CheckActivePlace verifies in one transaction that the account is still an
	// active member (ErrAccessDenied), a release is active (ErrUnavailable),
	// and the release contains the place (ErrPlaceNotFound).
	CheckActivePlace(ctx context.Context, accountID, placeID string) error
	// RateInActiveRelease upserts the member's rating in one transaction that
	// checks, in order: active member (ErrAccessDenied), active release
	// (ErrUnavailable), place in active release (ErrPlaceNotFound), and at
	// least one check-in by the member at the place (ErrCheckInRequired).
	RateInActiveRelease(ctx context.Context, accountID, placeID string, stars int, ratedAt time.Time) (MyRating, error)
}

// PlaceRater lets a member rate a place they have checked in at.
type PlaceRater struct {
	Store RateStore
	Now   func() time.Time
}

// Rate sets or replaces the actor's 1..5 star rating for the place. Checks run
// in the contract order: access, active release, active place, valid stars /
// request fields, then a prior check-in at the place.
func (r PlaceRater) Rate(ctx context.Context, actor Actor, placeID string, input RateInput) (MyRating, error) {
	if !EligibleMember(actor) {
		return MyRating{}, ErrAccessDenied
	}
	if r.Store == nil {
		return MyRating{}, errors.New("place rate store is not configured")
	}
	if !storablePlaceID(placeID) {
		return MyRating{}, unstorablePlace(ctx, r.Store)
	}
	if input.InputError != nil || input.Stars < MinRatingStars || input.Stars > MaxRatingStars {
		if err := r.Store.CheckActivePlace(ctx, actor.AccountID, placeID); err != nil {
			if refusedWrite(err) {
				return MyRating{}, err
			}
			return MyRating{}, fmt.Errorf("check active place %q: %w", placeID, err)
		}
		if input.InputError != nil {
			return MyRating{}, input.InputError
		}
		return MyRating{}, ErrInvalidRating
	}
	rating, err := r.Store.RateInActiveRelease(ctx, actor.AccountID, placeID, input.Stars, serverTime(r.Now))
	if err != nil {
		if refusedWrite(err) || errors.Is(err, ErrCheckInRequired) {
			return MyRating{}, err
		}
		return MyRating{}, fmt.Errorf("rate place %q: %w", placeID, err)
	}
	return rating, nil
}
