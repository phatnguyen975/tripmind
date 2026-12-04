//go:build integration

package accountintegration

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestRegistrationVerificationPostgresActivatesCreatesOneFamilyAndSignsInWithResuppliedPassword(t *testing.T) {
	ctx, database, pool, service, passwords, tokens, started, code, accountID, now := registrationVerificationHarness(t, "verify-success@example.test")
	session, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, code), now)
	if err != nil {
		t.Fatalf("activate registration: %v", err)
	}
	if session.Account.ID != accountID || session.Account.Role != "member" || session.AccessToken == "" || session.RefreshToken == "" {
		t.Fatalf("activation session = %#v", session)
	}
	var status, displayName, storedHash string
	var activatedAt *time.Time
	if err := database.QueryRowContext(ctx, `SELECT status,display_name,password_hash,activated_at FROM accounts WHERE id=$1`, accountID).
		Scan(&status, &displayName, &storedHash, &activatedAt); err != nil {
		t.Fatal(err)
	}
	if status != "active" || displayName != "Member" || activatedAt == nil || storedHash == "" || !passwords.Verify(ctx, storedHash, "Example1!") {
		t.Fatalf("activated account state=(%s,%s,%t,%t)", status, displayName, activatedAt != nil, storedHash != "")
	}
	var consumed time.Time
	var grants int
	if err := database.QueryRowContext(ctx, `SELECT consumed_at FROM member_activation_challenges WHERE account_id=$1`, accountID).Scan(&consumed); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil || grants != 1 {
		t.Fatalf("refresh families=%d err=%v", grants, err)
	}
	var storedDigest []byte
	if err := database.QueryRowContext(ctx, `SELECT token_digest FROM refresh_tokens t JOIN refresh_grants g ON g.id=t.grant_id WHERE g.account_id=$1`, accountID).Scan(&storedDigest); err != nil {
		t.Fatal(err)
	}
	refreshDigest := sha256.Sum256([]byte(session.RefreshToken))
	if !consumed.Equal(now) || len(storedDigest) != len(refreshDigest) || string(storedDigest) != string(refreshDigest[:]) {
		t.Fatalf("challenge/session persistence mismatch: consumed=%v digestMatches=%t", consumed, string(storedDigest) == string(refreshDigest[:]))
	}
	if _, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, code), now); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
		t.Fatalf("replay error = %v", err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil || grants != 1 {
		t.Fatalf("replay changed family count to %d (err=%v)", grants, err)
	}

	signedIn, err := (accounts.PasswordSignIn{Store: postgres.AccountSessions{Pool: pool}, Passwords: passwords, Tokens: tokens}).
		SignIn(ctx, "verify-success@example.test", "Example1!", now.Add(time.Minute))
	if err != nil || signedIn.Account.ID != accountID {
		t.Fatalf("sign in with password supplied at activation: session=%#v err=%v", signedIn, err)
	}
}

func TestRegistrationVerificationPostgresDurablyCountsWrongCodeAcrossChallengesAndRecoversAtWindowBoundary(t *testing.T) {
	ctx, database, _, service, _, _, started, code, accountID, now := registrationVerificationHarness(t, "verify-failures@example.test")
	oldIssuance := now.Add(-30*time.Minute + time.Second)
	if _, err := database.ExecContext(ctx, `INSERT INTO member_activation_challenges
		(id,account_id,email,code_digest,failed_attempts,created_at,expires_at,revoked_at)
		VALUES (gen_random_uuid(),$1,'verify-failures@example.test',decode(repeat('a1',32),'hex'),4,$2,$3,$3)`,
		accountID, oldIssuance, oldIssuance.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	wrong := passwordVerification(started.RegistrationRef, "999999")
	if _, err := service.Verify(ctx, wrong, now); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
		t.Fatalf("wrong code error = %v", err)
	}
	var failures int
	if err := database.QueryRowContext(ctx, `SELECT sum(failed_attempts) FROM member_activation_challenges WHERE account_id=$1`, accountID).Scan(&failures); err != nil || failures != 5 {
		t.Fatalf("persisted aggregate failures=%d err=%v", failures, err)
	}
	if _, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, code), now.Add(500*time.Millisecond)); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
		t.Fatalf("fifth failure did not block usable replacement: %v", err)
	}
	if _, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, code), now.Add(time.Second)); err != nil {
		t.Fatalf("verification after oldest issuance aged out: %v", err)
	}
	var grants int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil || grants != 1 {
		t.Fatalf("post-recovery refresh families=%d err=%v", grants, err)
	}
}

func TestRegistrationVerificationPostgresResendCannotExtendRegistrationDeadline(t *testing.T) {
	ctx, database, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := postgres.AccountRegistrations{Pool: pool}
	delivery := &registrationCapture{}
	startedAt := time.Now().UTC().Truncate(time.Microsecond).Add(-23*time.Hour - 59*time.Minute)
	started, err := integrationRegistrationStart(store, delivery).Start(ctx, registrationInput("verify-registration-deadline@example.test"), startedAt)
	if err != nil {
		t.Fatal(err)
	}
	deadline := startedAt.Add(accounts.RegistrationLifetime)
	resender := accounts.RegistrationCodeResend{
		Store: store, References: accounts.NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef")),
		Codes: accounts.NewActivationCodes([]byte("abcdef0123456789abcdef0123456789")), Delivery: delivery,
	}
	resent, err := resender.Resend(ctx, started.RegistrationRef, deadline.Add(-time.Minute))
	if err != nil || !resent.ExpiresAt.Equal(deadline) {
		t.Fatalf("resend extended the registration deadline: result=%#v err=%v", resent, err)
	}
	var accountID string
	if err := database.QueryRowContext(ctx, `SELECT id::text FROM accounts WHERE email='verify-registration-deadline@example.test'`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	service := accounts.RegistrationVerification{
		Store: store, References: accounts.NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef")),
		Codes:     accounts.NewActivationCodes([]byte("abcdef0123456789abcdef0123456789")),
		Passwords: accounts.NewPasswords(), Tokens: accounts.NewAccessTokens([]byte("0123456789abcdef0123456789abcdef")),
	}
	latestCode := delivery.codes()[1]
	if _, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, latestCode), deadline); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
		t.Fatalf("verification at registration deadline error = %v", err)
	}
	var status string
	var grants, consumed int
	if err := database.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=$1`, accountID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM member_activation_challenges WHERE account_id=$1 AND consumed_at IS NOT NULL`, accountID).Scan(&consumed); err != nil {
		t.Fatal(err)
	}
	if status != "pending_activation" || grants != 0 || consumed != 0 {
		t.Fatalf("deadline verification state status=%s grants=%d consumed=%d", status, grants, consumed)
	}
}

func TestRegistrationVerificationPostgresRejectsExpiredStaleAndIneligibleProofsWithoutGrants(t *testing.T) {
	for _, test := range []struct {
		name string
		slug string
	}{
		{name: "expired code", slug: "expired"},
		{name: "suspended account", slug: "suspended"},
		{name: "recipient mismatch", slug: "recipient"},
		{name: "challenge from previous generation", slug: "generation"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, database, _, service, _, _, started, code, accountID, now := registrationVerificationHarness(t, "verify-ineligible-"+test.slug+"@example.test")
			verifyAt := now
			switch test.name {
			case "expired code":
				verifyAt = now.Add(time.Second)
				if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET expires_at=$2 WHERE account_id=$1`, accountID, verifyAt); err != nil {
					t.Fatal(err)
				}
			case "suspended account":
				if _, err := database.ExecContext(ctx, `UPDATE accounts SET status='suspended' WHERE id=$1`, accountID); err != nil {
					t.Fatal(err)
				}
			case "recipient mismatch":
				if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET email='different@example.test' WHERE account_id=$1`, accountID); err != nil {
					t.Fatal(err)
				}
			case "challenge from previous generation":
				if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET created_at=created_at-interval '1 second' WHERE account_id=$1`, accountID); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, code), verifyAt); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
				t.Fatalf("unavailable verification error = %v", err)
			}
			var grants, failures int
			if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil {
				t.Fatal(err)
			}
			if err := database.QueryRowContext(ctx, `SELECT sum(failed_attempts) FROM member_activation_challenges WHERE account_id=$1`, accountID).Scan(&failures); err != nil {
				t.Fatal(err)
			}
			if grants != 0 || failures != 0 {
				t.Fatalf("denied request changed grants/failures=%d/%d", grants, failures)
			}
		})
	}

	t.Run("stale reference after restart", func(t *testing.T) {
		ctx, database, pool, service, _, _, started, code, accountID, now := registrationVerificationHarness(t, "verify-stale@example.test")
		store := postgres.AccountRegistrations{Pool: pool}
		restartAt := now.Add(accounts.RegistrationLifetime)
		if _, err := integrationRegistrationStart(store, &registrationCapture{}).Start(ctx, registrationInput("verify-stale@example.test"), restartAt); err != nil {
			t.Fatalf("restart expired pending member: %v", err)
		}
		if _, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, code), restartAt); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
			t.Fatalf("stale reference error = %v", err)
		}
		var status string
		var grants, currentChallenges, consumed int
		if err := database.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=$1`, accountID).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if err := database.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE revoked_at IS NULL),count(*) FILTER (WHERE consumed_at IS NOT NULL) FROM member_activation_challenges WHERE account_id=$1`, accountID).Scan(&currentChallenges, &consumed); err != nil {
			t.Fatal(err)
		}
		if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil {
			t.Fatal(err)
		}
		if status != "pending_activation" || currentChallenges != 1 || consumed != 0 || grants != 0 {
			t.Fatalf("restart/stale state=status:%s current:%d consumed:%d grants:%d", status, currentChallenges, consumed, grants)
		}
	})
}

func TestRegistrationVerificationPostgresRollsBackActivationWhenSessionPersistenceFails(t *testing.T) {
	ctx, database, _, service, _, _, started, code, accountID, now := registrationVerificationHarness(t, "verify-rollback@example.test")
	_, err := database.ExecContext(ctx, `CREATE FUNCTION reject_registration_refresh_token() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'synthetic refresh persistence failure'; END $$;
		CREATE TRIGGER reject_registration_refresh_token BEFORE INSERT ON refresh_tokens
		FOR EACH ROW EXECUTE FUNCTION reject_registration_refresh_token()`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, code), now); err == nil {
		t.Fatal("session persistence failure did not fail activation")
	}
	var status string
	var passwordHash *string
	var consumed *time.Time
	var grants int
	if err := database.QueryRowContext(ctx, `SELECT status,password_hash FROM accounts WHERE id=$1`, accountID).Scan(&status, &passwordHash); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT consumed_at FROM member_activation_challenges WHERE account_id=$1`, accountID).Scan(&consumed); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if status != "pending_activation" || passwordHash != nil || consumed != nil || grants != 0 {
		t.Fatalf("failed activation partially persisted status=%s password=%t consumed=%t grants=%d", status, passwordHash != nil, consumed != nil, grants)
	}
}

func TestRegistrationVerificationPostgresSerializesConcurrentVerificationToOneWinner(t *testing.T) {
	ctx, database, _, service, _, _, started, code, accountID, now := registrationVerificationHarness(t, "verify-race@example.test")
	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			_, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, code), now)
			results <- err
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	wins, rejected := 0, 0
	for err := range results {
		if err == nil {
			wins++
		} else if errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
			rejected++
		} else {
			t.Fatalf("unexpected concurrent verification error: %v", err)
		}
	}
	var grants, consumed int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM member_activation_challenges WHERE account_id=$1 AND consumed_at IS NOT NULL`, accountID).Scan(&consumed); err != nil {
		t.Fatal(err)
	}
	if wins != 1 || rejected != 1 || grants != 1 || consumed != 1 {
		t.Fatalf("concurrent verify wins=%d rejected=%d grants=%d consumed=%d", wins, rejected, grants, consumed)
	}
}

func TestRegistrationVerificationPostgresCompetitionWithResendPreservesOneOutcome(t *testing.T) {
	ctx, database, pool, service, _, _, started, oldCode, accountID, now := registrationVerificationHarness(t, "verify-resend-race@example.test")
	resender := accounts.RegistrationCodeResend{
		Store:      postgres.AccountRegistrations{Pool: pool},
		References: accounts.NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef")),
		Codes:      accounts.NewActivationCodes([]byte("abcdef0123456789abcdef0123456789")),
		Delivery:   &registrationCapture{},
	}
	start := make(chan struct{})
	verifyResults := make(chan error, 1)
	resendResults := make(chan error, 1)
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		<-start
		_, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, oldCode), now.Add(time.Minute))
		verifyResults <- err
	}()
	go func() {
		defer wait.Done()
		<-start
		_, err := resender.Resend(ctx, started.RegistrationRef, now.Add(time.Minute))
		resendResults <- err
	}()
	close(start)
	wait.Wait()
	verifyErr, resendErr := <-verifyResults, <-resendResults
	switch {
	case verifyErr == nil:
		if resendErr == nil || !errors.Is(resendErr, accounts.ErrInvalidRegistrationReference) {
			t.Fatalf("activation winner should make resend unavailable: %v", resendErr)
		}
	case errors.Is(verifyErr, accounts.ErrRegistrationVerificationRejected) && resendErr == nil:
		newCode := resender.Delivery.(*registrationCapture).codes()[0]
		if _, err := service.Verify(ctx, passwordVerification(started.RegistrationRef, newCode), now.Add(time.Minute)); err != nil {
			t.Fatalf("replacement code failed after resend won: %v", err)
		}
	default:
		t.Fatalf("unexpected competing results: verify=%v resend=%v", verifyErr, resendErr)
	}
	var status string
	var grants, consumed int
	if err := database.QueryRowContext(ctx, `SELECT status FROM accounts WHERE id=$1`, accountID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM refresh_grants WHERE account_id=$1`, accountID).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM member_activation_challenges WHERE account_id=$1 AND consumed_at IS NOT NULL`, accountID).Scan(&consumed); err != nil {
		t.Fatal(err)
	}
	if status != "active" || grants != 1 || consumed != 1 {
		t.Fatalf("competing operation state status=%s grants=%d consumed=%d", status, grants, consumed)
	}
}

func registrationVerificationHarness(t *testing.T, email string) (context.Context, *sql.DB, *pgxpool.Pool, accounts.RegistrationVerification, *accounts.Passwords, accounts.AccessTokens, accounts.RegistrationResult, string, string, time.Time) {
	t.Helper()
	ctx, database, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	delivery := &registrationCapture{}
	startAt := time.Now().UTC().Truncate(time.Microsecond)
	started, err := integrationRegistrationStart(postgres.AccountRegistrations{Pool: pool}, delivery).Start(ctx, registrationInput(email), startAt)
	if err != nil {
		t.Fatalf("start registration: %v", err)
	}
	var accountID string
	if err := database.QueryRowContext(ctx, `SELECT id::text FROM accounts WHERE email=$1`, email).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	passwords := accounts.NewPasswords()
	tokens := accounts.NewAccessTokens([]byte("0123456789abcdef0123456789abcdef"))
	service := accounts.RegistrationVerification{
		Store:      postgres.AccountRegistrations{Pool: pool},
		References: accounts.NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef")),
		Codes:      accounts.NewActivationCodes([]byte("abcdef0123456789abcdef0123456789")),
		Passwords:  passwords, Tokens: tokens,
	}
	codes := delivery.codes()
	if len(codes) != 1 {
		t.Fatalf("captured registration codes=%d", len(codes))
	}
	return ctx, database, pool, service, passwords, tokens, started, codes[0], accountID, startAt
}

func passwordVerification(reference, code string) accounts.RegistrationVerificationInput {
	return accounts.RegistrationVerificationInput{RegistrationRef: reference, Code: code, Password: "Example1!"}
}
