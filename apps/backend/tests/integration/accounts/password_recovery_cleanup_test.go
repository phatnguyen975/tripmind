//go:build integration

package accountintegration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestPasswordRecoveryCleanupPurgesExpiredChallengesInBoundedBatches(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	accountID := "00000000-0000-0000-0000-000000000040"
	insertCleanupAccount(t, ctx, db, accountID)
	cutoff := time.Date(2030, 4, 5, 6, 7, 8, 0, time.UTC)
	purgedToken := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x10}, 32))
	purgedDigest := sha256.Sum256([]byte(purgedToken))
	seedRecoveryCleanupChallenge(t, ctx, db, accountID, purgedDigest[:], cutoff.Add(-time.Hour), cutoff, nil, nil)
	seedRecoveryCleanupChallenge(t, ctx, db, accountID, cleanupDigest(0x11), cutoff.Add(-time.Hour), cutoff.Add(-time.Minute), ptrTime(cutoff.Add(-time.Minute)), nil)
	seedRecoveryCleanupChallenge(t, ctx, db, accountID, cleanupDigest(0x12), cutoff.Add(-time.Hour), cutoff.Add(-time.Minute), nil, ptrTime(cutoff.Add(-time.Minute)))
	seedRecoveryCleanupChallenge(t, ctx, db, accountID, cleanupDigest(0x13), cutoff.Add(-time.Minute), cutoff.Add(time.Minute), nil, nil)

	cleaner := postgres.PasswordRecoveryChallengeCleaner{Pool: pool}
	for _, expectedDeleted := range []int{2, 1, 0} {
		deleted, err := cleaner.PurgeExpiredPasswordRecoveryChallenges(ctx, cutoff, 2)
		if err != nil || deleted != expectedDeleted {
			t.Fatalf("cleanup deleted=%d err=%v, want deleted=%d", deleted, err, expectedDeleted)
		}
	}
	if deleted, err := cleaner.PurgeExpiredPasswordRecoveryChallenges(ctx, cutoff, 1<<30); err == nil || deleted != 0 {
		t.Fatalf("out-of-range cleanup batch deleted=%d err=%v", deleted, err)
	}
	var remaining, expired int
	if err := db.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER (WHERE expires_at <= $1)
		FROM member_password_recovery_challenges`, cutoff).Scan(&remaining, &expired); err != nil || remaining != 1 || expired != 0 {
		t.Fatalf("remaining challenges=%d expired=%d err=%v", remaining, expired, err)
	}
	completion := accounts.PasswordRecoveryCompletion{Store: postgres.PasswordRecoveryRequests{Pool: pool}, Passwords: accounts.NewPasswords()}
	if err := completion.Complete(ctx, purgedToken, "Replacement2!", cutoff); !errors.Is(err, accounts.ErrPasswordRecoveryRejected) {
		t.Fatalf("purged token completion error=%v, want generic recovery rejection", err)
	}
}

func TestPasswordRecoveryCleanupSkipsAccountLockedByRecoveryOperation(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	firstID := "00000000-0000-0000-0000-000000000041"
	secondID := "00000000-0000-0000-0000-000000000042"
	insertCleanupAccount(t, ctx, db, firstID)
	insertCleanupAccount(t, ctx, db, secondID)
	cutoff := time.Date(2030, 4, 5, 6, 7, 8, 0, time.UTC)
	seedRecoveryCleanupChallenge(t, ctx, db, firstID, cleanupDigest(0x21), cutoff.Add(-time.Hour), cutoff.Add(-time.Minute), nil, nil)
	seedRecoveryCleanupChallenge(t, ctx, db, secondID, cleanupDigest(0x22), cutoff.Add(-time.Hour), cutoff.Add(-time.Minute), nil, nil)

	locked, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = locked.Rollback() })
	var lockedID string
	if err := locked.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id=$1 FOR UPDATE`, firstID).Scan(&lockedID); err != nil {
		t.Fatal(err)
	}
	cleaner := postgres.PasswordRecoveryChallengeCleaner{Pool: pool}
	cleanupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	deleted, err := cleaner.PurgeExpiredPasswordRecoveryChallenges(cleanupCtx, cutoff, 10)
	if err != nil || deleted != 1 {
		t.Fatalf("cleanup while first account is locked deleted=%d err=%v", deleted, err)
	}
	var remaining int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM member_password_recovery_challenges`).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("remaining challenges while account is locked=%d err=%v", remaining, err)
	}
	if err := locked.Rollback(); err != nil {
		t.Fatal(err)
	}
	deleted, err = cleaner.PurgeExpiredPasswordRecoveryChallenges(ctx, cutoff, 10)
	if err != nil || deleted != 1 {
		t.Fatalf("cleanup after account unlock deleted=%d err=%v", deleted, err)
	}
}

func TestPasswordRecoveryCleanupRollsBackFailedBatch(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	accountID := "00000000-0000-0000-0000-000000000043"
	insertCleanupAccount(t, ctx, db, accountID)
	cutoff := time.Date(2030, 4, 5, 6, 7, 8, 0, time.UTC)
	seedRecoveryCleanupChallenge(t, ctx, db, accountID, cleanupDigest(0x31), cutoff.Add(-time.Hour), cutoff.Add(-time.Minute), nil, nil)
	if _, err := db.ExecContext(ctx, `CREATE FUNCTION reject_password_recovery_cleanup() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'synthetic cleanup failure'; END $$;
		CREATE TRIGGER reject_password_recovery_cleanup BEFORE DELETE ON member_password_recovery_challenges
		FOR EACH ROW EXECUTE FUNCTION reject_password_recovery_cleanup()`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DROP TRIGGER IF EXISTS reject_password_recovery_cleanup ON member_password_recovery_challenges;
			DROP FUNCTION IF EXISTS reject_password_recovery_cleanup()`)
	}()
	cleaner := postgres.PasswordRecoveryChallengeCleaner{Pool: pool}
	if deleted, err := cleaner.PurgeExpiredPasswordRecoveryChallenges(ctx, cutoff, 10); err == nil || deleted != 0 {
		t.Fatalf("failed cleanup deleted=%d err=%v, want rollback error", deleted, err)
	}
	var remaining int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM member_password_recovery_challenges`).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("failed cleanup left %d rows, err=%v; want original row", remaining, err)
	}
}

func insertCleanupAccount(t *testing.T, ctx context.Context, db *sql.DB, id string) {
	t.Helper()
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id,email,display_name,role,status,password_hash,activated_at)
		VALUES ($1,$2,'Cleanup','member','active','existing-hash',now())`, id, id+"@example.test"); err != nil {
		t.Fatal(err)
	}
}

func seedRecoveryCleanupChallenge(t *testing.T, ctx context.Context, db *sql.DB, accountID string, digest []byte, createdAt, expiresAt time.Time, consumedAt, revokedAt *time.Time) {
	t.Helper()
	if _, err := db.ExecContext(ctx, `INSERT INTO member_password_recovery_challenges
		(token_digest,account_id,created_at,expires_at,consumed_at,revoked_at)
		VALUES ($1,$2,$3,$4,$5,$6)`, digest, accountID, createdAt, expiresAt, consumedAt, revokedAt); err != nil {
		t.Fatal(err)
	}
}

func cleanupDigest(value byte) []byte { return bytes.Repeat([]byte{value}, 32) }

func ptrTime(value time.Time) *time.Time { return &value }
