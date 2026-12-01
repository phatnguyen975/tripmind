//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestAccountSchema(t *testing.T) {
	ctx, db, migrations, _ := accountMigrationHarness(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	verifyAccountConstraints(t, ctx, db)
	if _, err := migrations.Down(ctx); err == nil {
		t.Fatal("rollback accepted a populated account schema")
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM accounts").Scan(&count); err != nil || count != 1 {
		t.Fatalf("accounts after refused rollback = %d, err = %v", count, err)
	}
}

func TestAccountSchemaUpgradePreservesActivePlanningRelease(t *testing.T) {
	ctx, db, migrations, _ := accountMigrationHarness(t)
	if _, err := migrations.UpTo(ctx, 1); err != nil {
		t.Fatal(err)
	}
	const fixture = `INSERT INTO checked_releases
		(id, version, content_digest, published_at, is_active, travel_method, travel_source, travel_computed_on)
		VALUES (gen_random_uuid(), 'baseline-fixture', sha256('fixture'::bytea),
			now(), true, 'fixture', 'fixture', '2026-01-01')`
	if _, err := db.ExecContext(ctx, fixture); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var version string
	if err := db.QueryRowContext(ctx, "SELECT version FROM checked_releases WHERE is_active").Scan(&version); err != nil || version != "baseline-fixture" {
		t.Fatalf("active planning release after upgrade = %q, err = %v", version, err)
	}
	verifyAccountConstraints(t, ctx, db)
}

func accountMigrationHarness(t *testing.T) (context.Context, *sql.DB, *goose.Provider, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	t.Cleanup(cancel)
	container, err := tcpostgres.Run(ctx, "postgres:18", tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../db/migrations"))
	if err != nil {
		t.Fatal(err)
	}
	return ctx, db, migrations, dsn
}

func verifyAccountConstraints(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	const account = `INSERT INTO accounts (id, email, display_name, role, status)
		VALUES (gen_random_uuid(), 'member@example.test', 'Member', 'member', 'pending_activation')`
	if _, err := db.ExecContext(ctx, account); err != nil {
		t.Fatalf("insert pending member after clean migration: %v", err)
	}
	_, err := db.ExecContext(ctx, account)
	var problem *pgconn.PgError
	if !errors.As(err, &problem) || problem.Code != "23505" {
		t.Fatalf("duplicate canonical email: got %v, want unique violation", err)
	}
	for _, stmt := range []string{
		"UPDATE accounts SET role = 'unexpected'",
		"UPDATE accounts SET status = 'active'",
		"UPDATE accounts SET auth_version = 0",
		"UPDATE accounts SET email = 'Member@example.test'",
	} {
		assertAccountSQLState(t, db, stmt, "23514")
	}
	assertAccountSQLState(t, db, "INSERT INTO refresh_grants (id, account_id, expires_at) VALUES (gen_random_uuid(), gen_random_uuid(), now())", "23503")
	if _, err := db.ExecContext(ctx, "INSERT INTO refresh_grants (id, account_id, expires_at) SELECT gen_random_uuid(), id, now() + interval '1 day' FROM accounts"); err != nil {
		t.Fatal(err)
	}
	const token = "INSERT INTO refresh_tokens (token_digest, grant_id, expires_at) SELECT sha256(gen_random_uuid()::text::bytea), id, expires_at FROM refresh_grants"
	if _, err := db.ExecContext(ctx, token); err != nil {
		t.Fatal(err)
	}
	assertAccountSQLState(t, db, token, "23505")
}

func assertAccountSQLState(t *testing.T, db *sql.DB, stmt, code string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), stmt)
	var problem *pgconn.PgError
	if !errors.As(err, &problem) || problem.Code != code {
		t.Fatalf("%s: got %v, want SQLSTATE %s", stmt, err, code)
	}
}
