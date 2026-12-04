//go:build integration

// Package integrationtest provides isolated PostgreSQL lifecycle helpers shared
// by integration suites.
package integrationtest

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

const postgresImage = "postgres:18"

// Postgres starts a disposable PostgreSQL container and returns an open
// connection, the migration provider for the backend history, and its DSN.
func Postgres(t *testing.T) (context.Context, *sql.DB, *goose.Provider, string) {
	t.Helper()
	return start(t, "")
}

// PostgresWithCollation is Postgres with a database whose default collation
// is the given libc collation, for proving that queries name every collation
// they rely on. The database keeps the default character classification.
func PostgresWithCollation(t *testing.T, collation string) (context.Context, *sql.DB, *goose.Provider, string) {
	t.Helper()
	return start(t, collation)
}

func start(t *testing.T, collation string) (context.Context, *sql.DB, *goose.Provider, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	t.Cleanup(cancel)
	container, err := tcpostgres.Run(ctx, postgresImage, tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	if collation != "" {
		dsn = collatedDatabase(t, ctx, dsn, collation)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS(migrationDirectory(t)))
	if err != nil {
		t.Fatal(err)
	}
	return ctx, db, migrations, dsn
}

// collatedDatabase creates a UTF-8 database with the given default collation
// beside the container's default database and returns its DSN.
func collatedDatabase(t *testing.T, ctx context.Context, dsn, collation string) string {
	t.Helper()
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close() }()
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE collated TEMPLATE template0 ENCODING 'UTF8' LC_COLLATE '"+collation+"' LC_CTYPE 'en_US.utf8'"); err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	target.Path = "/collated"
	return target.String()
}

func migrationDirectory(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the integration test helpers")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "db", "migrations")
}
