package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
)

const maxPasswordRecoveryCleanupBatchSize = 1000

// PasswordRecoveryChallengeCleaner purges expired recovery proofs from PostgreSQL.
type PasswordRecoveryChallengeCleaner struct {
	Pool *pgxpool.Pool
}

// PurgeExpiredPasswordRecoveryChallenges deletes at most batchSize expired
// challenges for one account, locking the account before its challenge rows.
func (s PasswordRecoveryChallengeCleaner) PurgeExpiredPasswordRecoveryChallenges(ctx context.Context, cutoff time.Time, batchSize int) (int, error) {
	if batchSize <= 0 || batchSize > maxPasswordRecoveryCleanupBatchSize {
		return 0, errors.New("password recovery cleanup batch size is outside the allowed range")
	}
	var deleted int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := accountsql.New(tx)
		accountID, err := queries.LockExpiredPasswordRecoveryAccount(ctx, pgtype.Timestamptz{
			Time: cutoff.UTC(), Valid: true,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		deleted, err = queries.DeleteExpiredPasswordRecoveryChallengesForAccount(ctx, accountsql.DeleteExpiredPasswordRecoveryChallengesForAccountParams{
			AccountID: accountID,
			ExpiresAt: pgtype.Timestamptz{Time: cutoff.UTC(), Valid: true},
			Limit:     int32(batchSize),
		})
		return err
	})
	if err != nil {
		return 0, err
	}
	return int(deleted), nil
}
