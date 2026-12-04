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

func (s AccountRegistrations) WithRegistrationVerificationTransaction(ctx context.Context, run func(accounts.RegistrationVerificationTransaction) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return run(registrationVerificationTransaction{queries: accountsql.New(tx)})
	})
}

type registrationVerificationTransaction struct{ queries *accountsql.Queries }

func (tx registrationVerificationTransaction) LockPendingRegistration(ctx context.Context, id string) (accounts.RegistrationAccount, error) {
	var accountID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return accounts.RegistrationAccount{}, accounts.ErrInvalidRegistrationReference
	}
	row, err := tx.queries.LockPendingRegistration(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.RegistrationAccount{}, accounts.ErrRegistrationAccountNotFound
	}
	if err != nil {
		return accounts.RegistrationAccount{}, err
	}
	return mapRegistrationAccount(row.ID, row.Email, row.DisplayName, row.Role, row.Status, row.AuthVersion, row.RegistrationStartedAt), nil
}

func (tx registrationVerificationTransaction) LockCurrentActivationChallenge(ctx context.Context, id string) (accounts.ActivationChallenge, error) {
	var accountID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return accounts.ActivationChallenge{}, accounts.ErrActivationChallengeUnavailable
	}
	row, err := tx.queries.LockCurrentActivationChallenge(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.ActivationChallenge{}, accounts.ErrActivationChallengeUnavailable
	}
	if err != nil {
		return accounts.ActivationChallenge{}, err
	}
	if len(row.CodeDigest) != 32 {
		return accounts.ActivationChallenge{}, errors.New("invalid stored activation digest")
	}
	var digest [32]byte
	copy(digest[:], row.CodeDigest)
	challenge := accounts.ActivationChallenge{
		ID: row.ID.String(), AccountID: row.AccountID.String(), Email: row.Email,
		Digest: digest, CreatedAt: row.CreatedAt.Time.UTC(), ExpiresAt: row.ExpiresAt.Time.UTC(),
	}
	if row.ConsumedAt.Valid {
		consumedAt := row.ConsumedAt.Time.UTC()
		challenge.ConsumedAt = &consumedAt
	}
	if row.RevokedAt.Valid {
		revokedAt := row.RevokedAt.Time.UTC()
		challenge.RevokedAt = &revokedAt
	}
	return challenge, nil
}

func (tx registrationVerificationTransaction) RecentActivationFailures(ctx context.Context, id string, since time.Time) (int, error) {
	var accountID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return 0, err
	}
	count, err := tx.queries.CountRecentActivationFailures(ctx, accountsql.CountRecentActivationFailuresParams{
		AccountID: accountID, CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
	})
	return int(count), err
}

func (tx registrationVerificationTransaction) RecordActivationFailure(ctx context.Context, challengeID string, _ time.Time) error {
	var id pgtype.UUID
	if err := id.Scan(challengeID); err != nil {
		return err
	}
	rows, err := tx.queries.RecordActivationFailure(ctx, id)
	if err != nil {
		return err
	}
	if rows != 1 {
		return accounts.ErrActivationChallengeUnavailable
	}
	return nil
}

func (tx registrationVerificationTransaction) ActivateMember(ctx context.Context, id, challengeID, passwordHash string, at time.Time, refreshDigest [32]byte, refreshExpiresAt time.Time) (accounts.SessionAccount, error) {
	var accountID, challengeUUID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return accounts.SessionAccount{}, err
	}
	if err := challengeUUID.Scan(challengeID); err != nil {
		return accounts.SessionAccount{}, err
	}
	rows, err := tx.queries.ConsumeActivationChallenge(ctx, accountsql.ConsumeActivationChallengeParams{
		ID: challengeUUID, ConsumedAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
	if err != nil {
		return accounts.SessionAccount{}, err
	}
	if rows != 1 {
		return accounts.SessionAccount{}, accounts.ErrActivationChallengeUnavailable
	}
	row, err := tx.queries.ActivatePendingMember(ctx, accountsql.ActivatePendingMemberParams{
		ID: accountID, PasswordHash: &passwordHash, ActivatedAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.SessionAccount{}, accounts.ErrInvalidRegistrationReference
	}
	if err != nil {
		return accounts.SessionAccount{}, err
	}
	if err := createRefreshFamily(ctx, tx.queries, accountID, refreshDigest, refreshExpiresAt); err != nil {
		return accounts.SessionAccount{}, err
	}
	return accounts.SessionAccount{ID: row.ID.String(), Role: row.Role, DisplayName: row.DisplayName, Email: row.Email, AvatarURL: row.AvatarUrl}, nil
}
