package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/matchingsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

// Matching implements companion matching persistence ports on PostgreSQL.
type Matching struct {
	Pool *pgxpool.Pool
}

// ReadConsent returns the account's current role, status, opt-in timestamp, and interest readiness.
func (m Matching) ReadConsent(ctx context.Context, accountID string) (matching.AccountConsentRecord, error) {
	id, err := parseUUID(accountID)
	if err != nil {
		return matching.AccountConsentRecord{}, matching.ErrAccessDenied
	}
	row, err := matchingsql.New(m.Pool).ReadMemberConsent(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return matching.AccountConsentRecord{}, matching.ErrAccessDenied
		}
		return matching.AccountConsentRecord{}, fmt.Errorf("read member consent: %w", err)
	}
	return matching.AccountConsentRecord{
		Role:         row.Role,
		Status:       row.Status,
		OptedInAt:    timestamptzPtr(row.MatchingOptedInAt),
		HasInterests: row.HasInterests,
	}, nil
}

// OptIn idempotently sets matching_opted_in_at for an active member with at least one interest tag.
func (m Matching) OptIn(ctx context.Context, accountID string) (matching.ConsentState, error) {
	id, err := parseUUID(accountID)
	if err != nil {
		return matching.ConsentState{}, matching.ErrAccessDenied
	}
	var state matching.ConsentState
	err = pgx.BeginFunc(ctx, m.Pool, func(tx pgx.Tx) error {
		q := matchingsql.New(tx)
		current, err := q.ReadMemberConsentForUpdate(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return matching.ErrAccessDenied
			}
			return fmt.Errorf("lock member consent: %w", err)
		}
		if current.Role != "member" || current.Status != "active" {
			return matching.ErrAccessDenied
		}
		if !current.MatchingOptedInAt.Valid && !current.HasInterests {
			return matching.ErrInterestsRequired
		}
		updated, err := q.SetMemberMatchingOptedIn(ctx, id)
		if err != nil {
			return fmt.Errorf("set member matching opted in: %w", err)
		}
		state = matching.ConsentState{
			OptedIn:      updated.MatchingOptedInAt.Valid,
			OptedInAt:    timestamptzPtr(updated.MatchingOptedInAt),
			HasInterests: updated.HasInterests,
		}
		return nil
	})
	if err != nil {
		return matching.ConsentState{}, err
	}
	return state, nil
}

// OptOut idempotently clears matching_opted_in_at for an active member.
func (m Matching) OptOut(ctx context.Context, accountID string) (matching.ConsentState, error) {
	id, err := parseUUID(accountID)
	if err != nil {
		return matching.ConsentState{}, matching.ErrAccessDenied
	}
	var state matching.ConsentState
	err = pgx.BeginFunc(ctx, m.Pool, func(tx pgx.Tx) error {
		q := matchingsql.New(tx)
		current, err := q.ReadMemberConsentForUpdate(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return matching.ErrAccessDenied
			}
			return fmt.Errorf("lock member consent: %w", err)
		}
		if current.Role != "member" || current.Status != "active" {
			return matching.ErrAccessDenied
		}
		updated, err := q.ClearMemberMatchingOptedIn(ctx, id)
		if err != nil {
			return fmt.Errorf("clear member matching opted in: %w", err)
		}
		state = matching.ConsentState{
			OptedIn:      updated.MatchingOptedInAt.Valid,
			OptedInAt:    timestamptzPtr(updated.MatchingOptedInAt),
			HasInterests: updated.HasInterests,
		}
		return nil
	})
	if err != nil {
		return matching.ConsentState{}, err
	}
	return state, nil
}
