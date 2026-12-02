package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/accountsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// AccountRegistrations owns PostgreSQL transactions for member registration.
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

func mapRegistrationAccount(id pgtype.UUID, email, displayName, role, status string, authVersion int64, startedAt pgtype.Timestamptz) accounts.RegistrationAccount {
	account := accounts.RegistrationAccount{
		ID: id.String(), Email: email, DisplayName: displayName, Role: role, Status: status, AuthVersion: authVersion,
	}
	if startedAt.Valid {
		started := startedAt.Time.UTC()
		account.StartedAt = &started
	}
	return account
}
