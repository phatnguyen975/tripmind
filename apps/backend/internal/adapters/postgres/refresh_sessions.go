package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func (s AccountSessions) RotateRefresh(ctx context.Context, presented, successor [32]byte, now time.Time) (accounts.SessionAccount, int64, time.Time, error) {
	var account accounts.SessionAccount
	var version int64
	var expiry time.Time
	err := s.withRefresh(ctx, presented, func(q *accountsql.Queries, row accountsql.LockSessionAccountRow, state accountsql.FindRefreshStateRow) error {
		if state.RevokedAt.Valid || !now.Before(state.FamilyExpiresAt.Time) {
			return nil
		}
		stamp := pgtype.Timestamptz{Time: now, Valid: true}
		if state.ConsumedAt.Valid {
			// Commit replay revocation before returning the generic denial.
			return q.RevokeRefreshGrant(ctx, accountsql.RevokeRefreshGrantParams{ID: state.GrantID, RevokedAt: stamp})
		}
		if row.Status != accounts.StatusActive || !now.Before(state.TokenExpiresAt.Time) {
			return nil
		}
		if err := q.ConsumeRefreshToken(ctx, accountsql.ConsumeRefreshTokenParams{TokenDigest: presented[:], ConsumedAt: stamp}); err != nil {
			return err
		}
		if err := q.InsertRefreshToken(ctx, accountsql.InsertRefreshTokenParams{
			TokenDigest: successor[:], GrantID: state.GrantID, ExpiresAt: state.FamilyExpiresAt,
		}); err != nil {
			return err
		}
		account = accounts.SessionAccount{ID: row.ID.String(), Role: row.Role, DisplayName: row.DisplayName, Email: row.Email, AvatarURL: row.AvatarUrl}
		version, expiry = row.AuthVersion, state.FamilyExpiresAt.Time
		return nil
	})
	if err != nil {
		return accounts.SessionAccount{}, 0, time.Time{}, err
	}
	if account.ID == "" {
		return accounts.SessionAccount{}, 0, time.Time{}, accounts.ErrRenewalRejected
	}
	return account, version, expiry, nil
}

func (s AccountSessions) RevokeRefresh(ctx context.Context, presented [32]byte, now time.Time) error {
	return s.withRefresh(ctx, presented, func(q *accountsql.Queries, _ accountsql.LockSessionAccountRow, state accountsql.FindRefreshStateRow) error {
		if state.RevokedAt.Valid || !now.Before(state.FamilyExpiresAt.Time) || !now.Before(state.TokenExpiresAt.Time) {
			return nil
		}
		return q.RevokeRefreshGrant(ctx, accountsql.RevokeRefreshGrantParams{
			ID: state.GrantID, RevokedAt: pgtype.Timestamptz{Time: now, Valid: true},
		})
	})
}

func (s AccountSessions) withRefresh(ctx context.Context, presented [32]byte, apply func(*accountsql.Queries, accountsql.LockSessionAccountRow, accountsql.FindRefreshStateRow) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := accountsql.New(tx)
		owner, err := q.FindRefreshOwner(ctx, presented[:])
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// Serialize all changes to the account and its grants, then reread the token.
		account, err := q.LockSessionAccount(ctx, owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		state, err := q.FindRefreshState(ctx, presented[:])
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return apply(q, account, state)
	})
}
