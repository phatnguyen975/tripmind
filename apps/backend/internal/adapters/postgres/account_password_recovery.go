package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// PasswordRecoveryRequests owns PostgreSQL transactions for recovery requests.
type PasswordRecoveryRequests struct {
	Pool *pgxpool.Pool
}

func (s PasswordRecoveryRequests) WithPasswordRecoveryRequestTransaction(ctx context.Context, run func(accounts.PasswordRecoveryRequestTransaction) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return run(passwordRecoveryRequestTransaction{queries: accountsql.New(tx)})
	})
}

type passwordRecoveryRequestTransaction struct {
	queries *accountsql.Queries
}

func (s PasswordRecoveryRequests) FindPasswordRecoveryCompletion(ctx context.Context, digest [32]byte) (accounts.PasswordRecoveryCompletionState, error) {
	row, err := accountsql.New(s.Pool).FindPasswordRecoveryCompletion(ctx, digest[:])
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.PasswordRecoveryCompletionState{}, accounts.ErrPasswordRecoveryRejected
	}
	if err != nil {
		return accounts.PasswordRecoveryCompletionState{}, err
	}
	return accounts.PasswordRecoveryCompletionState{
		Account: accounts.PasswordRecoveryAccount{
			ID: row.ID.String(), Email: row.Email, Role: row.Role, Status: row.Status, HasPassword: row.PasswordHash != nil,
		},
		CreatedAt: row.CreatedAt.Time.UTC(), ExpiresAt: row.ExpiresAt.Time.UTC(),
		ConsumedAt: nullableRecoveryTime(row.ConsumedAt), RevokedAt: nullableRecoveryTime(row.RevokedAt),
	}, nil
}

func (s PasswordRecoveryRequests) CompletePasswordRecovery(ctx context.Context, digest [32]byte, passwordHash string, at time.Time) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := accountsql.New(tx)
		challenge, err := queries.FindPasswordRecoveryCompletion(ctx, digest[:])
		if errors.Is(err, pgx.ErrNoRows) {
			return accounts.ErrPasswordRecoveryRejected
		}
		if err != nil {
			return err
		}
		account, err := queries.LockPasswordRecoveryAccountByID(ctx, challenge.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return accounts.ErrPasswordRecoveryRejected
		}
		if err != nil {
			return err
		}
		lockedChallenge, err := queries.LockPasswordRecoveryChallenge(ctx, digest[:])
		if errors.Is(err, pgx.ErrNoRows) {
			return accounts.ErrPasswordRecoveryRejected
		}
		if err != nil {
			return err
		}
		now := pgtype.Timestamptz{Time: at, Valid: true}
		recoveryAccount := accounts.PasswordRecoveryAccount{
			Role: account.Role, Status: account.Status, HasPassword: account.PasswordHash != nil,
		}
		if !recoveryAccount.CanRecoverPassword() ||
			lockedChallenge.AccountID.String() != account.ID.String() || lockedChallenge.ConsumedAt.Valid || lockedChallenge.RevokedAt.Valid ||
			lockedChallenge.CreatedAt.Time.After(at) || !lockedChallenge.ExpiresAt.Time.After(at) {
			return accounts.ErrPasswordRecoveryRejected
		}
		consumed, err := queries.ConsumePasswordRecoveryChallenge(ctx, accountsql.ConsumePasswordRecoveryChallengeParams{
			TokenDigest: digest[:], ConsumedAt: now,
		})
		if err != nil {
			return err
		}
		if consumed != 1 {
			return accounts.ErrPasswordRecoveryRejected
		}
		updated, err := queries.SetPasswordAndAdvanceAuthVersion(ctx, accountsql.SetPasswordAndAdvanceAuthVersionParams{
			ID: account.ID, PasswordHash: &passwordHash,
		})
		if err != nil {
			return err
		}
		if updated != 1 {
			return accounts.ErrPasswordRecoveryRejected
		}
		if _, err := queries.RevokeOtherPasswordRecoveryChallenges(ctx, accountsql.RevokeOtherPasswordRecoveryChallengesParams{
			AccountID: account.ID, TokenDigest: digest[:], RevokedAt: now,
		}); err != nil {
			return err
		}
		_, err = queries.RevokeAllAccountRefreshGrants(ctx, accountsql.RevokeAllAccountRefreshGrantsParams{AccountID: account.ID, RevokedAt: now})
		return err
	})
}

func nullableRecoveryTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	at := value.Time.UTC()
	return &at
}

func (tx passwordRecoveryRequestTransaction) FindPasswordRecoveryAccount(ctx context.Context, email string) (accounts.PasswordRecoveryAccount, error) {
	row, err := tx.queries.LockPasswordRecoveryAccount(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.PasswordRecoveryAccount{}, accounts.ErrPasswordRecoveryAccountNotFound
	}
	if err != nil {
		return accounts.PasswordRecoveryAccount{}, err
	}
	return accounts.PasswordRecoveryAccount{
		ID: row.ID.String(), Email: row.Email, Role: row.Role, Status: row.Status, HasPassword: row.PasswordHash != nil,
	}, nil
}

func (tx passwordRecoveryRequestTransaction) ReplacePasswordRecoveryChallenge(ctx context.Context, challenge accounts.PasswordRecoveryChallenge) error {
	var accountID pgtype.UUID
	if err := accountID.Scan(challenge.AccountID); err != nil {
		return err
	}
	now := pgtype.Timestamptz{Time: challenge.CreatedAt, Valid: true}
	if _, err := tx.queries.RevokeOpenPasswordRecoveryChallenges(ctx, accountsql.RevokeOpenPasswordRecoveryChallengesParams{
		AccountID: accountID,
		RevokedAt: now,
	}); err != nil {
		return err
	}
	return tx.queries.InsertPasswordRecoveryChallenge(ctx, accountsql.InsertPasswordRecoveryChallengeParams{
		TokenDigest: challenge.TokenDigest[:],
		AccountID:   accountID,
		CreatedAt:   now,
		ExpiresAt:   pgtype.Timestamptz{Time: challenge.ExpiresAt, Valid: true},
	})
}
