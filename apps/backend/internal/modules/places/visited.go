package places

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// MyRating is the member's current rating of a place.
type MyRating struct {
	Stars   int
	RatedAt time.Time
}

// VisitedPlace is one place a member has checked in at, with all of their
// visits to it combined. Facts come from the active release, or from the most
// recently published release that contains the place when Available is false.
type VisitedPlace struct {
	ID              string
	NameVI          string
	NameEN          *string
	Location        Location
	VisitCount      int
	LastCheckedInAt time.Time
	Rating          *MyRating // nil when the member has not rated the place
	Available       bool      // the place is in the active release
}

// VisitedPage is one page of a member's visited places.
type VisitedPage struct {
	Items []VisitedPlace
	// NextCursor is empty on the last page.
	NextCursor string
}

// VisitedStore reads one account's visited places.
type VisitedStore interface {
	// ListVisitedPlaces returns at most limit of the account's visited places
	// after the position, latest visit first and then by place identifier. A nil
	// position starts at the first entry. Each entry carries the facts of the
	// active release when it holds the place, with Available true. Otherwise it
	// carries the facts of the most recently published release that holds the
	// place, with Available false. It needs no active release.
	ListVisitedPlaces(ctx context.Context, accountID string, after *ListPosition, limit int) ([]VisitedPlace, error)
}

// VisitedLister lets a member page through the places they have visited.
type VisitedLister struct {
	Store VisitedStore
}

// List returns one page of the actor's visited places. Like the want-to-go list
// it reads one entry more than the page size to learn whether a page follows,
// and it uses the same cursor form.
func (l VisitedLister) List(ctx context.Context, actor Actor, query ListQuery) (VisitedPage, error) {
	if !EligibleMember(actor) {
		return VisitedPage{}, ErrAccessDenied
	}
	if query.Limit < MinListLimit || query.Limit > MaxListLimit {
		return VisitedPage{}, ErrInvalidListQuery
	}
	if l.Store == nil {
		return VisitedPage{}, errors.New("visited place store is not configured")
	}
	entries, err := l.Store.ListVisitedPlaces(ctx, actor.AccountID, query.After, query.Limit+1)
	if err != nil {
		return VisitedPage{}, fmt.Errorf("list visited places: %w", err)
	}
	page := VisitedPage{Items: []VisitedPlace{}}
	if len(entries) > query.Limit {
		entries = entries[:query.Limit]
		last := entries[len(entries)-1]
		page.NextCursor = EncodeListCursor(ListPosition{At: last.LastCheckedInAt, PlaceID: last.ID})
	}
	page.Items = append(page.Items, entries...)
	return page, nil
}
