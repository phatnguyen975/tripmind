//go:build integration

package integration

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestCalendarPublication(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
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
	defer func() { _ = db.Close() }()
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../db/migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if rows, err := migrations.Up(ctx); err != nil || len(rows) != 0 {
		t.Fatalf("repeat migration: %v %v", rows, err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	fixtures, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "data", "vn-public-holidays", "*", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) == 0 {
		t.Fatal("no holiday calendar releases found")
	}
	for _, fixture := range fixtures {
		t.Run(filepath.Base(fixture), func(t *testing.T) {
			calendar, err := dataimport.LoadCalendar(fixture)
			if err != nil {
				t.Fatal(err)
			}
			store := postgres.Publication{Conn: conn}
			if changed, err := store.Calendar(ctx, calendar); err != nil || !changed {
				t.Fatalf("publish: %v", err)
			}
			if changed, err := store.Calendar(ctx, calendar); err != nil || changed {
				t.Fatalf("replay: %v", err)
			}
			calendar.Holidays[0].Names = []string{"different"}
			if _, err := store.Calendar(ctx, calendar); err == nil {
				t.Fatal("same version accepted different content")
			}
			var count int
			if err := conn.QueryRow(ctx, "SELECT count(*) FROM public_holidays JOIN holiday_calendar_releases ON release_id = id WHERE is_active AND version = $1", calendar.Version).Scan(&count); err != nil || count != len(calendar.Holidays) {
				t.Fatalf("holiday count: %d, %v", count, err)
			}
		})
	}
	if err := conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.DownTo(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
}
