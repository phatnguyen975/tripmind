//go:build integration

package accountintegration

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestGoogleIdentitySchema(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	const member = "00000000-0000-0000-0000-000000000060"
	const other = "00000000-0000-0000-0000-000000000061"
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts
		(id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'google-schema@example.test', 'Google Schema', 'member', 'active', 'hash', now()),
		       ($2, 'google-schema-other@example.test', 'Google Schema Other', 'member', 'active', 'hash', now())`, member, other); err != nil {
		t.Fatal(err)
	}

	const identity = `INSERT INTO account_identities (provider_key, provider_subject, account_id, linked_at)
		VALUES ('google', 'subject-1', '` + member + `', now())`
	if _, err := db.ExecContext(ctx, identity); err != nil {
		t.Fatalf("insert identity: %v", err)
	}
	assertAccountSQLState(t, db, identity, "23505")
	assertAccountSQLState(t, db, `INSERT INTO account_identities (provider_key, provider_subject, account_id, linked_at)
		VALUES ('google', 'subject-2', '`+member+`', now())`, "23505")
	assertAccountSQLState(t, db, `INSERT INTO account_identities (provider_key, provider_subject, account_id, linked_at)
		VALUES ('Google', 'subject-3', '`+other+`', now())`, "23514")
	assertAccountSQLState(t, db, `INSERT INTO account_identities (provider_key, provider_subject, account_id, linked_at)
		VALUES ('google', '', '`+other+`', now())`, "23514")
	assertAccountSQLState(t, db, `INSERT INTO account_identities (provider_key, provider_subject, account_id, linked_at)
		VALUES ('google', 'subject-4', gen_random_uuid(), now())`, "23503")

	const attempt = `INSERT INTO google_sign_in_attempts
		(attempt_digest, nonce_digest, created_at, expires_at)
		VALUES (sha256('attempt'::bytea), sha256('nonce'::bytea), now(), now() + interval '5 minutes')`
	if _, err := db.ExecContext(ctx, attempt); err != nil {
		t.Fatalf("insert attempt: %v", err)
	}
	assertAccountSQLState(t, db, attempt, "23505")
	assertAccountSQLState(t, db, `UPDATE google_sign_in_attempts SET expires_at = created_at`, "23514")
	assertAccountSQLState(t, db, `UPDATE google_sign_in_attempts SET nonce_digest = 'short'::bytea`, "23514")
	assertAccountSQLState(t, db, `UPDATE google_sign_in_attempts SET attempt_digest = 'short'::bytea`, "23514")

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
	if _, err := migrations.Down(ctx); err == nil {
		t.Fatal("rollback accepted retained Google identity data")
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM account_identities"); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Down(ctx); err == nil {
		t.Fatal("rollback accepted retained Google attempt data")
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM google_sign_in_attempts"); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Down(ctx); err != nil {
		t.Fatalf("remove empty Google identity schema: %v", err)
	}
}

func TestGooglePersistence(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	const member = "00000000-0000-0000-0000-000000000062"
	const other = "00000000-0000-0000-0000-000000000063"
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts
		(id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'google-store@example.test', 'Google Store', 'member', 'active', 'hash', now()),
		       ($2, 'google-store-other@example.test', 'Google Store Other', 'member', 'active', 'hash', now())`, member, other); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := postgres.AccountGoogle{Pool: pool}

	now := time.Date(2030, 5, 6, 7, 8, 9, 0, time.UTC)
	live := accounts.GoogleAttempt{
		AttemptDigest: testDigest(0x21), NonceDigest: testDigest(0x22),
		CreatedAt: now, ExpiresAt: now.Add(5 * time.Minute),
	}
	if err := store.IssueGoogleAttempt(ctx, live); err != nil {
		t.Fatalf("issue live attempt: %v", err)
	}
	expired := accounts.GoogleAttempt{
		AttemptDigest: testDigest(0x23), NonceDigest: testDigest(0x24),
		CreatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(-time.Minute),
	}
	if err := store.IssueGoogleAttempt(ctx, expired); err != nil {
		t.Fatalf("issue expired attempt: %v", err)
	}
	found, ok, err := store.FindGoogleAttempt(ctx, live.AttemptDigest)
	if err != nil || !ok || found.NonceDigest != live.NonceDigest || found.ConsumedAt != nil ||
		!found.CreatedAt.Equal(now) || !found.ExpiresAt.Equal(live.ExpiresAt) {
		t.Fatalf("found attempt = %#v, ok=%t, err=%v", found, ok, err)
	}
	if _, ok, err := store.FindGoogleAttempt(ctx, testDigest(0x2f)); err != nil || ok {
		t.Fatalf("unknown attempt ok=%t err=%v", ok, err)
	}
	err = store.WithGoogleTransaction(ctx, func(tx accounts.GoogleTransaction) error {
		consumed, err := tx.ConsumeGoogleAttempt(ctx, live.AttemptDigest, testDigest(0x30), now)
		if err != nil {
			return err
		}
		if consumed {
			t.Error("attempt was consumed with a different nonce")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	consumed := 0
	err = store.WithGoogleTransaction(ctx, func(tx accounts.GoogleTransaction) error {
		ok, err := tx.ConsumeGoogleAttempt(ctx, live.AttemptDigest, live.NonceDigest, now)
		if err != nil {
			return err
		}
		if !ok {
			t.Error("live attempt was not consumed")
		}
		consumed++
		ok, err = tx.ConsumeGoogleAttempt(ctx, live.AttemptDigest, live.NonceDigest, now)
		if err != nil {
			return err
		}
		if ok {
			t.Error("attempt was consumed twice")
		}
		ok, err = tx.ConsumeGoogleAttempt(ctx, expired.AttemptDigest, expired.NonceDigest, now)
		if err != nil {
			return err
		}
		if ok {
			t.Error("expired attempt was consumed")
		}
		return nil
	})
	if err != nil || consumed != 1 {
		t.Fatalf("consume transaction err=%v consumed=%d", err, consumed)
	}

	err = store.WithGoogleTransaction(ctx, func(tx accounts.GoogleTransaction) error {
		_, err := tx.FindGoogleIdentity(ctx, "subject-unknown")
		if !errors.Is(err, accounts.ErrGoogleIdentityNotFound) {
			t.Errorf("unknown identity error = %v, want not found", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	bind := func(subject, accountID string) bool {
		var bound bool
		err := store.WithGoogleTransaction(ctx, func(tx accounts.GoogleTransaction) error {
			linked, err := tx.BindGoogleIdentity(ctx, subject, accountID, now)
			bound = linked
			return err
		})
		if err != nil {
			t.Fatalf("bind %s: %v", subject, err)
		}
		return bound
	}
	if !bind("subject-a", member) {
		t.Fatal("first binding was rejected")
	}
	if bind("subject-a", other) {
		t.Fatal("identity was rebound to another account")
	}
	if bind("subject-b", member) {
		t.Fatal("second identity was linked to one account")
	}
	err = store.WithGoogleTransaction(ctx, func(tx accounts.GoogleTransaction) error {
		identity, err := tx.FindGoogleIdentity(ctx, "subject-a")
		if err != nil {
			return err
		}
		if identity.AccountID != member || identity.ProviderKey != accounts.GoogleProviderKey || identity.Subject != "subject-a" {
			t.Errorf("resolved identity = %#v", identity)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	concurrent := testDigest(0x25)
	concurrentAttempt := accounts.GoogleAttempt{
		AttemptDigest: concurrent, NonceDigest: testDigest(0x26),
		CreatedAt: now, ExpiresAt: now.Add(5 * time.Minute),
	}
	if err := store.IssueGoogleAttempt(ctx, concurrentAttempt); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan bool, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var ok bool
			err := store.WithGoogleTransaction(ctx, func(tx accounts.GoogleTransaction) error {
				var err error
				ok, err = tx.ConsumeGoogleAttempt(ctx, concurrent, concurrentAttempt.NonceDigest, now)
				return err
			})
			if err != nil {
				t.Errorf("concurrent consume: %v", err)
			}
			results <- ok
		}()
	}
	wg.Wait()
	close(results)
	winners := 0
	for ok := range results {
		if ok {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("concurrent attempt consumers = %d, want 1", winners)
	}

	for _, expected := range []int{1, 0} {
		deleted, err := store.PurgeExpiredGoogleAttempts(ctx, now, 1)
		if err != nil || deleted != expected {
			t.Fatalf("purge deleted=%d err=%v, want %d", deleted, err, expected)
		}
	}
	var remaining int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM google_sign_in_attempts").Scan(&remaining); err != nil || remaining != 2 {
		t.Fatalf("remaining attempts = %d, err = %v", remaining, err)
	}
	if deleted, err := store.PurgeExpiredGoogleAttempts(ctx, now, 0); err == nil || deleted != 0 {
		t.Fatalf("out-of-range purge deleted=%d err=%v", deleted, err)
	}
}

func testDigest(fill byte) [32]byte {
	var digest [32]byte
	for i := range digest {
		digest[i] = fill
	}
	return digest
}
