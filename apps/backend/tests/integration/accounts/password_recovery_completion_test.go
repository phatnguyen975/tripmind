//go:build integration

package accountintegration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
	"golang.org/x/crypto/argon2"
)

func TestPasswordRecoveryCompletionRevokesSessionsAndOtherLinks(t *testing.T) {
	for _, role := range []string{accounts.RoleMember, accounts.RoleBusiness} {
		t.Run(role, func(t *testing.T) { testPasswordRecoveryCompletionRevokesSessionsAndOtherLinks(t, role) })
	}
}

func testPasswordRecoveryCompletionRevokesSessionsAndOtherLinks(t *testing.T, role string) {
	t.Helper()
	ctx, db, sessions, store, tokens, now, oldHash, session := setupRecoverySession(t, "reset@example.test", role)
	delivery := &passwordRecoveryCapture{}
	request := accounts.PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}
	if _, err := request.Request(ctx, "reset@example.test", now); err != nil {
		t.Fatal(err)
	}
	link, err := url.Parse(delivery.link)
	if err != nil {
		t.Fatal(err)
	}
	token := link.Query().Get("token")
	if token == "" {
		t.Fatal("recovery email did not contain a token")
	}
	otherToken := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x7a}, 32))
	otherDigest := sha256.Sum256([]byte(otherToken))
	if _, err := db.ExecContext(ctx, `INSERT INTO member_password_recovery_challenges (token_digest,account_id,created_at,expires_at)
		VALUES ($1,(SELECT id FROM accounts WHERE email='reset@example.test'),$2::timestamptz,$2::timestamptz + interval '30 minutes')`, otherDigest[:], now); err != nil {
		t.Fatal(err)
	}
	completion := accounts.PasswordRecoveryCompletion{Store: store, Passwords: accounts.NewPasswords()}
	if err := completion.Complete(ctx, token, "Replacement2!", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Authorization{Tokens: tokens, Store: sessions}).Authenticate(ctx, session.AccessToken, now.Add(2*time.Minute)); !errors.Is(err, accounts.ErrInvalidAccessToken) {
		t.Fatalf("pre-reset access token error = %v", err)
	}
	if _, err := (accounts.RefreshSessions{Store: sessions, Tokens: tokens}).Renew(ctx, session.RefreshToken, now.Add(2*time.Minute)); !errors.Is(err, accounts.ErrRenewalRejected) {
		t.Fatalf("pre-reset refresh token error = %v", err)
	}
	if _, err := (accounts.PasswordSignIn{Store: sessions, Passwords: accounts.NewPasswords(), Tokens: tokens}).SignIn(ctx, "reset@example.test", "OldPassword1!", now.Add(2*time.Minute)); !errors.Is(err, accounts.ErrSignInRejected) {
		t.Fatalf("old password sign-in error = %v", err)
	}
	replacementSession, err := (accounts.PasswordSignIn{Store: sessions, Passwords: accounts.NewPasswords(), Tokens: tokens}).SignIn(ctx, "reset@example.test", "Replacement2!", now.Add(2*time.Minute))
	if err != nil || replacementSession.Account.Role != role {
		t.Fatalf("replacement password sign-in role=%q, error=%v", replacementSession.Account.Role, err)
	}
	var storedHash string
	var authVersion int64
	var consumed, revoked int
	if err := db.QueryRowContext(ctx, `SELECT password_hash,auth_version FROM accounts WHERE email='reset@example.test'`).Scan(&storedHash, &authVersion); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE consumed_at IS NOT NULL),count(*) FILTER (WHERE revoked_at IS NOT NULL)
		FROM member_password_recovery_challenges`).Scan(&consumed, &revoked); err != nil {
		t.Fatal(err)
	}
	if storedHash == oldHash || authVersion != 2 || consumed != 1 || revoked != 1 {
		t.Fatalf("reset state hashChanged=%t authVersion=%d consumed=%d revoked=%d", storedHash != oldHash, authVersion, consumed, revoked)
	}
}

func TestConcurrentPasswordRecoveryCompletionHasOneWinner(t *testing.T) {
	ctx, db, sessions, store, tokens, now, _, _ := setupRecoverySession(t, "reset-race@example.test", accounts.RoleMember)
	delivery := &passwordRecoveryCapture{}
	if _, err := (accounts.PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}).Request(ctx, "reset-race@example.test", now); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(delivery.link)
	if err != nil {
		t.Fatal(err)
	}
	token := parsed.Query().Get("token")
	start := make(chan struct{})
	type result struct {
		password string
		err      error
	}
	results := make(chan result, 2)
	var wait sync.WaitGroup
	for _, password := range []string{"WinnerOne2!", "WinnerTwo3!"} {
		wait.Add(1)
		go func(password string) {
			defer wait.Done()
			<-start
			service := accounts.PasswordRecoveryCompletion{Store: store, Passwords: accounts.NewPasswords()}
			results <- result{password: password, err: service.Complete(ctx, token, password, now.Add(time.Minute))}
		}(password)
	}
	close(start)
	wait.Wait()
	close(results)
	wins, rejected := 0, 0
	var winningPassword, rejectedPassword string
	for result := range results {
		switch {
		case result.err == nil:
			wins++
			winningPassword = result.password
		case errors.Is(result.err, accounts.ErrPasswordRecoveryRejected):
			rejected++
			rejectedPassword = result.password
		default:
			t.Fatalf("unexpected concurrent completion error: %v", result.err)
		}
	}
	if wins != 1 || rejected != 1 {
		t.Fatalf("concurrent outcomes winners=%d rejected=%d", wins, rejected)
	}
	var version int64
	if err := db.QueryRowContext(ctx, `SELECT auth_version FROM accounts WHERE email='reset-race@example.test'`).Scan(&version); err != nil || version != 2 {
		t.Fatalf("auth version=%d err=%v", version, err)
	}
	signIn := accounts.PasswordSignIn{Store: sessions, Passwords: accounts.NewPasswords(), Tokens: tokens}
	if _, err := signIn.SignIn(ctx, "reset-race@example.test", winningPassword, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("winning password was not installed: %v", err)
	}
	if _, err := signIn.SignIn(ctx, "reset-race@example.test", rejectedPassword, now.Add(2*time.Minute)); !errors.Is(err, accounts.ErrSignInRejected) {
		t.Fatalf("losing password sign-in error = %v", err)
	}
}

func TestPasswordRecoveryVersusRefreshRevokesAnyRotatedCredential(t *testing.T) {
	ctx, db, sessions, store, tokens, now, _, session := setupRecoverySession(t, "reset-refresh-race@example.test", accounts.RoleMember)
	delivery := &passwordRecoveryCapture{}
	if _, err := (accounts.PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}).Request(ctx, "reset-refresh-race@example.test", now); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(delivery.link)
	if err != nil {
		t.Fatal(err)
	}
	completion := accounts.PasswordRecoveryCompletion{Store: store, Passwords: accounts.NewPasswords()}
	refresh := accounts.RefreshSessions{Store: sessions, Tokens: tokens}
	start := make(chan struct{})
	completionResult := make(chan error, 1)
	refreshResult := make(chan struct {
		session accounts.Session
		err     error
	}, 1)
	go func() {
		<-start
		completionResult <- completion.Complete(ctx, parsed.Query().Get("token"), "Replacement2!", now.Add(time.Minute))
	}()
	go func() {
		<-start
		rotated, err := refresh.Renew(ctx, session.RefreshToken, now.Add(time.Minute))
		refreshResult <- struct {
			session accounts.Session
			err     error
		}{session: rotated, err: err}
	}()
	close(start)
	if err := <-completionResult; err != nil {
		t.Fatalf("password recovery completion: %v", err)
	}
	rotated := <-refreshResult
	if rotated.err != nil && !errors.Is(rotated.err, accounts.ErrRenewalRejected) {
		t.Fatalf("concurrent refresh error = %v", rotated.err)
	}
	if _, err := refresh.Renew(ctx, session.RefreshToken, now.Add(2*time.Minute)); !errors.Is(err, accounts.ErrRenewalRejected) {
		t.Fatalf("original refresh credential remained usable: %v", err)
	}
	if rotated.err == nil {
		if _, err := refresh.Renew(ctx, rotated.session.RefreshToken, now.Add(2*time.Minute)); !errors.Is(err, accounts.ErrRenewalRejected) {
			t.Fatalf("rotated refresh credential remained usable: %v", err)
		}
	}
	var activeGrants int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id = $1 AND revoked_at IS NULL`, session.Account.ID).Scan(&activeGrants); err != nil || activeGrants != 0 {
		t.Fatalf("active refresh grants after recovery race=%d err=%v", activeGrants, err)
	}
}

func TestPasswordRecoveryCompletionRollsBackWhenSessionRevocationFails(t *testing.T) {
	ctx, db, _, store, _, now, oldHash, _ := setupRecoverySession(t, "reset-rollback@example.test", accounts.RoleMember)
	delivery := &passwordRecoveryCapture{}
	if _, err := (accounts.PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}).Request(ctx, "reset-rollback@example.test", now); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(delivery.link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE FUNCTION reject_recovery_grant_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'synthetic revocation failure'; END $$;
		CREATE TRIGGER reject_recovery_grant_revocation BEFORE UPDATE ON refresh_grants
		FOR EACH ROW EXECUTE FUNCTION reject_recovery_grant_revocation()`); err != nil {
		t.Fatal(err)
	}
	completionErr := (accounts.PasswordRecoveryCompletion{Store: store, Passwords: accounts.NewPasswords()}).Complete(ctx, parsed.Query().Get("token"), "Replacement2!", now.Add(time.Minute))
	if completionErr == nil || errors.Is(completionErr, accounts.ErrPasswordRecoveryRejected) {
		t.Fatalf("transaction failure returned %v", completionErr)
	}
	if _, err := db.ExecContext(ctx, `DROP TRIGGER reject_recovery_grant_revocation ON refresh_grants;
		DROP FUNCTION reject_recovery_grant_revocation()`); err != nil {
		t.Fatal(err)
	}
	var hash string
	var version int64
	var consumed int
	var revoked int
	if err := db.QueryRowContext(ctx, `SELECT password_hash,auth_version FROM accounts WHERE email='reset-rollback@example.test'`).Scan(&hash, &version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM member_password_recovery_challenges WHERE consumed_at IS NOT NULL`).Scan(&consumed); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE revoked_at IS NOT NULL`).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if hash != oldHash || version != 1 || consumed != 0 || revoked != 0 {
		t.Fatalf("rollback changed state: hash same=%t version=%d consumed=%d revoked=%d", hash == oldHash, version, consumed, revoked)
	}
}

func TestPasswordRecoveryRechecksEligibilityBeforeCommit(t *testing.T) {
	ctx, db, _, store, _, now, oldHash, _ := setupRecoverySession(t, "reset-suspended@example.test", accounts.RoleBusiness)
	delivery := &passwordRecoveryCapture{}
	if _, err := (accounts.PasswordRecoveryRequest{Store: store, Delivery: delivery, WebOrigin: "https://tripmind.example"}).Request(ctx, "reset-suspended@example.test", now); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(delivery.link)
	if err != nil {
		t.Fatal(err)
	}
	service := accounts.PasswordRecoveryCompletion{
		Store: store,
		Passwords: suspendingRecoveryHasher{
			db: db, email: "reset-suspended@example.test",
		},
	}
	err = service.Complete(ctx, parsed.Query().Get("token"), "Replacement2!", now.Add(time.Minute))
	if !errors.Is(err, accounts.ErrPasswordRecoveryRejected) {
		t.Fatalf("completion after suspension error = %v", err)
	}
	var status, hash string
	var version int64
	if err := db.QueryRowContext(ctx, `SELECT status,password_hash,auth_version FROM accounts WHERE email='reset-suspended@example.test'`).Scan(&status, &hash, &version); err != nil {
		t.Fatal(err)
	}
	var consumed, revoked, revokedGrants int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE consumed_at IS NOT NULL),count(*) FILTER (WHERE revoked_at IS NOT NULL)
		FROM member_password_recovery_challenges`).Scan(&consumed, &revoked); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE revoked_at IS NOT NULL`).Scan(&revokedGrants); err != nil {
		t.Fatal(err)
	}
	if status != accounts.StatusSuspended || hash != oldHash || version != 1 || consumed != 0 || revoked != 0 || revokedGrants != 0 {
		t.Fatalf("ineligible completion changed state: status=%q hashSame=%t version=%d consumed=%d revoked=%d revokedGrants=%d", status, hash == oldHash, version, consumed, revoked, revokedGrants)
	}
}

type suspendingRecoveryHasher struct {
	db    *sql.DB
	email string
}

func (h suspendingRecoveryHasher) Hash(ctx context.Context, _ string) (string, error) {
	if _, err := h.db.ExecContext(ctx, `UPDATE accounts SET status='suspended' WHERE email=$1`, h.email); err != nil {
		return "", err
	}
	return "replacement-hash", nil
}

func setupRecoverySession(t *testing.T, email, role string) (context.Context, *sql.DB, postgres.AccountSessions, postgres.PasswordRecoveryRequests, accounts.AccessTokens, time.Time, string, accounts.Session) {
	t.Helper()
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
	oldPassword := "OldPassword1!"
	oldHash := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(argon2.IDKey([]byte(oldPassword), salt, 2, 19456, 1, 32))
	if _, err := db.ExecContext(ctx, `INSERT INTO accounts (id,email,display_name,role,status,password_hash,activated_at)
		VALUES (gen_random_uuid(),$1,'Recovery Account',$2,'active',$3,now())`, email, role, oldHash); err != nil {
		t.Fatal(err)
	}
	store := postgres.PasswordRecoveryRequests{Pool: pool}
	sessions := postgres.AccountSessions{Pool: pool}
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))
	now := time.Date(2030, 2, 3, 4, 5, 6, 0, time.UTC)
	session, err := (accounts.PasswordSignIn{Store: sessions, Passwords: accounts.NewPasswords(), Tokens: tokens}).SignIn(ctx, email, oldPassword, now)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, db, sessions, store, tokens, now, oldHash, session
}
