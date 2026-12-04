//go:build integration

// Package integrationtest provides isolated PostgreSQL lifecycle helpers shared
// by integration suites.
package integrationtest

import (
	"context"
	"database/sql"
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

func migrationDirectory(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the integration test helpers")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "db", "migrations")
}
