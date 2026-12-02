package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func (s AccountRegistrations) WithRegistrationResendTransaction(ctx context.Context, run func(accounts.RegistrationResendTransaction) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return run(registrationResendTransaction{registrationTransaction: registrationTransaction{queries: accountsql.New(tx)}})
	})
}

type registrationResendTransaction struct{ registrationTransaction }

func (tx registrationResendTransaction) LockPendingRegistration(ctx context.Context, id string) (accounts.RegistrationAccount, error) {
	var accountID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return accounts.RegistrationAccount{}, err
	}
	row, err := tx.queries.LockPendingRegistration(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.RegistrationAccount{}, accounts.ErrInvalidRegistrationReference
	}
	if err != nil {
		return accounts.RegistrationAccount{}, err
	}
	return mapRegistrationAccount(row.ID, row.Email, row.DisplayName, row.Role, row.Status, row.AuthVersion, row.RegistrationStartedAt), nil
}

func (tx registrationResendTransaction) ReplaceActivationChallenge(ctx context.Context, id string, challenge accounts.ActivationChallenge) error {
	var accountID, challengeID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return err
	}
	if err := challengeID.Scan(challenge.ID); err != nil {
		return err
	}
	if err := tx.queries.RevokeCurrentActivationChallenge(ctx, accountsql.RevokeCurrentActivationChallengeParams{
		AccountID: accountID, RevokedAt: pgtype.Timestamptz{Time: challenge.CreatedAt, Valid: true},
	}); err != nil {
		return err
	}
	return tx.queries.InsertActivationChallenge(ctx, accountsql.InsertActivationChallengeParams{
		ID: challengeID, AccountID: accountID, Email: challenge.Email, CodeDigest: challenge.Digest[:],
		CreatedAt: pgtype.Timestamptz{Time: challenge.CreatedAt, Valid: true},
		ExpiresAt: pgtype.Timestamptz{Time: challenge.ExpiresAt, Valid: true},
	})
}
