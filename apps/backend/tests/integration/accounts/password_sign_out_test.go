//go:build integration

package accountintegration

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
	"golang.org/x/crypto/argon2"
)

func TestSignOutRevokesRefreshFamily(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	salt := []byte("synthetic-salt12")
	encoding := base64.RawStdEncoding
	password := "fixture-password"
	verifier := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" +
		encoding.EncodeToString(argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32))
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES (gen_random_uuid(), 'sign-out@example.test', 'Sign Out', 'member', 'active', $1, now())`, verifier); err != nil {
		t.Fatal(err)
	}

	store := postgres.AccountSessions{Pool: pool}
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	session, err := (accounts.PasswordSignIn{Store: store, Passwords: accounts.NewPasswords(), Tokens: tokens}).
		SignIn(ctx, "sign-out@example.test", password, now)
	if err != nil {
		t.Fatal(err)
	}
	refresh := accounts.RefreshSessions{Store: store, Tokens: tokens}
	if err := refresh.SignOut(ctx, session.RefreshToken, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := refresh.Renew(ctx, session.RefreshToken, now.Add(2*time.Minute)); !errors.Is(err, accounts.ErrRenewalRejected) {
		t.Fatalf("signed-out credential renewed: %v", err)
	}
	var revoked int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants g
		JOIN accounts a ON a.id=g.account_id WHERE a.email=$1 AND g.revoked_at IS NOT NULL`,
		"sign-out@example.test").Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if revoked != 1 {
		t.Fatalf("revoked refresh grants = %d, want 1", revoked)
	}
}
