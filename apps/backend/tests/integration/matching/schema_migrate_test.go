//go:build integration

package matchingintegration

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

const companionMatchingVersion int64 = 20

var (
	linhID     = "00000000-0000-0000-0000-0000000000a1"
	minhID     = "00000000-0000-0000-0000-0000000000a2"
	anID       = "00000000-0000-0000-0000-0000000000a3"
	businessID = "00000000-0000-0000-0000-0000000000a4"
)

// TestCompanionMatchingSchemaMigrates covers FEAT-015-T01.1-AC-1, AC-2, and AC-3:
// migration 00020 applies cleanly and upgrades from 00019 while preserving existing
// accounts rows, creates all required tables and indexes, enforces block/report
// constraints, and refuses Down when member_blocks or member_reports are non-empty.
func TestCompanionMatchingSchemaMigrates(t *testing.T) {
	t.Run("empty database", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, companionMatchingVersion); err != nil {
			t.Fatal(err)
		}
		if version := mustVersion(t, ctx, migrations); version != companionMatchingVersion {
			t.Fatalf("latest version after Up = %d; want %d", version, companionMatchingVersion)
		}
		for _, tbl := range []string{"member_blocks", "member_reports"} {
			if !tableExists(t, ctx, db, tbl) {
				t.Fatalf("table %s is missing after Up", tbl)
			}
		}
		for _, idx := range []string{
			"accounts_matching_eligible_idx",
			"member_blocks_blocked_blocker_idx",
			"member_blocks_blocker_blocked_at_idx",
			"member_reports_admin_reported_idx",
			"member_reports_reporter_reported_idx",
			"member_reports_reported_account_reported_idx",
		} {
			if !indexExists(t, ctx, db, idx) {
				t.Errorf("index %s is missing after Up", idx)
			}
		}
	})

	t.Run("upgrade from 00019 preserves existing accounts", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, companionMatchingVersion-1); err != nil {
			t.Fatal(err)
		}
		seedAccounts(t, ctx, db)
		if tableExists(t, ctx, db, "member_blocks") || tableExists(t, ctx, db, "member_reports") {
			t.Fatal("matching tables already exist at 00019")
		}
		beforeAccounts := rowCount(t, ctx, db, "accounts")

		if _, err := migrations.UpTo(ctx, companionMatchingVersion); err != nil {
			t.Fatal(err)
		}
		if version := mustVersion(t, ctx, migrations); version != companionMatchingVersion {
			t.Fatalf("latest version after upgrade = %d; want %d", version, companionMatchingVersion)
		}
		if got := rowCount(t, ctx, db, "accounts"); got != beforeAccounts {
			t.Errorf("accounts count = %d; want %d", got, beforeAccounts)
		}
	})

	t.Run("constraints and guarded Down", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, companionMatchingVersion); err != nil {
			t.Fatal(err)
		}
		seedAccounts(t, ctx, db)

		// Self-block is rejected.
		if err := tryInsertBlock(ctx, db, linhID, linhID); err == nil {
			t.Error("expected CHECK error for self-block")
		}

		// Valid block succeeds.
		if err := tryInsertBlock(ctx, db, linhID, minhID); err != nil {
			t.Fatalf("valid block failed: %v", err)
		}

		// Self-report is rejected.
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f01", linhID, linhID, "Valid reason", "key-0000000000000001"); err == nil {
			t.Error("expected CHECK error for self-report")
		}

		// Blank, untrimmed, and >500-char reasons are rejected.
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f02", linhID, minhID, "", "key-0000000000000002"); err == nil {
			t.Error("expected CHECK error for empty reason")
		}
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f03", linhID, minhID, " untrimmed ", "key-0000000000000003"); err == nil {
			t.Error("expected CHECK error for untrimmed reason")
		}
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f04", linhID, minhID, strings.Repeat("a", 501), "key-0000000000000004"); err == nil {
			t.Error("expected CHECK error for 501-char reason")
		}

		// Valid report succeeds.
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f05", linhID, minhID, "Impersonation", "key-0000000000000005"); err != nil {
			t.Fatalf("valid report failed: %v", err)
		}

		// Duplicate (reporter_id, create_key) is rejected.
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f06", linhID, minhID, "Impersonation", "key-0000000000000005"); err == nil {
			t.Error("expected UNIQUE error for duplicate (reporter_id, create_key)")
		}

		// New key for same reporter/target succeeds.
		if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f07", linhID, minhID, "Impersonation", "key-0000000000000006"); err != nil {
			t.Fatalf("second report with new key failed: %v", err)
		}

		// Guarded Down refuses to drop non-empty member_reports.
		if _, err := migrations.Down(ctx); err == nil {
			t.Fatal("Down accepted populated member_reports table")
		}
		if !tableExists(t, ctx, db, "member_reports") {
			t.Fatal("refused Down still dropped member_reports")
		}

		// Empty member_reports, keep member_blocks populated -> Down still refuses.
		mustExec(t, ctx, db, `DELETE FROM member_reports`)
		if _, err := migrations.Down(ctx); err == nil {
			t.Fatal("Down accepted populated member_blocks table")
		}
		if !tableExists(t, ctx, db, "member_blocks") {
			t.Fatal("refused Down still dropped member_blocks")
		}
	})
}

func seedAccounts(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	mustExec(t, ctx, db, `INSERT INTO accounts (
		id, email, display_name, role, status, password_hash, activated_at, interest_tags, matching_opted_in_at
	) VALUES
		($1, 'linh@example.test', 'Linh', 'member', 'active', 'hash', now(), ARRAY['street food'], now()),
		($2, 'minh@example.test', 'Minh', 'member', 'active', 'hash', now(), ARRAY['museums'], NULL),
		($3, 'an@example.test', 'An', 'member', 'suspended', 'hash', now(), '{}', now()),
		($4, 'biz@example.test', 'Biz', 'business', 'active', 'hash', now(), '{}', NULL)`,
		linhID, minhID, anID, businessID)
}

func tryInsertBlock(ctx context.Context, db *sql.DB, blockerID, blockedID string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO member_blocks (blocker_id, blocked_id, blocked_at)
		VALUES ($1, $2, '2026-12-19 02:00:00+00')`, blockerID, blockedID)
	return err
}

func tryInsertReport(ctx context.Context, db *sql.DB, id, reporterID, reportedID, reason, createKey string) error {
	digest := sha256.Sum256([]byte(reportedID + ":" + reason))
	_, err := db.ExecContext(ctx, `INSERT INTO member_reports (
		id, reporter_id, reported_account_id, reason, reported_at, create_key, create_digest
	) VALUES ($1, $2, $3, $4, '2026-12-19 02:00:00+00', $5, $6)`,
		id, reporterID, reportedID, reason, createKey, digest[:])
	return err
}

func mustVersion(t *testing.T, ctx context.Context, migrations interface {
	GetDBVersion(context.Context) (int64, error)
}) int64 {
	t.Helper()
	v, err := migrations.GetDBVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func tableExists(t *testing.T, ctx context.Context, db *sql.DB, name string) bool {
	t.Helper()
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, "public."+name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func indexExists(t *testing.T, ctx context.Context, db *sql.DB, name string) bool {
	t.Helper()
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, "public."+name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func rowCount(t *testing.T, ctx context.Context, db *sql.DB, table string) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func mustExec(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}
