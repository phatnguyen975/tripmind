//go:build integration

package accountintegration

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestAccountSchema(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	verifyAccountConstraints(t, ctx, db)
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty business invitation schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty planning schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty place activity schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty travel group schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty Google identity schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty administrator setup schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty password recovery schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty registration schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err == nil {
		t.Fatal("rollback accepted a populated account schema")
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM accounts").Scan(&count); err != nil || count != 1 {
		t.Fatalf("accounts after refused rollback = %d, err = %v", count, err)
	}
}

func TestPasswordRecoverySchema(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	const account = `INSERT INTO accounts (id,email,display_name,role,status,password_hash,activated_at)
		VALUES ('00000000-0000-0000-0000-000000000010','recovery@example.test','Member','member','active','hash',now())`
	if _, err := db.ExecContext(ctx, account); err != nil {
		t.Fatal(err)
	}
	const challenge = `INSERT INTO member_password_recovery_challenges (token_digest,account_id,created_at,expires_at)
		VALUES (sha256('recovery-token'::bytea),'00000000-0000-0000-0000-000000000010',now(),now()+interval '30 minutes')`
	if _, err := db.ExecContext(ctx, challenge); err != nil {
		t.Fatalf("insert recovery challenge: %v", err)
	}
	for _, stmt := range []string{
		"UPDATE member_password_recovery_challenges SET token_digest = 'short'::bytea",
		"UPDATE member_password_recovery_challenges SET expires_at = created_at",
		"UPDATE member_password_recovery_challenges SET consumed_at = now(), revoked_at = now()",
	} {
		assertAccountSQLState(t, db, stmt, "23514")
	}
	assertAccountSQLState(t, db, "UPDATE member_password_recovery_challenges SET account_id = gen_random_uuid()", "23503")
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty business invitation schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty planning schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty place activity schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty travel group schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty Google identity schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty administrator setup schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err == nil {
		t.Fatal("rollback accepted retained password recovery evidence")
	}
}

func TestPendingRegistrationSchema(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := db.ExecContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, registration_started_at)
		VALUES ('00000000-0000-0000-0000-000000000001', 'pending@example.test', 'Pending', 'member', 'pending_activation', now())`)
	if err != nil {
		t.Fatalf("insert registration generation: %v", err)
	}
	const challenge = `INSERT INTO member_activation_challenges
		(id, account_id, email, code_digest, created_at, expires_at)
		VALUES (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', 'pending@example.test',
		sha256('synthetic'::bytea), now(), now() + interval '10 minutes')`
	if _, err := db.ExecContext(ctx, challenge); err != nil {
		t.Fatalf("insert challenge: %v", err)
	}
	assertAccountSQLState(t, db, challenge, "23505")
	assertAccountSQLState(t, db, "UPDATE member_activation_challenges SET failed_attempts = -1", "23514")
	assertAccountSQLState(t, db, "UPDATE member_activation_challenges SET consumed_at = now(), revoked_at = now()", "23514")
	assertAccountSQLState(t, db, "UPDATE member_activation_challenges SET expires_at = created_at", "23514")
	assertAccountSQLState(t, db, "UPDATE member_activation_challenges SET email = 'Pending@example.test'", "23514")
	assertAccountSQLState(t, db, "UPDATE member_activation_challenges SET code_digest = 'short'::bytea", "23514")
	assertAccountSQLState(t, db, "UPDATE member_activation_challenges SET account_id = gen_random_uuid()", "23503")
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty business invitation schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty planning schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty place activity schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty travel group schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty Google identity schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty administrator setup schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty password recovery schema: %v", err)
	}
	if _, err := migrations.Down(ctx); err == nil {
		t.Fatal("rollback accepted populated registration schema")
	}
	if _, err := db.ExecContext(ctx, "UPDATE member_activation_challenges SET revoked_at = now()"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, challenge); err != nil {
		t.Fatalf("replacement retains closed challenge: %v", err)
	}
	var history int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM member_activation_challenges").Scan(&history); err != nil || history != 2 {
		t.Fatalf("retained challenge history = %d, err = %v", history, err)
	}
}

func TestPendingRegistrationUpgradePreservesSessions(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.UpTo(ctx, 2); err != nil {
		t.Fatal(err)
	}
	_, err := db.ExecContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES ('00000000-0000-0000-0000-000000000002', 'active@example.test', 'Active', 'member', 'active', 'existing-hash', now());
		INSERT INTO refresh_grants (id, account_id, expires_at)
		VALUES ('00000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000002', now() + interval '1 day');
		INSERT INTO refresh_tokens (token_digest, grant_id, expires_at)
		VALUES (sha256('existing'::bytea), '00000000-0000-0000-0000-000000000003', now() + interval '1 day')`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	err = db.QueryRowContext(ctx, `SELECT count(*) FROM accounts a JOIN refresh_grants g ON g.account_id = a.id
		JOIN refresh_tokens t ON t.grant_id = g.id WHERE a.password_hash = 'existing-hash' AND a.registration_started_at IS NULL`).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("preserved account and session count = %d, err = %v", count, err)
	}
}

func TestAccountSchemaUpgradePreservesActivePlanningRelease(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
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
