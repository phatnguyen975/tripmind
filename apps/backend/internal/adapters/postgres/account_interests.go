package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// AccountInterests persists private interest tags for eligible member accounts.
type AccountInterests struct {
	Pool *pgxpool.Pool
}

// FindMemberInterests returns the saved tags for an active member.
func (s AccountInterests) FindMemberInterests(ctx context.Context, accountID string) ([]string, error) {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return nil, err
	}
	tags, err := accountsql.New(s.Pool).FindMemberInterests(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, accounts.ErrAccessDenied
	}
	return tags, err
}

// ReplaceMemberInterests atomically replaces and returns the complete saved list.
func (s AccountInterests) ReplaceMemberInterests(ctx context.Context, accountID string, tags []string) ([]string, error) {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return nil, err
	}
	saved, err := accountsql.New(s.Pool).ReplaceMemberInterests(ctx, accountsql.ReplaceMemberInterestsParams{
		ID: id, InterestTags: tags,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, accounts.ErrAccessDenied
	}
	return saved, err
}
