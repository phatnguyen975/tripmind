package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// AccountGoogle owns Google attempt and identity persistence.
type AccountGoogle struct {
	Pool *pgxpool.Pool
}

func (s AccountGoogle) IssueGoogleAttempt(ctx context.Context, attempt accounts.GoogleAttempt) error {
	return accountsql.New(s.Pool).InsertGoogleAttempt(ctx, accountsql.InsertGoogleAttemptParams{
		AttemptDigest: attempt.AttemptDigest[:],
		NonceDigest:   attempt.NonceDigest[:],
		CreatedAt:     timestamp(attempt.CreatedAt),
		ExpiresAt:     timestamp(attempt.ExpiresAt),
	})
}

func (s AccountGoogle) FindGoogleAttempt(ctx context.Context, digest [32]byte) (accounts.GoogleAttempt, bool, error) {
	row, err := accountsql.New(s.Pool).FindGoogleAttempt(ctx, digest[:])
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.GoogleAttempt{}, false, nil
	}
	if err != nil {
		return accounts.GoogleAttempt{}, false, err
	}
	attempt := accounts.GoogleAttempt{
		CreatedAt:  row.CreatedAt.Time.UTC(),
		ExpiresAt:  row.ExpiresAt.Time.UTC(),
		ConsumedAt: optionalTimestamp(row.ConsumedAt),
	}
	copy(attempt.AttemptDigest[:], row.AttemptDigest)
	copy(attempt.NonceDigest[:], row.NonceDigest)
	return attempt, true, nil
}

func (s AccountGoogle) PurgeExpiredGoogleAttempts(ctx context.Context, now time.Time, limit int) (int, error) {
	if limit < 1 || limit > 1000 {
		return 0, errors.New("google attempt cleanup batch is out of range")
	}
	deleted, err := accountsql.New(s.Pool).DeleteExpiredGoogleAttempts(ctx, accountsql.DeleteExpiredGoogleAttemptsParams{
		ExpiresAt: timestamp(now), Limit: int32(limit),
	})
	return int(deleted), err
}

func (s AccountGoogle) WithGoogleTransaction(ctx context.Context, run func(accounts.GoogleTransaction) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return run(googleTransaction{queries: accountsql.New(tx)})
	})
}

type googleTransaction struct{ queries *accountsql.Queries }

func (tx googleTransaction) ConsumeGoogleAttempt(ctx context.Context, digest, nonce [32]byte, now time.Time) (bool, error) {
	consumed, err := tx.queries.ConsumeGoogleAttempt(ctx, accountsql.ConsumeGoogleAttemptParams{
		AttemptDigest: digest[:], NonceDigest: nonce[:], ConsumedAt: timestamp(now),
	})
	return consumed == 1, err
}

func (tx googleTransaction) LockGoogleIdentity(ctx context.Context, subject string) error {
	return tx.queries.LockGoogleIdentity(ctx, subject)
}

func (tx googleTransaction) FindGoogleIdentity(ctx context.Context, subject string) (accounts.GoogleIdentity, error) {
	row, err := tx.queries.FindGoogleIdentity(ctx, subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.GoogleIdentity{}, accounts.ErrGoogleIdentityNotFound
	}
	if err != nil {
		return accounts.GoogleIdentity{}, err
	}
	return accounts.GoogleIdentity{
		ProviderKey: row.ProviderKey,
		Subject:     row.ProviderSubject,
		AccountID:   row.AccountID.String(),
		LinkedAt:    row.LinkedAt.Time.UTC(),
	}, nil
}

func (tx googleTransaction) FindGoogleIdentityByAccount(ctx context.Context, accountID string) (accounts.GoogleIdentity, error) {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return accounts.GoogleIdentity{}, accounts.ErrGoogleIdentityNotFound
	}
	row, err := tx.queries.FindGoogleIdentityByAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.GoogleIdentity{}, accounts.ErrGoogleIdentityNotFound
	}
	if err != nil {
		return accounts.GoogleIdentity{}, err
	}
	return accounts.GoogleIdentity{
		ProviderKey: row.ProviderKey, Subject: row.ProviderSubject,
		AccountID: row.AccountID.String(), LinkedAt: row.LinkedAt.Time.UTC(),
	}, nil
}

func (tx googleTransaction) BindGoogleIdentity(ctx context.Context, subject, accountID string, now time.Time) (bool, error) {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return false, fmt.Errorf("parse google identity account: %w", err)
	}
	inserted, err := tx.queries.InsertGoogleIdentity(ctx, accountsql.InsertGoogleIdentityParams{
		ProviderSubject: subject, AccountID: id, LinkedAt: timestamp(now),
	})
	return inserted == 1, err
}

func (tx googleTransaction) LockGoogleAccount(ctx context.Context, accountID string) (accounts.GoogleAccount, error) {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return accounts.GoogleAccount{}, accounts.ErrGoogleAccountNotFound
	}
	row, err := tx.queries.LockGoogleAccountByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.GoogleAccount{}, accounts.ErrGoogleAccountNotFound
	}
	if err != nil {
		return accounts.GoogleAccount{}, err
	}
	return mapGoogleAccount(row.ID, row.Email, row.DisplayName, row.AvatarUrl, row.Role, row.Status, row.AuthVersion), nil
}

func (tx googleTransaction) FindGoogleAccountByEmail(ctx context.Context, email string) (accounts.GoogleAccount, error) {
	row, err := tx.queries.LockGoogleAccountByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.GoogleAccount{}, accounts.ErrGoogleAccountNotFound
	}
	if err != nil {
		return accounts.GoogleAccount{}, err
	}
	return mapGoogleAccount(row.ID, row.Email, row.DisplayName, row.AvatarUrl, row.Role, row.Status, row.AuthVersion), nil
}

func (tx googleTransaction) CreateGoogleMember(ctx context.Context, member accounts.GoogleMember) (accounts.GoogleAccount, error) {
	var id pgtype.UUID
	if err := id.Scan(member.ID); err != nil {
		return accounts.GoogleAccount{}, fmt.Errorf("parse google member identity: %w", err)
	}
	row, err := tx.queries.CreateGoogleMember(ctx, accountsql.CreateGoogleMemberParams{
		ID: id, Email: member.Email, DisplayName: member.DisplayName,
		AvatarUrl: member.AvatarURL, ActivatedAt: timestamp(member.ActivatedAt),
	})
	if err != nil {
		return accounts.GoogleAccount{}, err
	}
	return mapGoogleAccount(row.ID, row.Email, row.DisplayName, row.AvatarUrl, row.Role, row.Status, row.AuthVersion), nil
}

func (tx googleTransaction) CreateGoogleRefreshFamily(ctx context.Context, accountID string, digest [32]byte, expiresAt time.Time) error {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return fmt.Errorf("parse google session account: %w", err)
	}
	return createRefreshFamily(ctx, tx.queries, id, digest, expiresAt)
}

func mapGoogleAccount(id pgtype.UUID, email, displayName string, avatarURL *string, role, status string, authVersion int64) accounts.GoogleAccount {
	return accounts.GoogleAccount{
		ID: id.String(), Email: email, DisplayName: displayName, AvatarURL: avatarURL,
		Role: role, Status: status, AuthVersion: authVersion,
	}
}

func timestamp(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value.UTC(), Valid: true}
}

func optionalTimestamp(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	utc := value.Time.UTC()
	return &utc
}
