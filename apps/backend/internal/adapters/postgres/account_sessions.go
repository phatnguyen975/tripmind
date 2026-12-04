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

type AccountSessions struct {
	Pool *pgxpool.Pool
}

func (s AccountSessions) FindCurrentAuthority(ctx context.Context, accountID string) (accounts.Authority, error) {
	var id pgtype.UUID
	if err := id.Scan(accountID); err != nil {
		return accounts.Authority{}, accounts.ErrInvalidAccessToken
	}
	row, err := accountsql.New(s.Pool).FindCurrentAuthority(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.Authority{}, accounts.ErrInvalidAccessToken
	}
	if err != nil {
		return accounts.Authority{}, err
	}
	return accounts.Authority{AccountID: accountID, Role: row.Role, Status: row.Status, AuthVersion: row.AuthVersion}, nil
}

func (s AccountSessions) FindPasswordAccount(ctx context.Context, email string) (accounts.PasswordAccount, error) {
	row, err := accountsql.New(s.Pool).FindPasswordAccount(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.PasswordAccount{}, accounts.ErrSignInRejected
	}
	if err != nil {
		return accounts.PasswordAccount{}, err
	}
	return accounts.PasswordAccount{ID: row.ID.String(), Status: row.Status, PasswordHash: row.PasswordHash, AuthVersion: row.AuthVersion}, nil
}

func (s AccountSessions) CreatePasswordSession(ctx context.Context, verified accounts.PasswordAccount, digest [32]byte, expiry time.Time) (accounts.SessionAccount, error) {
	var id pgtype.UUID
	if err := id.Scan(verified.ID); err != nil {
		return accounts.SessionAccount{}, err
	}
	var account accounts.SessionAccount
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := accountsql.New(tx)
		row, err := q.LockSessionAccount(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return accounts.ErrSignInRejected
		}
		if err != nil {
			return err
		}
		if row.Status != accounts.StatusActive || row.AuthVersion != verified.AuthVersion ||
			row.PasswordHash == nil || verified.PasswordHash == nil || *row.PasswordHash != *verified.PasswordHash {
			return accounts.ErrSignInRejected
		}
		if err := createRefreshFamily(ctx, q, id, digest, expiry); err != nil {
			return err
		}
		account = accounts.SessionAccount{ID: id.String(), Role: row.Role, DisplayName: row.DisplayName, Email: row.Email, AvatarURL: row.AvatarUrl}
		return nil
	})
	if err != nil {
		return accounts.SessionAccount{}, err
	}
	return account, nil
}

func createRefreshFamily(ctx context.Context, q *accountsql.Queries, accountID pgtype.UUID, digest [32]byte, expiry time.Time) error {
	deadline := pgtype.Timestamptz{Time: expiry, Valid: true}
	grantID, err := q.InsertRefreshGrant(ctx, accountsql.InsertRefreshGrantParams{AccountID: accountID, ExpiresAt: deadline})
	if err != nil {
		return err
	}
	return q.InsertRefreshToken(ctx, accountsql.InsertRefreshTokenParams{TokenDigest: digest[:], GrantID: grantID, ExpiresAt: deadline})
}
