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

type registrationTransaction struct {
	queries *accountsql.Queries
}

func (tx registrationTransaction) FindRegistrationAccount(ctx context.Context, email string) (accounts.RegistrationAccount, error) {
	row, err := tx.queries.LockRegistrationAccount(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.RegistrationAccount{}, accounts.ErrRegistrationAccountNotFound
	}
	if err != nil {
		return accounts.RegistrationAccount{}, err
	}
	return mapRegistrationAccount(row.ID, row.Email, row.DisplayName, row.Role, row.Status, 0, row.RegistrationStartedAt), nil
}

func (tx registrationTransaction) ActivationIssuanceHistory(ctx context.Context, id string, since time.Time) (accounts.ActivationIssuanceHistory, error) {
	var accountID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return accounts.ActivationIssuanceHistory{}, err
	}
	arg := accountsql.CountRecentRegistrationIssuancesParams{
		AccountID: accountID,
		CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
	}
	count, err := tx.queries.CountRecentRegistrationIssuances(ctx, arg)
	if err != nil {
		return accounts.ActivationIssuanceHistory{}, err
	}
	history := accounts.ActivationIssuanceHistory{Count: int(count)}
	if count == 0 {
		return history, nil
	}
	earliest, err := tx.queries.FindEarliestRecentRegistrationIssuance(ctx, accountsql.FindEarliestRecentRegistrationIssuanceParams(arg))
	if err != nil {
		return accounts.ActivationIssuanceHistory{}, err
	}
	latest, err := tx.queries.FindLatestRecentRegistrationIssuance(ctx, accountsql.FindLatestRecentRegistrationIssuanceParams(arg))
	if err != nil {
		return accounts.ActivationIssuanceHistory{}, err
	}
	earliestAt, latestAt := earliest.Time, latest.Time
	history.EarliestAt, history.LatestAt = &earliestAt, &latestAt
	return history, nil
}

func (tx registrationTransaction) CreatePendingMember(ctx context.Context, account accounts.RegistrationAccount, displayName string, startedAt time.Time) (time.Time, error) {
	var id pgtype.UUID
	if err := id.Scan(account.ID); err != nil {
		return time.Time{}, err
	}
	stored, err := tx.queries.CreatePendingMember(ctx, accountsql.CreatePendingMemberParams{
		ID: id, Email: account.Email, DisplayName: displayName,
		RegistrationStartedAt: pgtype.Timestamptz{Time: startedAt, Valid: true},
	})
	if err != nil {
		return time.Time{}, err
	}
	return stored.Time.UTC(), nil
}

func (tx registrationTransaction) RestartPendingMember(ctx context.Context, id, displayName string, startedAt time.Time) (time.Time, error) {
	var accountID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return time.Time{}, err
	}
	stored, err := tx.queries.RestartPendingMember(ctx, accountsql.RestartPendingMemberParams{
		ID: accountID, DisplayName: displayName,
		RegistrationStartedAt: pgtype.Timestamptz{Time: startedAt, Valid: true},
	})
	if err != nil {
		return time.Time{}, err
	}
	return stored.Time.UTC(), nil
}

func (tx registrationTransaction) RevokeOpenActivationChallenges(ctx context.Context, id string, at time.Time) error {
	var accountID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return err
	}
	return tx.queries.RevokeOpenActivationChallenges(ctx, accountsql.RevokeOpenActivationChallengesParams{
		AccountID: accountID, RevokedAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
}

func (tx registrationTransaction) InsertActivationChallenge(ctx context.Context, challenge accounts.ActivationChallenge) error {
	var challengeID, accountID pgtype.UUID
	if err := challengeID.Scan(challenge.ID); err != nil {
		return err
	}
	if err := accountID.Scan(challenge.AccountID); err != nil {
		return err
	}
	return tx.queries.InsertActivationChallenge(ctx, accountsql.InsertActivationChallengeParams{
		ID: challengeID, AccountID: accountID, Email: challenge.Email, CodeDigest: challenge.Digest[:],
		CreatedAt: pgtype.Timestamptz{Time: challenge.CreatedAt, Valid: true},
		ExpiresAt: pgtype.Timestamptz{Time: challenge.ExpiresAt, Valid: true},
	})
}
