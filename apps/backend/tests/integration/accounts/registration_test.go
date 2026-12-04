//go:build integration

package accountintegration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestRegistrationPostgresTransactions(t *testing.T) {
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
	service := integrationRegistrationStart(store, delivery)
	now := time.Now().UTC().Truncate(time.Microsecond)
	delivery.checkCommitted = func() error {
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM member_activation_challenges c
			JOIN accounts a ON a.id = c.account_id WHERE a.email = 'member@example.test'`).Scan(&count); err != nil {
			return err
		}
		if count != 1 {
			return errors.New("registration challenge was not committed before provider handoff")
		}
		return nil
	}

	first, err := service.Start(ctx, registrationInput("Member@Example.Test"), now)
	if err != nil {
		t.Fatalf("start fresh registration: %v", err)
	}
	if first.Delivery != "queued" || len(delivery.codes()) != 1 {
		t.Fatalf("first response/delivery = %#v / %d sends", first, len(delivery.codes()))
	}
	var accountID, displayName, role, status string
	var passwordHash *string
	var startedAt time.Time
	err = database.QueryRowContext(ctx, `SELECT id::text, display_name, role, status, password_hash, registration_started_at
		FROM accounts WHERE email = 'member@example.test'`).Scan(&accountID, &displayName, &role, &status, &passwordHash, &startedAt)
	if err != nil {
		t.Fatal(err)
	}
	if displayName != "Member" || role != "member" || status != "pending_activation" || passwordHash != nil || !startedAt.Equal(now) {
		t.Fatalf("persisted pending account = (%q, %q, %q, %v, %s)", displayName, role, status, passwordHash, startedAt)
	}
	var storedEmail string
	var digest []byte
	var challengeCount int
	err = database.QueryRowContext(ctx, `SELECT email, code_digest FROM member_activation_challenges WHERE account_id = $1`, accountID).Scan(&storedEmail, &digest)
	if err != nil {
		t.Fatal(err)
	}
	if storedEmail != "member@example.test" || len(digest) != 32 {
		t.Fatalf("stored challenge recipient/digest length = %q/%d", storedEmail, len(digest))
	}
	if err := database.QueryRowContext(ctx, "SELECT count(*) FROM refresh_grants WHERE account_id = $1", accountID).Scan(&challengeCount); err != nil || challengeCount != 0 {
		t.Fatalf("pending registration has a session grant: count=%d err=%v", challengeCount, err)
	}

	if result, err := service.Start(ctx, registrationInput("member@example.test"), now.Add(time.Second)); !errors.Is(err, accounts.ErrRegistrationUnavailable) || result != (accounts.RegistrationResult{}) {
		t.Fatalf("duplicate canonical address result = %#v, %v", result, err)
	}
	if _, err := database.ExecContext(ctx, `UPDATE accounts SET status = 'active', activated_at = now(), password_hash = 'established-verifier'
		WHERE id = $1`, accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Start(ctx, registrationInput("member@example.test"), now.Add(2*time.Second)); !errors.Is(err, accounts.ErrRegistrationUnavailable) {
		t.Fatalf("active account did not receive generic conflict: %v", err)
	}
	if _, err := database.ExecContext(ctx, "UPDATE accounts SET status = 'suspended' WHERE id = $1", accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Start(ctx, registrationInput("member@example.test"), now.Add(3*time.Second)); !errors.Is(err, accounts.ErrRegistrationUnavailable) {
		t.Fatalf("suspended account did not receive generic conflict: %v", err)
	}
	var ownerCount int
	var persistedHash string
	if err := database.QueryRowContext(ctx, "SELECT count(*), min(password_hash) FROM accounts WHERE email = 'member@example.test'").Scan(&ownerCount, &persistedHash); err != nil {
		t.Fatal(err)
	}
	if ownerCount != 1 || persistedHash != "established-verifier" {
		t.Fatalf("existing owner or credential changed: owners=%d password_hash=%q", ownerCount, persistedHash)
	}
}

func TestRegistrationPostgresConcurrentFreshAddressHasOneWinner(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	delivery := &registrationCapture{}
	service := integrationRegistrationStart(postgres.AccountRegistrations{Pool: pool}, delivery)
	now := time.Now().UTC().Truncate(time.Microsecond)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			_, err := service.Start(ctx, registrationInput("race@example.test"), now)
			results <- err
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	wins := 0
	conflicts := 0
	for err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, accounts.ErrRegistrationUnavailable):
			conflicts++
		default:
			t.Fatalf("concurrent registration failed unexpectedly: %v", err)
		}
	}
	if wins != 1 || conflicts != 1 || len(delivery.codes()) != 1 {
		t.Fatalf("concurrent outcomes: accepted=%d conflicts=%d sends=%d", wins, conflicts, len(delivery.codes()))
	}
	var accountsCount, challengesCount int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM accounts WHERE email = 'race@example.test'").Scan(&accountsCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM member_activation_challenges c JOIN accounts a ON a.id = c.account_id
		WHERE a.email = 'race@example.test'`).Scan(&challengesCount); err != nil {
		t.Fatal(err)
	}
	if accountsCount != 1 || challengesCount != 1 {
		t.Fatalf("concurrent persistence counts = accounts:%d challenges:%d", accountsCount, challengesCount)
	}
}

func TestRegistrationPostgresRestartAtDeadlineRevokesPriorProofAndRetainsHistory(t *testing.T) {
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
	service := integrationRegistrationStart(postgres.AccountRegistrations{Pool: pool}, delivery)
	firstTime := time.Now().UTC().Truncate(time.Microsecond)
	first, err := service.Start(ctx, registrationInput("restart@example.test"), firstTime)
	if err != nil {
		t.Fatal(err)
	}
	var accountID string
	var oldChallengeID string
	var oldStart time.Time
	if err := database.QueryRowContext(ctx, `SELECT a.id::text, a.registration_started_at, c.id::text
		FROM accounts a JOIN member_activation_challenges c ON c.account_id = a.id WHERE a.email = 'restart@example.test'`).Scan(&accountID, &oldStart, &oldChallengeID); err != nil {
		t.Fatal(err)
	}
	restartTime := firstTime.Add(accounts.RegistrationLifetime + time.Second)
	recentIssuance := restartTime.Add(-RegistrationTestRecentChallengeAge)
	if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges
		SET created_at = $2, expires_at = $3
		WHERE id = $1`, oldChallengeID, recentIssuance, recentIssuance.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, "UPDATE accounts SET registration_started_at = $2 WHERE id = $1", accountID, firstTime.Add(-accounts.RegistrationLifetime)); err != nil {
		t.Fatal(err)
	}
	restarted, err := service.Start(ctx, registrationInput("restart@example.test"), restartTime)
	if err != nil {
		t.Fatal(err)
	}
	var newStart time.Time
	var oldRevoked *time.Time
	var challengeTotal, currentTotal int
	if err := database.QueryRowContext(ctx, `SELECT registration_started_at FROM accounts WHERE id = $1`, accountID).Scan(&newStart); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT revoked_at FROM member_activation_challenges WHERE id = $1`, oldChallengeID).Scan(&oldRevoked); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, "SELECT count(*) FROM member_activation_challenges WHERE account_id = $1", accountID).Scan(&challengeTotal); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM member_activation_challenges
		WHERE account_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL`, accountID).Scan(&currentTotal); err != nil {
		t.Fatal(err)
	}
	if !newStart.Equal(restartTime) || oldRevoked == nil || challengeTotal != 2 || currentTotal != 1 {
		t.Fatalf("restart state: started=%s old_revoked=%v history=%d current=%d", newStart, oldRevoked, challengeTotal, currentTotal)
	}
	if err := service.References.Verify(first.RegistrationRef, accountID, newStart, restartTime); !errors.Is(err, accounts.ErrInvalidRegistrationCredential) {
		t.Fatalf("previous registration reference is still valid: %v", err)
	}
	if err := service.References.Verify(restarted.RegistrationRef, accountID, newStart, restartTime); err != nil {
		t.Fatalf("new registration reference is invalid: %v", err)
	}
}

func TestRegistrationPostgresRestartHonorsFourIssuancesInRecentWindow(t *testing.T) {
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
	service := integrationRegistrationStart(postgres.AccountRegistrations{Pool: pool}, delivery)
	now := time.Now().UTC().Truncate(time.Microsecond)
	started := now.Add(-accounts.RegistrationLifetime)
	if _, err := service.Start(ctx, registrationInput("throttled-restart@example.test"), started); err != nil {
		t.Fatal(err)
	}
	var accountID, currentChallenge string
	if err := database.QueryRowContext(ctx, `SELECT a.id::text, c.id::text FROM accounts a
		JOIN member_activation_challenges c ON c.account_id = a.id WHERE a.email = 'throttled-restart@example.test'`).Scan(&accountID, &currentChallenge); err != nil {
		t.Fatal(err)
	}
	issuanceTimes := []time.Time{now.Add(-12 * time.Minute), now.Add(-9 * time.Minute), now.Add(-6 * time.Minute), now.Add(-3 * time.Minute)}
	if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET created_at = $2, expires_at = $3
		WHERE id = $1`, currentChallenge, issuanceTimes[0], issuanceTimes[0].Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, issuedAt := range issuanceTimes[1:] {
		_, err := database.ExecContext(ctx, `INSERT INTO member_activation_challenges
			(id, account_id, email, code_digest, created_at, expires_at, revoked_at)
			VALUES (gen_random_uuid(), $1, 'throttled-restart@example.test', decode(repeat('ab', 32), 'hex'), $2, $3, $2)`,
			accountID, issuedAt, issuedAt.Add(10*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
	}

	result, err := service.Start(ctx, registrationInput("throttled-restart@example.test"), now)
	var limited *accounts.RegistrationRateLimitError
	if !errors.Is(err, accounts.ErrRegistrationRateLimited) || !errors.As(err, &limited) || result != (accounts.RegistrationResult{}) {
		t.Fatalf("restart = (%#v, %v), want rolling-window throttle", result, err)
	}
	if limited.RetryAfter != 18*time.Minute {
		t.Errorf("retry after = %s, want 18m", limited.RetryAfter)
	}
	var storedStart time.Time
	var challengeCount, currentCount int
	if err := database.QueryRowContext(ctx, "SELECT registration_started_at FROM accounts WHERE id = $1", accountID).Scan(&storedStart); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, "SELECT count(*) FROM member_activation_challenges WHERE account_id = $1", accountID).Scan(&challengeCount); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM member_activation_challenges
		WHERE account_id = $1 AND consumed_at IS NULL AND revoked_at IS NULL`, accountID).Scan(&currentCount); err != nil {
		t.Fatal(err)
	}
	if !storedStart.Equal(started) || challengeCount != 4 || currentCount != 1 || len(delivery.codes()) != 1 {
		t.Fatalf("throttled restart changed registration: started=%s challenges=%d current=%d sends=%d", storedStart, challengeCount, currentCount, len(delivery.codes()))
	}
}

func TestRegistrationPostgresChallengeFailureRollsBackAndDoesNotDeliver(t *testing.T) {
	ctx, database, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	_, err = database.ExecContext(ctx, `CREATE FUNCTION reject_rollback_registration_challenge() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.email = 'rollback@example.test' THEN RAISE EXCEPTION 'synthetic challenge write failure'; END IF;
			RETURN NEW;
		END $$`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `CREATE TRIGGER reject_rollback_registration_challenge BEFORE INSERT ON member_activation_challenges
		FOR EACH ROW EXECUTE FUNCTION reject_rollback_registration_challenge()`); err != nil {
		t.Fatal(err)
	}
	delivery := &registrationCapture{}
	service := integrationRegistrationStart(postgres.AccountRegistrations{Pool: pool}, delivery)
	if _, err := service.Start(ctx, registrationInput("rollback@example.test"), time.Now().UTC()); err == nil {
		t.Fatal("registration succeeded despite a failed challenge insert")
	}
	var accountsCount, challengesCount int
	if err := database.QueryRowContext(ctx, "SELECT count(*) FROM accounts WHERE email = 'rollback@example.test'").Scan(&accountsCount); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM member_activation_challenges c JOIN accounts a ON a.id = c.account_id
		WHERE a.email = 'rollback@example.test'`).Scan(&challengesCount); err != nil {
		t.Fatal(err)
	}
	if accountsCount != 0 || challengesCount != 0 || len(delivery.codes()) != 0 {
		t.Fatalf("failed transaction left side effects: accounts=%d challenges=%d sends=%d", accountsCount, challengesCount, len(delivery.codes()))
	}
}

func TestRegistrationPostgresDeliveryFailureKeepsPendingState(t *testing.T) {
	ctx, database, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	delivery := &registrationCapture{err: errors.New("synthetic private provider details")}
	service := integrationRegistrationStart(postgres.AccountRegistrations{Pool: pool}, delivery)
	result, err := service.Start(ctx, registrationInput("delivery-failure@example.test"), time.Now().UTC())
	if err != nil || result.Delivery != "unavailable" || result.RegistrationRef == "" {
		t.Fatalf("delivery failure result = %#v, %v", result, err)
	}
	var status string
	var passwordHash *string
	var challengeCount int
	if err := database.QueryRowContext(ctx, `SELECT status, password_hash FROM accounts WHERE email = 'delivery-failure@example.test'`).Scan(&status, &passwordHash); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM member_activation_challenges c JOIN accounts a ON a.id = c.account_id
		WHERE a.email = 'delivery-failure@example.test'`).Scan(&challengeCount); err != nil {
		t.Fatal(err)
	}
	if status != "pending_activation" || passwordHash != nil || challengeCount != 1 || len(delivery.codes()) != 1 {
		t.Fatalf("delivery failure lost pending state: status=%s password=%v challenges=%d sends=%d", status, passwordHash, challengeCount, len(delivery.codes()))
	}
}

func TestRegistrationPostgresResendReplacesChallengeAndDeliversAfterCommit(t *testing.T) {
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
	store := postgres.AccountRegistrations{Pool: pool}
	service := integrationRegistrationStart(store, delivery)
	now := time.Now().UTC().Truncate(time.Microsecond)
	first, err := service.Start(ctx, registrationInput("resend@example.test"), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `UPDATE member_activation_challenges SET failed_attempts = 2 WHERE email = 'resend@example.test'`); err != nil {
		t.Fatal(err)
	}
	resender := accounts.RegistrationCodeResend{Store: store, References: accounts.NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef")), Codes: accounts.NewActivationCodes([]byte("abcdef0123456789abcdef0123456789")), Delivery: delivery}
	delivery.checkCommitted = func() error {
		var current int
		return pool.QueryRow(ctx, `SELECT count(*) FROM member_activation_challenges WHERE email = 'resend@example.test' AND revoked_at IS NULL`).Scan(&current)
	}
	resent, err := resender.Resend(ctx, first.RegistrationRef, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if resent.Delivery != "queued" || !resent.ExpiresAt.Equal(now.Add(11*time.Minute)) || !resent.ResendAvailableAt.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("resend result = %#v", resent)
	}
	var total, current int
	if err := database.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE revoked_at IS NULL) FROM member_activation_challenges c JOIN accounts a ON a.id=c.account_id WHERE a.email='resend@example.test'`).Scan(&total, &current); err != nil {
		t.Fatal(err)
	}
	if total != 2 || current != 1 || len(delivery.codes()) != 2 {
		t.Fatalf("history=%d current=%d deliveries=%d", total, current, len(delivery.codes()))
	}
	var failed int
	if err := database.QueryRowContext(ctx, `SELECT failed_attempts FROM member_activation_challenges WHERE email='resend@example.test' AND revoked_at IS NOT NULL`).Scan(&failed); err != nil || failed != 2 {
		t.Fatalf("replaced challenge failed-attempt history=%d err=%v", failed, err)
	}
}

func TestRegistrationPostgresConcurrentResendsCannotExceedIssuanceBudget(t *testing.T) {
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
	start := time.Now().UTC().Truncate(time.Microsecond).Add(-5 * time.Minute)
	started, err := integrationRegistrationStart(store, delivery).Start(ctx, registrationInput("resend-race@example.test"), start)
	if err != nil {
		t.Fatal(err)
	}
	var accountID string
	if err := database.QueryRowContext(ctx, `SELECT id::text FROM accounts WHERE email='resend-race@example.test'`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	for _, at := range []time.Time{start.Add(2 * time.Minute), start.Add(3 * time.Minute)} {
		if _, err := database.ExecContext(ctx, `INSERT INTO member_activation_challenges (id,account_id,email,code_digest,created_at,expires_at,revoked_at) VALUES (gen_random_uuid(),$1,'resend-race@example.test',decode(repeat('cd',32),'hex'),$2,$3,$2)`, accountID, at, at.Add(10*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	service := accounts.RegistrationCodeResend{Store: store, References: accounts.NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef")), Codes: accounts.NewActivationCodes([]byte("abcdef0123456789abcdef0123456789")), Delivery: delivery}
	now := start.Add(4 * time.Minute)
	gate := make(chan struct{})
	outcomes := make(chan error, 2)
	var wait sync.WaitGroup
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-gate
			_, err := service.Resend(ctx, started.RegistrationRef, now)
			outcomes <- err
		}()
	}
	close(gate)
	wait.Wait()
	close(outcomes)
	wins, limited := 0, 0
	for err := range outcomes {
		if err == nil {
			wins++
		} else if errors.Is(err, accounts.ErrRegistrationRateLimited) {
			limited++
		} else {
			t.Fatalf("unexpected resend result: %v", err)
		}
	}
	if wins != 1 || limited != 1 || len(delivery.codes()) != 2 {
		t.Fatalf("accepted=%d limited=%d sends=%d", wins, limited, len(delivery.codes()))
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM member_activation_challenges WHERE account_id=$1`, accountID).Scan(&count); err != nil || count != 4 {
		t.Fatalf("issuance history count=%d err=%v", count, err)
	}
}

func TestRegistrationPostgresResendDeliveryFailureKeepsReplacementAndAllowsRetry(t *testing.T) {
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
	now := time.Now().UTC().Truncate(time.Microsecond)
	started, err := integrationRegistrationStart(store, delivery).Start(ctx, registrationInput("resend-retry@example.test"), now)
	if err != nil {
		t.Fatal(err)
	}
	delivery.err = errors.New("synthetic provider failure")
	service := accounts.RegistrationCodeResend{Store: store, References: accounts.NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef")), Codes: accounts.NewActivationCodes([]byte("abcdef0123456789abcdef0123456789")), Delivery: delivery}
	failed, err := service.Resend(ctx, started.RegistrationRef, now.Add(time.Minute))
	if err != nil || failed.Delivery != "unavailable" {
		t.Fatalf("failed delivery result=(%#v,%v)", failed, err)
	}
	var history, current int
	if err := database.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER (WHERE revoked_at IS NULL) FROM member_activation_challenges c JOIN accounts a ON a.id=c.account_id WHERE a.email='resend-retry@example.test'`).Scan(&history, &current); err != nil || history != 2 || current != 1 {
		t.Fatalf("after delivery failure history=%d current=%d err=%v", history, current, err)
	}
	delivery.err = nil
	retried, err := service.Resend(ctx, started.RegistrationRef, now.Add(2*time.Minute))
	if err != nil || retried.Delivery != "queued" {
		t.Fatalf("retry result=(%#v,%v)", retried, err)
	}
	if len(delivery.codes()) != 3 {
		t.Fatalf("delivery opportunities=%d, want initial plus two resends", len(delivery.codes()))
	}
}

const RegistrationTestRecentChallengeAge = 20 * time.Minute

func integrationRegistrationStart(store accounts.RegistrationStore, delivery accounts.ActivationDelivery) accounts.RegistrationStart {
	return accounts.RegistrationStart{
		Store:      store,
		References: accounts.NewRegistrationReferences([]byte("0123456789abcdef0123456789abcdef")),
		Codes:      accounts.NewActivationCodes([]byte("abcdef0123456789abcdef0123456789")),
		Delivery:   delivery,
	}
}

func registrationInput(email string) accounts.RegistrationInput {
	return accounts.RegistrationInput{DisplayName: "Member", Email: email, Password: "Example1!"}
}

type registrationCapture struct {
	mu             sync.Mutex
	captured       []string
	err            error
	checkCommitted func() error
}

func (d *registrationCapture) SendActivation(_ context.Context, _ string, code string) error {
	d.mu.Lock()
	d.captured = append(d.captured, code)
	checkCommitted, err := d.checkCommitted, d.err
	d.mu.Unlock()
	if err != nil {
		return err
	}
	if checkCommitted != nil {
		return checkCommitted()
	}
	return nil
}

func (d *registrationCapture) codes() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.captured...)
}
