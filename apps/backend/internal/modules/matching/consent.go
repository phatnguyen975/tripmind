package matching

import (
	"context"
	"fmt"
)

// ConsentStore persists and reads companion matching consent for member accounts.
type ConsentStore interface {
	ReadConsent(ctx context.Context, accountID string) (AccountConsentRecord, error)
	OptIn(ctx context.Context, accountID string) (ConsentState, error)
	OptOut(ctx context.Context, accountID string) (ConsentState, error)
}

// ConsentService manages companion matching consent transitions.
type ConsentService struct {
	Store ConsentStore
}

// Get returns the active member's current matching consent state.
func (s ConsentService) Get(ctx context.Context, actor Actor) (ConsentState, error) {
	if !actor.IsActiveMember() {
		return ConsentState{}, ErrAccessDenied
	}
	rec, err := s.Store.ReadConsent(ctx, actor.AccountID)
	if err != nil {
		return ConsentState{}, fmt.Errorf("read matching consent: %w", err)
	}
	if rec.Role != "member" || rec.Status != "active" {
		return ConsentState{}, ErrAccessDenied
	}
	return ConsentState{
		OptedIn:      rec.OptedInAt != nil,
		OptedInAt:    rec.OptedInAt,
		HasInterests: rec.HasInterests,
	}, nil
}

// OptIn records companion matching consent for an active member with at least one interest tag.
func (s ConsentService) OptIn(ctx context.Context, actor Actor) (ConsentState, error) {
	if !actor.IsActiveMember() {
		return ConsentState{}, ErrAccessDenied
	}
	state, err := s.Store.OptIn(ctx, actor.AccountID)
	if err != nil {
		return ConsentState{}, err
	}
	return state, nil
}

// OptOut clears companion matching consent for an active member while retaining blocks and reports.
func (s ConsentService) OptOut(ctx context.Context, actor Actor) (ConsentState, error) {
	if !actor.IsActiveMember() {
		return ConsentState{}, ErrAccessDenied
	}
	state, err := s.Store.OptOut(ctx, actor.AccountID)
	if err != nil {
		return ConsentState{}, err
	}
	return state, nil
}
