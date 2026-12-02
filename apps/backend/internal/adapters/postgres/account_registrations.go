package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// AccountRegistrations owns the PostgreSQL transaction for starting and restarting registration.
type AccountRegistrations struct {
	Pool *pgxpool.Pool
}

func (s AccountRegistrations) WithRegistrationTransaction(ctx context.Context, run func(accounts.RegistrationTransaction) error) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return run(registrationTransaction{queries: accountsql.New(tx)})
	})
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == "23505" && postgresError.ConstraintName == "accounts_email_key" {
		return accounts.ErrRegistrationUnavailable
	}
	return err
}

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
	account := accounts.RegistrationAccount{ID: row.ID.String(), Email: row.Email, DisplayName: row.DisplayName, Role: row.Role, Status: row.Status}
	if row.RegistrationStartedAt.Valid {
		startedAt := row.RegistrationStartedAt.Time
		account.StartedAt = &startedAt
	}
	return account, nil
}

func (s AccountRegistrations) WithRegistrationResendTransaction(ctx context.Context, run func(accounts.RegistrationResendTransaction) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return run(registrationResendTransaction{registrationTransaction: registrationTransaction{queries: accountsql.New(tx)}})
	})
}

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
	account := accounts.RegistrationAccount{
		ID: row.ID.String(), Email: row.Email, DisplayName: row.DisplayName, Role: row.Role,
		Status: row.Status, AuthVersion: row.AuthVersion,
	}
	if row.RegistrationStartedAt.Valid {
		startedAt := row.RegistrationStartedAt.Time.UTC()
		account.StartedAt = &startedAt
	}
	return account, nil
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

func (tx registrationVerificationTransaction) ActivateMember(ctx context.Context, id, challengeID string, passwordHash *string, at time.Time, refreshDigest [32]byte, refreshExpiresAt time.Time) (accounts.SessionAccount, error) {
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
		ID: accountID, PasswordHash: passwordHash, ActivatedAt: pgtype.Timestamptz{Time: at, Valid: true},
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
	return accounts.SessionAccount{ID: row.ID.String(), Role: row.Role, DisplayName: row.DisplayName, AvatarURL: row.AvatarUrl}, nil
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
	account := accounts.RegistrationAccount{ID: row.ID.String(), Email: row.Email, DisplayName: row.DisplayName, Role: row.Role, Status: row.Status, AuthVersion: row.AuthVersion}
	if row.RegistrationStartedAt.Valid {
		started := row.RegistrationStartedAt.Time
		account.StartedAt = &started
	}
	return account, nil
}

func (tx registrationResendTransaction) ReplaceActivationChallenge(ctx context.Context, id string, challenge accounts.ActivationChallenge) error {
	var accountID, challengeID pgtype.UUID
	if err := accountID.Scan(id); err != nil {
		return err
	}
	if err := challengeID.Scan(challenge.ID); err != nil {
		return err
	}
	if err := tx.queries.RevokeCurrentActivationChallenge(ctx, accountsql.RevokeCurrentActivationChallengeParams{AccountID: accountID, RevokedAt: pgtype.Timestamptz{Time: challenge.CreatedAt, Valid: true}}); err != nil {
		return err
	}
	return tx.queries.InsertActivationChallenge(ctx, accountsql.InsertActivationChallengeParams{ID: challengeID, AccountID: accountID, Email: challenge.Email, CodeDigest: challenge.Digest[:], CreatedAt: pgtype.Timestamptz{Time: challenge.CreatedAt, Valid: true}, ExpiresAt: pgtype.Timestamptz{Time: challenge.ExpiresAt, Valid: true}})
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

func (registrationTransaction) ReleaseProvisionalGoogleIdentity(context.Context, string) error {
	// The Google identity table is owned by its later feature task. This transaction hook
	// keeps restart atomic with that adapter when it is introduced; no such rows exist yet.
	return nil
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
