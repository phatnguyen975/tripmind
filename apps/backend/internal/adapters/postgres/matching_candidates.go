package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/matchingsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

// ReadRequester returns the account's current matching eligibility attributes.
func (m Matching) ReadRequester(ctx context.Context, accountID string) (matching.Requester, error) {
	id, err := parseUUID(accountID)
	if err != nil {
		return matching.Requester{}, matching.ErrAccessDenied
	}
	row, err := matchingsql.New(m.Pool).ReadMatchingRequester(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return matching.Requester{}, matching.ErrAccessDenied
		}
		return matching.Requester{}, fmt.Errorf("read matching requester: %w", err)
	}
	return matching.Requester{
		Role:         row.Role,
		Status:       row.Status,
		OptedInAt:    timestamptzPtr(row.MatchingOptedInAt),
		InterestTags: row.InterestTags,
	}, nil
}

// ListEligibleCandidates returns Eligible Candidates ordered by most recent opt-in.
func (m Matching) ListEligibleCandidates(ctx context.Context, requesterID string, filter matching.CandidateFilter) ([]matching.Candidate, error) {
	id, err := parseUUID(requesterID)
	if err != nil {
		return nil, matching.ErrAccessDenied
	}
	params := matchingsql.ListEligibleCandidatesParams{
		RequesterID: id,
		PageLimit:   int32(filter.Limit),
	}
	if filter.After != nil {
		params.CursorOptedInAt = pgtype.Timestamptz{Time: filter.After.Timestamp.UTC(), Valid: true}
		if params.CursorID, err = parseUUID(filter.After.ID); err != nil {
			return nil, matching.ErrInvalidQuery
		}
	}
	rows, err := matchingsql.New(m.Pool).ListEligibleCandidates(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list eligible candidates: %w", err)
	}
	candidates := make([]matching.Candidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, matching.Candidate{
			MemberID:     formatUUID(row.ID),
			DisplayName:  row.DisplayName,
			AvatarURL:    row.AvatarUrl,
			Email:        row.Email,
			InterestTags: row.InterestTags,
			OptedInAt:    row.MatchingOptedInAt.Time.UTC(),
		})
	}
	return candidates, nil
}

// RecheckEligibleCandidates returns which of the candidates are still eligible.
func (m Matching) RecheckEligibleCandidates(ctx context.Context, requesterID string, candidateIDs []string) ([]string, error) {
	id, err := parseUUID(requesterID)
	if err != nil {
		return nil, matching.ErrAccessDenied
	}
	ids := make([]pgtype.UUID, len(candidateIDs))
	for i, candidateID := range candidateIDs {
		if ids[i], err = parseUUID(candidateID); err != nil {
			return nil, fmt.Errorf("parse candidate identifier: %w", err)
		}
	}
	rows, err := matchingsql.New(m.Pool).RecheckEligibleCandidates(ctx, matchingsql.RecheckEligibleCandidatesParams{
		CandidateIds: ids,
		RequesterID:  id,
	})
	if err != nil {
		return nil, fmt.Errorf("recheck eligible candidates: %w", err)
	}
	eligible := make([]string, len(rows))
	for i, row := range rows {
		eligible[i] = formatUUID(row)
	}
	return eligible, nil
}
