//go:build integration

package publishingintegration

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
)

// publishingVersion is the migration number of FEAT-012's single publishing
// schema.
const publishingVersion = 12

// publishingTables are the tables the publishing migration creates.
var publishingTables = []string{"posts", "post_revisions", "post_likes", "post_comments"}

// Synthetic identities. Lan and Minh are members, Saigon Bites a business
// account and An an administrator.
const (
	lanID    = "00000000-0000-0000-0000-0000000000a1"
	minhID   = "00000000-0000-0000-0000-0000000000a2"
	bitesID  = "00000000-0000-0000-0000-0000000000a3"
	anID     = "00000000-0000-0000-0000-0000000000a4"
	groupID  = "00000000-0000-0000-0000-0000000000b1"
	postOne  = "00000000-0000-0000-0000-0000000000c1"
	postTwo  = "00000000-0000-0000-0000-0000000000c2"
	postBase = "00000000-0000-0000-0000-0000000000c"
)

// seedAccount inserts an account with the role and status.
func seedAccount(t *testing.T, ctx context.Context, db *sql.DB, id, email, name, role, status string) {
	t.Helper()
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, $2, $3, $4, $5, 'hash', now())`, id, email, name, role, status)
}

// seedAccounts inserts Lan, Minh, Saigon Bites and An.
func seedAccounts(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	seedAccount(t, ctx, db, lanID, "lan@example.test", "Lan", "member", "active")
	seedAccount(t, ctx, db, minhID, "minh@example.test", "Minh", "member", "active")
	seedAccount(t, ctx, db, bitesID, "bites@example.test", "Saigon Bites", "business", "active")
	seedAccount(t, ctx, db, anID, "an@example.test", "An", "admin", "active")
}

func mustExec(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatalf("%s: %v", strings.Join(strings.Fields(query), " "), err)
	}
}

// mustExecTx runs statements in one transaction so deferred constraints are
// checked once, at commit.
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

func count(t *testing.T, ctx context.Context, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func mustVersion(t *testing.T, ctx context.Context, migrations *goose.Provider) int64 {
	t.Helper()
	version, err := migrations.GetDBVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return version
}

// requireState fails unless err is a PostgreSQL error with the SQLSTATE and,
// when given, the constraint or index name. A missing relation is therefore
// never mistaken for a rejected row.
func requireState(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error = %v; want SQLSTATE %s on %q", err, code, constraint)
	}
	if pgErr.Code != code || (constraint != "" && pgErr.ConstraintName != constraint) {
		t.Fatalf("SQLSTATE = %s on %q (%s); want %s on %q", pgErr.Code, pgErr.ConstraintName, pgErr.Message, code, constraint)
	}
}

// insertMoment commits a published moment and its revision 1 in one
// transaction, as a publish does, and returns the first error.
func insertMoment(ctx context.Context, db *sql.DB, id, author, key string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
		VALUES ($1, $2, 'moment', 1, 'published', '2026-12-09 02:00:00+00', '2026-12-09 02:00:00+00', $3::text, sha256(convert_to($3::text, 'UTF8')))`, id, author, key); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO post_revisions (post_id, revision_no, content, submitted_at)
		VALUES ($1, 1, '{"type":"doc","content":[]}', '2026-12-09 02:00:00+00')`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func mustInsertMoment(t *testing.T, ctx context.Context, db *sql.DB, id, author, key string) {
	t.Helper()
	if err := insertMoment(ctx, db, id, author, key); err != nil {
		t.Fatalf("publish moment %s: %v", id, err)
	}
}
