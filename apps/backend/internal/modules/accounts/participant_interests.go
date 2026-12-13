package accounts

import (
	"context"
	"errors"
	"fmt"
)

// ParticipantInterestsStore reads the saved tags of several accounts at once.
type ParticipantInterestsStore interface {
	// ListMemberInterestsByAccounts returns the tags of each requested account
	// that is an active member, keyed by lowercase account ID. Other accounts
	// are absent.
	ListMemberInterestsByAccounts(ctx context.Context, accountIDs []string) (map[string][]string, error)
}

// ParticipantInterests supplies the interest tags of requested run participants
// to Itinerary Planning in process. It is not exposed over HTTP; the caller owns
// run authorization.
type ParticipantInterests struct {
	Store ParticipantInterestsStore
}

// Read returns the tags of each requested account that is an active member,
// never nil for those it returns, from one store read.
func (p ParticipantInterests) Read(ctx context.Context, accountIDs []string) (map[string][]string, error) {
	if p.Store == nil {
		return nil, errors.New("participant interest store is not configured")
	}
	if len(accountIDs) == 0 {
		return map[string][]string{}, nil
	}
	interests, err := p.Store.ListMemberInterestsByAccounts(ctx, accountIDs)
	if err != nil {
		return nil, fmt.Errorf("list participant interests: %w", err)
	}
	for account, tags := range interests {
		if tags == nil {
			interests[account] = []string{}
		}
	}
	return interests, nil
}
