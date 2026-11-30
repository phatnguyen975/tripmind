package importer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// LocalDatabase restricts incomplete media previews to an isolated loopback database.
func LocalDatabase(dsn string) bool {
	c, err := pgx.ParseConfig(dsn)
	return err == nil && net.ParseIP(c.Host).IsLoopback() && len(c.Fallbacks) == 0
}

func Publish(ctx context.Context, c config.PostgreSQLConfig, calendars []dataimport.Calendar, checked *dataimport.Checked, images []dataimport.StoredImage) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, c.DSN)
	if err != nil {
		return errors.New("cannot connect to PostgreSQL using DATABASE_URL")
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		_ = conn.Close(cleanup)
	}()
	var ready bool
	if err := conn.QueryRow(ctx, "SELECT current_setting('server_version_num')::int >= 180000 AND current_setting('server_encoding') = 'UTF8' AND to_regclass('checked_releases') IS NOT NULL AND to_regclass('holiday_calendar_releases') IS NOT NULL").Scan(&ready); err != nil || !ready {
		return errors.New("expected UTF-8 PostgreSQL 18 or newer with planning migrations applied")
	}
	publisher := postgres.Publication{Conn: conn}
	for _, calendar := range calendars {
		if _, err := publisher.Calendar(ctx, calendar); err != nil {
			return fmt.Errorf("publish %s: %w", calendar.Version, err)
		}
	}
	if checked != nil {
		if _, err := publisher.Checked(ctx, *checked, images); err != nil {
			return fmt.Errorf("publish %s: %w", checked.Version, err)
		}
	}
	return nil
}
