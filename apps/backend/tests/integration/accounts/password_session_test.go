//go:build integration

package accountintegration

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
	"golang.org/x/crypto/argon2"
)

func TestPasswordSessionStoresOnlyDigest(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	salt := []byte("synthetic-salt12")
	encoding := base64.RawStdEncoding
	verifier := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" +
		encoding.EncodeToString(argon2.IDKey([]byte("fixture-password"), salt, 2, 19456, 1, 32))
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES (gen_random_uuid(), 'member@example.test', 'Member', 'member', 'active', $1, now())`, verifier); err != nil {
		t.Fatal(err)
	}
	store := postgres.AccountSessions{Pool: pool}
	svc := accounts.PasswordSignIn{Store: store,
		Passwords: accounts.NewPasswords(), Tokens: accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if _, err := svc.SignIn(ctx, "member@example.test", "wrong", now); !errors.Is(err, accounts.ErrSignInRejected) {
		t.Fatalf("wrong credential was not generally rejected: %v", err)
	}
	session, err := svc.SignIn(ctx, "Member@example.test", "fixture-password", now)
	if err != nil {
		t.Fatal(err)
	}
	if session.Account.Email != "member@example.test" {
		t.Fatalf("session email = %q, want the canonical account email", session.Account.Email)
	}
	var stored []byte
	var expires time.Time
	if err := db.QueryRowContext(ctx, `SELECT token_digest, expires_at FROM refresh_tokens`).Scan(&stored, &expires); err != nil {
		t.Fatal(err)
	}
	var grants int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants`).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(session.RefreshToken))
	if grants != 1 || !bytes.Equal(stored, digest[:]) || !expires.Equal(now.Add(7*24*time.Hour)) {
		t.Fatal("unexpected persisted session count, digest, or deadline")
	}
	refresh := accounts.RefreshSessions{Store: store, Tokens: svc.Tokens}
	renewed, err := refresh.Renew(ctx, session.RefreshToken, now.Add(24*time.Hour))
	if err != nil || !renewed.RefreshExpiresAt.Equal(expires) || renewed.RefreshToken == session.RefreshToken {
		t.Fatal("renewal must replace the credential and retain the family deadline")
	}
	if _, err := refresh.Renew(ctx, renewed.RefreshToken, expires); !errors.Is(err, accounts.ErrRenewalRejected) {
		t.Fatal("renewal at the family deadline must be rejected")
	}
}

func TestConcurrentRefreshReplayRevokesSessionFamily(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	salt := []byte("synthetic-salt12")
	encoding := base64.RawStdEncoding
	password := "fixture-password"
	verifier := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" +
		encoding.EncodeToString(argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32))
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES (gen_random_uuid(), 'refresh-replay@example.test', 'Refresh Replay', 'member', 'active', $1, now())`, verifier); err != nil {
		t.Fatal(err)
	}
	store := postgres.AccountSessions{Pool: pool}
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	session, err := (accounts.PasswordSignIn{Store: store, Passwords: accounts.NewPasswords(), Tokens: tokens}).SignIn(
		ctx, "refresh-replay@example.test", password, now)
	if err != nil {
		t.Fatal(err)
	}
	refresh := accounts.RefreshSessions{Store: store, Tokens: tokens}

	type renewalResult struct {
		session accounts.Session
		err     error
	}
	start := make(chan struct{})
	results := make(chan renewalResult, 2)
	var wait sync.WaitGroup
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			rotated, err := refresh.Renew(ctx, session.RefreshToken, now.Add(time.Hour))
			results <- renewalResult{session: rotated, err: err}
		}()
	}
	close(start)
	wait.Wait()
	close(results)

	var winner accounts.Session
	accepted, rejected := 0, 0
	for result := range results {
		switch {
		case result.err == nil:
			accepted++
			winner = result.session
		case errors.Is(result.err, accounts.ErrRenewalRejected):
			rejected++
		default:
			t.Fatalf("concurrent renewal returned unexpected error: %v", result.err)
		}
	}
	if accepted != 1 || rejected != 1 || winner.RefreshToken == "" {
		t.Fatalf("concurrent renewal outcomes accepted=%d rejected=%d", accepted, rejected)
	}
	if _, err := refresh.Renew(ctx, winner.RefreshToken, now.Add(2*time.Hour)); !errors.Is(err, accounts.ErrRenewalRejected) {
		t.Fatalf("successor remained usable after replay revoked its family: %v", err)
	}
	var revokedGrants int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants g
		JOIN accounts a ON a.id=g.account_id WHERE a.email=$1 AND g.revoked_at IS NOT NULL`,
		"refresh-replay@example.test").Scan(&revokedGrants); err != nil {
		t.Fatal(err)
	}
	if revokedGrants != 1 {
		t.Fatalf("revoked refresh grants = %d, want 1", revokedGrants)
	}
}
