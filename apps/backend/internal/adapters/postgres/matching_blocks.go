package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/matchingsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

// BlockMember idempotently records a directed block from actor to targetID.
func (m Matching) BlockMember(ctx context.Context, actor matching.Actor, targetID string, now time.Time) (matching.BlockResult, error) {
	actorUUID, err := parseUUID(actor.AccountID)
	if err != nil {
		return matching.BlockResult{}, matching.ErrAccessDenied
	}
	targetUUID, err := parseUUID(targetID)
	if err != nil {
		return matching.BlockResult{}, matching.ErrInvalidInput
	}

	var result matching.BlockResult
	err = pgx.BeginFunc(ctx, m.Pool, func(tx pgx.Tx) error {
		q := matchingsql.New(tx)
		ids := []pgtype.UUID{actorUUID, targetUUID}
		slices.SortFunc(ids, func(a, b pgtype.UUID) int {
			return stringCompareUUID(a, b)
		})
		locked, err := q.LockMatchingAccounts(ctx, ids)
		if err != nil {
			return fmt.Errorf("lock matching accounts: %w", err)
		}
		var actorRec, targetRec *matchingsql.LockMatchingAccountsRow
		for i := range locked {
			switch locked[i].ID {
			case actorUUID:
				actorRec = &locked[i]
			case targetUUID:
				targetRec = &locked[i]
			}
		}
		if actorRec == nil || actorRec.Role != "member" || actorRec.Status != "active" {
			return matching.ErrAccessDenied
		}
		if !actorRec.MatchingOptedInAt.Valid {
			return matching.ErrConsentRequired
		}
		if targetRec == nil || targetRec.Role != "member" {
			return matching.ErrMemberNotFound
		}

		inserted, err := q.InsertMemberBlock(ctx, matchingsql.InsertMemberBlockParams{
			BlockerID: actorUUID,
			BlockedID: targetUUID,
			BlockedAt: pgtype.Timestamptz{Time: now.UTC(), Valid: true},
		})
		created := true
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("insert member block: %w", err)
			}
			created = false
		}
		_ = inserted

		row, err := q.ReadMemberBlock(ctx, matchingsql.ReadMemberBlockParams{
			BlockerID: actorUUID,
			BlockedID: targetUUID,
		})
		if err != nil {
			return fmt.Errorf("read member block: %w", err)
		}
		result = matching.BlockResult{
			Member: matching.BlockedMember{
				MemberID:    formatUUID(row.BlockedID),
				DisplayName: row.DisplayName,
				AvatarURL:   row.AvatarUrl,
				BlockedAt:   row.BlockedAt.Time.UTC(),
			},
			Created: created,
		}
		return nil
	})
	if err != nil {
		return matching.BlockResult{}, err
	}
	return result, nil
}

// UnblockMember idempotently removes the actor's outgoing block on targetID.
func (m Matching) UnblockMember(ctx context.Context, actor matching.Actor, targetID string) error {
	actorUUID, err := parseUUID(actor.AccountID)
	if err != nil {
		return matching.ErrAccessDenied
	}
	targetUUID, err := parseUUID(targetID)
	if err != nil {
		return matching.ErrInvalidInput
	}

	return pgx.BeginFunc(ctx, m.Pool, func(tx pgx.Tx) error {
		q := matchingsql.New(tx)
		rec, err := q.ReadMemberConsent(ctx, actorUUID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return matching.ErrAccessDenied
			}
			return fmt.Errorf("read actor consent: %w", err)
		}
		if rec.Role != "member" || rec.Status != "active" {
			return matching.ErrAccessDenied
		}
		if !rec.MatchingOptedInAt.Valid {
			return matching.ErrConsentRequired
		}
		if err := q.DeleteMemberBlock(ctx, matchingsql.DeleteMemberBlockParams{
			BlockerID: actorUUID,
			BlockedID: targetUUID,
		}); err != nil {
			return fmt.Errorf("delete member block: %w", err)
		}
		return nil
	})
}

// ListBlocks returns one page of the actor's outgoing blocks ordered newest first.
func (m Matching) ListBlocks(ctx context.Context, actor matching.Actor, filter matching.ListBlocksFilter) (matching.BlockedMemberPage, error) {
	actorUUID, err := parseUUID(actor.AccountID)
	if err != nil {
		return matching.BlockedMemberPage{}, matching.ErrAccessDenied
	}
	q := matchingsql.New(m.Pool)
	rec, err := q.ReadMemberConsent(ctx, actorUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return matching.BlockedMemberPage{}, matching.ErrAccessDenied
		}
		return matching.BlockedMemberPage{}, fmt.Errorf("read actor consent: %w", err)
	}
	if rec.Role != "member" || rec.Status != "active" {
		return matching.BlockedMemberPage{}, matching.ErrAccessDenied
	}
	if !rec.MatchingOptedInAt.Valid {
		return matching.BlockedMemberPage{}, matching.ErrConsentRequired
	}

	var cursorAt pgtype.Timestamptz
	var cursorID pgtype.UUID
	if filter.After != nil {
		cursorAt = pgtype.Timestamptz{Time: filter.After.Timestamp.UTC(), Valid: true}
		parsedID, err := parseUUID(filter.After.ID)
		if err != nil {
			return matching.BlockedMemberPage{}, matching.ErrInvalidQuery
		}
		cursorID = parsedID
	}

	rows, err := q.ListMemberBlocks(ctx, matchingsql.ListMemberBlocksParams{
		BlockerID:       actorUUID,
		CursorBlockedAt: cursorAt,
		CursorBlockedID: cursorID,
		PageLimit:       int32(filter.Limit),
	})
	if err != nil {
		return matching.BlockedMemberPage{}, fmt.Errorf("list member blocks: %w", err)
	}
	items := make([]matching.BlockedMember, 0, len(rows))
	for _, r := range rows {
		items = append(items, matching.BlockedMember{
			MemberID:    formatUUID(r.BlockedID),
			DisplayName: r.DisplayName,
			AvatarURL:   r.AvatarUrl,
			BlockedAt:   r.BlockedAt.Time.UTC(),
		})
	}
	return matching.BlockedMemberPage{Items: items}, nil
}

func formatUUID(u pgtype.UUID) string {
	return uuid.UUID(u.Bytes).String()
}

func stringCompareUUID(a, b pgtype.UUID) int {
	sa, sb := formatUUID(a), formatUUID(b)
	if sa < sb {
		return -1
	}
	if sa > sb {
		return 1
	}
	return 0
}
