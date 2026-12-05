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

func (s AccountGoogle) WithGoogleRegistrationTransaction(ctx context.Context, run func(accounts.GoogleRegistrationTransaction) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return run(googleTransaction{queries: accountsql.New(tx)})
	})
}

func (tx googleTransaction) LockGoogleRegistrationByEmail(ctx context.Context, email string) (accounts.RegistrationAccount, error) {
	row, err := tx.queries.LockGoogleRegistrationByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.RegistrationAccount{}, accounts.ErrRegistrationAccountNotFound
	}
	if err != nil {
		return accounts.RegistrationAccount{}, err
	}
	return mapGoogleRegistration(row.ID, row.Email, row.DisplayName, row.Role, row.Status, row.AuthVersion, row.RegistrationStartedAt), nil
}

func (tx googleTransaction) LockGoogleRegistration(ctx context.Context, accountID string) (accounts.RegistrationAccount, error) {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return accounts.RegistrationAccount{}, accounts.ErrRegistrationAccountNotFound
	}
	row, err := tx.queries.LockGoogleRegistrationByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.RegistrationAccount{}, accounts.ErrRegistrationAccountNotFound
	}
	if err != nil {
		return accounts.RegistrationAccount{}, err
	}
	return mapGoogleRegistration(row.ID, row.Email, row.DisplayName, row.Role, row.Status, row.AuthVersion, row.RegistrationStartedAt), nil
}

func (tx googleTransaction) CreateGooglePendingMember(ctx context.Context, account accounts.RegistrationAccount, displayName string, avatarURL *string, startedAt time.Time) (time.Time, error) {
	var id pgtype.UUID
	if err := id.Scan(account.ID); err != nil {
		return time.Time{}, err
	}
	stored, err := tx.queries.CreateGooglePendingMember(ctx, accountsql.CreateGooglePendingMemberParams{
		ID: id, Email: account.Email, DisplayName: displayName, AvatarUrl: avatarURL,
		RegistrationStartedAt: timestamp(startedAt),
	})
	if err != nil {
		return time.Time{}, err
	}
	return stored.Time.UTC(), nil
}

func (tx googleTransaction) RestartGooglePendingMember(ctx context.Context, accountID, displayName string, avatarURL *string, startedAt time.Time) (time.Time, error) {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return time.Time{}, err
	}
	stored, err := tx.queries.RestartGooglePendingMember(ctx, accountsql.RestartGooglePendingMemberParams{
		ID: id, DisplayName: displayName, AvatarUrl: avatarURL, RegistrationStartedAt: timestamp(startedAt),
	})
	if err != nil {
		return time.Time{}, err
	}
	return stored.Time.UTC(), nil
}

func (tx googleTransaction) DeleteGoogleIdentityByAccount(ctx context.Context, accountID string) error {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return err
	}
	return tx.queries.DeleteGoogleIdentityByAccount(ctx, id)
}

func (tx googleTransaction) ActivateGoogleMember(ctx context.Context, accountID, challengeID string, at time.Time, refreshDigest [32]byte, refreshExpiresAt time.Time) (accounts.SessionAccount, error) {
	var id, challengeUUID pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return accounts.SessionAccount{}, err
	}
	if err := challengeUUID.Scan(challengeID); err != nil {
		return accounts.SessionAccount{}, accounts.ErrActivationChallengeUnavailable
	}
	consumed, err := tx.queries.ConsumeActivationChallenge(ctx, accountsql.ConsumeActivationChallengeParams{
		ID: challengeUUID, ConsumedAt: timestamp(at),
	})
	if err != nil {
		return accounts.SessionAccount{}, err
	}
	if consumed != 1 {
		return accounts.SessionAccount{}, accounts.ErrActivationChallengeUnavailable
	}
	row, err := tx.queries.ActivateGooglePendingMember(ctx, accountsql.ActivateGooglePendingMemberParams{
		ID: id, ActivatedAt: timestamp(at),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.SessionAccount{}, accounts.ErrInvalidRegistrationReference
	}
	if err != nil {
		return accounts.SessionAccount{}, err
	}
	if err := createRefreshFamily(ctx, tx.queries, id, refreshDigest, refreshExpiresAt); err != nil {
		return accounts.SessionAccount{}, err
	}
	return accounts.SessionAccount{
		ID: row.ID.String(), Role: row.Role, DisplayName: row.DisplayName,
		Email: row.Email, AvatarURL: row.AvatarUrl,
	}, nil
}

func mapGoogleRegistration(id pgtype.UUID, email, displayName, role, status string, authVersion int64, startedAt pgtype.Timestamptz) accounts.RegistrationAccount {
	account := accounts.RegistrationAccount{
		ID: id.String(), Email: email, DisplayName: displayName, Role: role, Status: status, AuthVersion: authVersion,
	}
	if startedAt.Valid {
		started := startedAt.Time.UTC()
		account.StartedAt = &started
	}
	return account
}

func (tx googleTransaction) ActivationIssuanceHistory(ctx context.Context, accountID string, since time.Time) (accounts.ActivationIssuanceHistory, error) {
	return registrationTransaction{queries: tx.queries}.ActivationIssuanceHistory(ctx, accountID, since)
}

func (tx googleTransaction) RevokeOpenActivationChallenges(ctx context.Context, accountID string, at time.Time) error {
	return registrationTransaction{queries: tx.queries}.RevokeOpenActivationChallenges(ctx, accountID, at)
}

func (tx googleTransaction) InsertActivationChallenge(ctx context.Context, challenge accounts.ActivationChallenge) error {
	return registrationTransaction{queries: tx.queries}.InsertActivationChallenge(ctx, challenge)
}

func (tx googleTransaction) LockCurrentActivationChallenge(ctx context.Context, accountID string) (accounts.ActivationChallenge, error) {
	return registrationVerificationTransaction{queries: tx.queries}.LockCurrentActivationChallenge(ctx, accountID)
}

func (tx googleTransaction) RecentActivationFailures(ctx context.Context, accountID string, since time.Time) (int, error) {
	return registrationVerificationTransaction{queries: tx.queries}.RecentActivationFailures(ctx, accountID, since)
}

func (tx googleTransaction) RecordActivationFailure(ctx context.Context, challengeID string, at time.Time) error {
	return registrationVerificationTransaction{queries: tx.queries}.RecordActivationFailure(ctx, challengeID, at)
}
