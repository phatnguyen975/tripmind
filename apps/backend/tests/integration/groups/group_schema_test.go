//go:build integration

package groupintegration

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
	"github.com/pressly/goose/v3"
)

const (
	memberA = "00000000-0000-0000-0000-0000000000a1"
	memberB = "00000000-0000-0000-0000-0000000000a2"
	groupID = "00000000-0000-0000-0000-0000000000b1"
)

var groupTables = []string{
	"travel_groups",
	"group_memberships",
	"group_invitations",
	"group_invitation_attempt_windows",
}

// TestGroupSchemaMigrates covers T01.1-AC-01: the single group migration
// applies to an empty database and to one at 00006 with account data.
func TestGroupSchemaMigrates(t *testing.T) {
	t.Run("empty database", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, 7); err != nil {
			t.Fatal(err)
		}
		version, err := migrations.GetDBVersion(ctx)
		if err != nil || version != 7 {
			t.Fatalf("version after UpTo(7) = %d, err = %v; want 7", version, err)
		}
		for _, table := range groupTables {
			if !tableExists(t, ctx, db, table) {
				t.Errorf("table %s is missing after Up", table)
			}
		}
	})

	t.Run("upgrade from 00006 preserves accounts and sessions", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, 6); err != nil {
			t.Fatal(err)
		}
		seedAccount(t, ctx, db, memberA, "a@example.test", "active")
		mustExec(t, ctx, db, `INSERT INTO refresh_grants (id, account_id, expires_at)
			VALUES ('00000000-0000-0000-0000-0000000000c1', $1, now() + interval '1 day')`, memberA)
		mustExec(t, ctx, db, `INSERT INTO refresh_tokens (token_digest, grant_id, expires_at)
			VALUES (sha256('existing'::bytea), '00000000-0000-0000-0000-0000000000c1', now() + interval '1 day')`)
		for _, table := range groupTables {
			if tableExists(t, ctx, db, table) {
				t.Fatalf("table %s exists before the group migration", table)
			}
		}
		if _, err := migrations.UpTo(ctx, 7); err != nil {
			t.Fatal(err)
		}
		var preserved int
		err := db.QueryRowContext(ctx, `SELECT count(*) FROM accounts a
			JOIN refresh_grants g ON g.account_id = a.id
			JOIN refresh_tokens t ON t.grant_id = g.id
			WHERE a.id = $1 AND a.email = 'a@example.test' AND a.password_hash = 'hash'`, memberA).Scan(&preserved)
		if err != nil || preserved != 1 {
			t.Fatalf("preserved account and session rows = %d, err = %v; want 1", preserved, err)
		}
		if got := count(t, ctx, db, "accounts"); got != 1 {
			t.Fatalf("accounts after upgrade = %d; want 1", got)
		}
	})

	t.Run("guarded Down", func(t *testing.T) {
		ctx, db, migrations, _ := integrationtest.Postgres(t)
		if _, err := migrations.UpTo(ctx, 7); err != nil {
			t.Fatal(err)
		}
		seedAccount(t, ctx, db, memberA, "a@example.test", "active")
		createGroup(t, ctx, db, groupID, "Saigon", memberA)
		if _, err := migrations.Down(ctx); err == nil {
			t.Fatal("Down accepted populated group tables")
		}
		for _, table := range groupTables {
			if !tableExists(t, ctx, db, table) {
				t.Errorf("refused Down still dropped %s", table)
			}
		}
		if got := count(t, ctx, db, "travel_groups"); got != 1 {
			t.Fatalf("groups after refused Down = %d; want 1", got)
		}
		if version := mustVersion(t, ctx, migrations); version != 7 {
			t.Fatalf("version after refused Down = %d; want 7", version)
		}

		mustExecTx(t, ctx, db, `DELETE FROM group_memberships`, `DELETE FROM travel_groups`)
		if _, err := migrations.Down(ctx); err != nil {
			t.Fatalf("Down of empty group tables: %v", err)
		}
		for _, table := range groupTables {
			if tableExists(t, ctx, db, table) {
				t.Errorf("table %s survived Down of an empty schema", table)
			}
		}
		if version := mustVersion(t, ctx, migrations); version != 6 {
			t.Fatalf("version after Down = %d; want 6", version)
		}
	})
}

// TestGroupOrganizerAndName covers T01.1-AC-02.
func TestGroupOrganizerAndName(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedAccount(t, ctx, db, memberA, "a@example.test", "active")

	t.Run("group with organizer membership commits", func(t *testing.T) {
		createGroup(t, ctx, db, groupID, "Saigon", memberA)
		var organizer string
		err := db.QueryRowContext(ctx, `SELECT g.organizer_account_id::text FROM travel_groups g
			JOIN group_memberships m ON m.group_id = g.id AND m.account_id = g.organizer_account_id
			WHERE g.id = $1`, groupID).Scan(&organizer)
		if err != nil || organizer != memberA {
			t.Fatalf("organizer = %q, err = %v; want %s", organizer, err, memberA)
		}
	})

	t.Run("group without organizer membership fails at commit", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, `INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
			VALUES ('00000000-0000-0000-0000-0000000000b2', 'Orphan', $1, now())`, memberA); err != nil {
			t.Fatalf("insert is expected to defer the organizer check: %v", err)
		}
		assertSQLState(t, tx.Commit(), "23503")
		if got := count(t, ctx, db, "travel_groups WHERE id = '00000000-0000-0000-0000-0000000000b2'"); got != 0 {
			t.Fatalf("group without organizer membership persisted: %d rows", got)
		}
	})

	t.Run("organizer membership must name an account", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, `INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
			VALUES ('00000000-0000-0000-0000-0000000000b3', 'Ghost', gen_random_uuid(), now())`); err != nil {
			t.Fatal(err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO group_memberships (group_id, account_id, joined_at)
			SELECT id, organizer_account_id, now() FROM travel_groups WHERE id = '00000000-0000-0000-0000-0000000000b3'`)
		assertSQLState(t, err, "23503")
	})

	rejected := map[string]string{
		"empty":                "",
		"leading space":        " Trip",
		"trailing space":       "Trip ",
		"only spaces":          "   ",
		"61 characters":        strings.Repeat("a", 61),
		"61 multibyte letters": strings.Repeat("á", 61),
	}
	for label, name := range rejected {
		t.Run("rejects "+label, func(t *testing.T) {
			assertSQLState(t, insertGroupOnly(ctx, db, name), "23514")
		})
	}
	accepted := map[string]string{
		"1 character":         "Q",
		"60 characters":       strings.Repeat("a", 60),
		"60 multibyte letter": strings.Repeat("á", 60),
		"inner spaces":        "Da Lat  Retreat",
	}
	for label, name := range accepted {
		t.Run("accepts "+label, func(t *testing.T) {
			if err := insertGroupOnly(ctx, db, name); err != nil {
				t.Fatalf("name %q rejected: %v", name, err)
			}
		})
	}
}

// TestGroupMembershipListIndex covers T01.1-AC-03.
func TestGroupMembershipListIndex(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}

	var definition string
	err := db.QueryRowContext(ctx, `SELECT indexdef FROM pg_indexes
		WHERE tablename = 'group_memberships' AND indexdef LIKE '%(account_id, joined_at DESC, group_id)%'`).Scan(&definition)
	if err != nil {
		t.Fatalf("membership list index (account_id, joined_at DESC, group_id) missing: %v", err)
	}

	// 300 accounts organize 12,000 groups with distinct join times. The first
	// account also joins every third group of the others, so its page spans
	// thousands of rows among many other accounts' memberships.
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		SELECT ('00000000-0000-0000-0001-' || lpad(n::text, 12, '0'))::uuid, 'bulk' || n || '@example.test',
			'Bulk ' || n, 'member', 'active', 'hash', now()
		FROM generate_series(1, 300) AS n`)
	mustExecTx(t, ctx, db,
		`INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
		SELECT ('00000000-0000-0000-0002-' || lpad(g::text, 12, '0'))::uuid, 'Group ' || g,
			('00000000-0000-0000-0001-' || lpad(((g - 1) % 300 + 1)::text, 12, '0'))::uuid, now()
		FROM generate_series(1, 12000) AS g`,
		`INSERT INTO group_memberships (group_id, account_id, joined_at)
		SELECT id, organizer_account_id, now() - make_interval(secs => substring(name from 7)::int)
		FROM travel_groups`,
		`INSERT INTO group_memberships (group_id, account_id, joined_at)
		SELECT id, '00000000-0000-0000-0001-000000000001'::uuid, now() - make_interval(secs => substring(name from 7)::int + 0.5)
		FROM travel_groups WHERE organizer_account_id <> '00000000-0000-0000-0001-000000000001'::uuid AND substring(name from 7)::int % 3 = 0`,
	)
	mustExec(t, ctx, db, `ANALYZE group_memberships`)

	rows, err := db.QueryContext(ctx, `EXPLAIN (COSTS OFF)
		SELECT group_id, joined_at FROM group_memberships
		WHERE account_id = '00000000-0000-0000-0001-000000000001'
		  AND (joined_at < now() - interval '100 seconds'
		       OR (joined_at = now() - interval '100 seconds' AND group_id > '00000000-0000-0000-0002-000000000001'))
		ORDER BY joined_at DESC, group_id
		LIMIT 21`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	got := plan.String()
	if !strings.Contains(got, "Index") || strings.Contains(got, "Seq Scan") {
		t.Fatalf("keyset paging does not use an index scan:\n%s", got)
	}
	if strings.Contains(got, "Sort") {
		t.Fatalf("keyset paging needs a sort; the index should supply the order:\n%s", got)
	}
}

// TestGroupSchemaConstraints covers T01.1-AC-04.
func TestGroupSchemaConstraints(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedAccount(t, ctx, db, memberA, "a@example.test", "active")
	seedAccount(t, ctx, db, memberB, "b@example.test", "active")
	createGroup(t, ctx, db, groupID, "Saigon", memberA)
	mustExec(t, ctx, db, `INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, now())`, groupID, memberB)

	t.Run("budget range", func(t *testing.T) {
		for _, bad := range []string{"999", "0", "-5", "1000000001"} {
			_, err := db.ExecContext(ctx, `UPDATE travel_groups SET budget_vnd = `+bad+` WHERE id = $1`, groupID)
			assertSQLState(t, err, "23514")
		}
		for _, good := range []string{"1000", "1000000000", "NULL"} {
			mustExec(t, ctx, db, `UPDATE travel_groups SET budget_vnd = `+good+` WHERE id = $1`, groupID)
		}
	})

	t.Run("personal cap range", func(t *testing.T) {
		for _, bad := range []string{"999", "0", "-5", "1000000001"} {
			_, err := db.ExecContext(ctx, `UPDATE group_memberships SET personal_cap_vnd = `+bad+` WHERE group_id = $1 AND account_id = $2`, groupID, memberB)
			assertSQLState(t, err, "23514")
		}
		for _, good := range []string{"1000", "1000000000", "NULL"} {
			mustExec(t, ctx, db, `UPDATE group_memberships SET personal_cap_vnd = `+good+` WHERE group_id = $1 AND account_id = $2`, groupID, memberB)
		}
	})

	const invitation = `INSERT INTO group_invitations (id, group_id, created_by, token_digest, created_at, expires_at)
		VALUES ($1, $2, $3, $4, now(), %s)`
	digest := func(seed string) []byte {
		var out []byte
		if err := db.QueryRowContext(ctx, `SELECT sha256($1::bytea)`, []byte(seed)).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	t.Run("invitation expiry and digest", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `INSERT INTO group_invitations (id, group_id, created_by, token_digest, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, now())`, groupID, memberA, digest("no-expiry"))
		assertSQLState(t, err, "23502")
		for _, expiry := range []string{"now()", "now() - interval '1 day'"} {
			_, err := db.ExecContext(ctx, strings.Replace(invitation, "%s", expiry, 1),
				"00000000-0000-0000-0000-0000000000d1", groupID, memberA, digest("bad-expiry"))
			assertSQLState(t, err, "23514")
		}
		for _, short := range [][]byte{[]byte("x"), make([]byte, 31), make([]byte, 33)} {
			_, err := db.ExecContext(ctx, strings.Replace(invitation, "%s", "now() + interval '7 days'", 1),
				"00000000-0000-0000-0000-0000000000d2", groupID, memberA, short)
			assertSQLState(t, err, "23514")
		}
	})

	t.Run("one open invitation per group even when expired", func(t *testing.T) {
		mustExec(t, ctx, db, `INSERT INTO group_invitations (id, group_id, created_by, token_digest, created_at, expires_at)
			VALUES ('00000000-0000-0000-0000-0000000000d3', $1, $2, $3, now() - interval '10 days', now() - interval '3 days')`,
			groupID, memberA, digest("expired-open"))
		_, err := db.ExecContext(ctx, strings.Replace(invitation, "%s", "now() + interval '7 days'", 1),
			"00000000-0000-0000-0000-0000000000d4", groupID, memberA, digest("second-open"))
		assertSQLState(t, err, "23505")

		mustExec(t, ctx, db, `UPDATE group_invitations SET revoked_at = now() WHERE id = '00000000-0000-0000-0000-0000000000d3'`)
		mustExec(t, ctx, db, strings.Replace(invitation, "%s", "now() + interval '7 days'", 1),
			"00000000-0000-0000-0000-0000000000d4", groupID, memberA, digest("second-open"))
		_, err = db.ExecContext(ctx, strings.Replace(invitation, "%s", "now() + interval '7 days'", 1),
			"00000000-0000-0000-0000-0000000000d5", groupID, memberA, digest("third-open"))
		assertSQLState(t, err, "23505")
	})

	t.Run("token digest is unique", func(t *testing.T) {
		createGroup(t, ctx, db, "00000000-0000-0000-0000-0000000000b9", "Other", memberA)
		_, err := db.ExecContext(ctx, strings.Replace(invitation, "%s", "now() + interval '7 days'", 1),
			"00000000-0000-0000-0000-0000000000d6", "00000000-0000-0000-0000-0000000000b9", memberA, digest("second-open"))
		assertSQLState(t, err, "23505")
	})

	t.Run("attempt windows", func(t *testing.T) {
		const window = `INSERT INTO group_invitation_attempt_windows (account_id, action, window_started_at, attempt_count)
			VALUES ($1, $2, now(), $3)`
		for _, bad := range []struct {
			action string
			count  int
		}{{"other", 1}, {"", 1}, {"preview", 0}, {"join", -1}} {
			_, err := db.ExecContext(ctx, window, memberA, bad.action, bad.count)
			assertSQLState(t, err, "23514")
		}
		mustExec(t, ctx, db, window, memberA, "preview", 1)
		mustExec(t, ctx, db, window, memberA, "join", 1)
		const fixedWindow = `INSERT INTO group_invitation_attempt_windows (account_id, action, window_started_at, attempt_count)
			VALUES ($1, 'join', '2026-01-01T00:00:00Z', 1)`
		mustExec(t, ctx, db, fixedWindow, memberB)
		_, err := db.ExecContext(ctx, fixedWindow, memberB)
		assertSQLState(t, err, "23505")
		_, err = db.ExecContext(ctx, `INSERT INTO group_invitation_attempt_windows (account_id, action, window_started_at, attempt_count)
			VALUES (gen_random_uuid(), 'preview', now(), 1)`)
		assertSQLState(t, err, "23503")

		var indexed bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_indexes
			WHERE tablename = 'group_invitation_attempt_windows' AND indexdef LIKE '%(window_started_at)%')`).Scan(&indexed); err != nil || !indexed {
			t.Fatalf("cleanup index on window_started_at present = %t, err = %v", indexed, err)
		}
	})
}

func mustVersion(t *testing.T, ctx context.Context, migrations *goose.Provider) int64 {
	t.Helper()
	version, err := migrations.GetDBVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return version
}

func seedAccount(t *testing.T, ctx context.Context, db *sql.DB, id, email, status string) {
	t.Helper()
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, $2, 'Member', 'member', $3, 'hash', now())`, id, email, status)
}

func createGroup(t *testing.T, ctx context.Context, db *sql.DB, id, name, organizer string) {
	t.Helper()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
		VALUES ($1, $2, $3, now())`, id, name, organizer); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO group_memberships (group_id, account_id, joined_at)
		VALUES ($1, $2, now())`, id, organizer); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit group with organizer: %v", err)
	}
}

// insertGroupOnly creates a group and its organizer membership with a fresh
// identifier and returns the first error, so name rules can be asserted.
func insertGroupOnly(ctx context.Context, db *sql.DB, name string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
		VALUES (gen_random_uuid(), $1, $2, now()) RETURNING id::text`, name, memberA).Scan(&id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO group_memberships (group_id, account_id, joined_at)
		VALUES ($1, $2, now())`, id, memberA); err != nil {
		return err
	}
	return tx.Commit()
}

func mustExec(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatalf("%s: %v", strings.Join(strings.Fields(query), " "), err)
	}
}

// mustExecTx runs statements in one transaction so the deferred organizer
// check sees groups and their memberships together.
func mustExecTx(t *testing.T, ctx context.Context, db *sql.DB, statements ...string) {
	t.Helper()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", strings.Join(strings.Fields(statement), " "), err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func tableExists(t *testing.T, ctx context.Context, db *sql.DB, table string) bool {
	t.Helper()
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT to_regclass('public.' || $1) IS NOT NULL`, table).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func count(t *testing.T, ctx context.Context, db *sql.DB, from string) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func assertSQLState(t *testing.T, err error, want string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error = %v; want SQLSTATE %s", err, want)
	}
	if pgErr.Code != want {
		t.Fatalf("SQLSTATE = %s (%s); want %s", pgErr.Code, pgErr.Message, want)
	}
}
