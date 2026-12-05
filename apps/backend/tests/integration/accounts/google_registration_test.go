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

type googleRegistrationDelivery struct {
	mu    sync.Mutex
	codes map[string]string
}

func (d *googleRegistrationDelivery) SendActivation(_ context.Context, email, code string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.codes == nil {
		d.codes = map[string]string{}
	}
	d.codes[email] = code
	return nil
}

func (d *googleRegistrationDelivery) code(email string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.codes[email]
}

type googleRegistrationFixture struct {
	ctx           context.Context
	pool          *pgxpool.Pool
	store         postgres.AccountGoogle
	contact       accounts.GoogleContactEmail
	verification  accounts.GoogleRegistrationVerification
	continuations accounts.GoogleContinuations
	references    accounts.RegistrationReferences
	tokens        accounts.AccessTokens
	delivery      *googleRegistrationDelivery
	now           time.Time
}

func newGoogleRegistrationFixture(t *testing.T) *googleRegistrationFixture {
	t.Helper()
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := postgres.AccountGoogle{Pool: pool}
	continuations := accounts.NewGoogleContinuations([]byte("0123456789abcdef0123456789abcdef"))
	references := accounts.NewRegistrationReferences([]byte("abcdef0123456789abcdef0123456789"))
	codes := accounts.NewActivationCodes([]byte("fedcba9876543210fedcba9876543210"))
	tokens := accounts.NewAccessTokens([]byte("00112233445566778899aabbccddeeff"))
	delivery := &googleRegistrationDelivery{}
	return &googleRegistrationFixture{
		ctx: ctx, pool: pool, store: store, continuations: continuations, references: references,
		tokens: tokens, delivery: delivery,
		contact: accounts.GoogleContactEmail{
			Store: store, References: references, Codes: codes, Delivery: delivery, Continuations: continuations,
		},
		verification: accounts.GoogleRegistrationVerification{
			Store: store, References: references, Codes: codes, Continuations: continuations, Tokens: tokens,
		},
		now: time.Date(2030, 10, 11, 12, 13, 14, 0, time.UTC),
	}
}

func (f *googleRegistrationFixture) submit(t *testing.T, email, subject, name string, at time.Time) (accounts.GoogleContactEmailResult, error) {
	t.Helper()
	var picture *string
	proof, err := f.continuations.IssueProfile(accounts.GoogleContactContinuationPurpose, subject, "", nil,
		at.Add(accounts.GoogleContinuationLifetime), name, picture)
	if err != nil {
		t.Fatal(err)
	}
	return f.contact.Submit(f.ctx, accounts.GoogleContactEmailInput{Email: email, ContinuationToken: proof}, at)
}

func TestGoogleContactEmailStartsAndVerifiesPendingRegistration(t *testing.T) {
	f := newGoogleRegistrationFixture(t)
	picture := "https://lh3.googleusercontent.com/pending"
	proof, err := f.continuations.IssueProfile(accounts.GoogleContactContinuationPurpose, "subject-pending", "", nil,
		f.now.Add(accounts.GoogleContinuationLifetime), "Linh Google", &picture)
	if err != nil {
		t.Fatal(err)
	}
	result, err := f.contact.Submit(f.ctx, accounts.GoogleContactEmailInput{
		Email: "pending-google@example.test", ContinuationToken: proof,
	}, f.now)
	if err != nil {
		t.Fatalf("submit contact email: %v", err)
	}
	if result.Outcome != accounts.GoogleOutcomeVerificationRequired || result.RegistrationRef == "" ||
		result.Delivery != "queued" || result.ContinuationToken == "" ||
		!result.ExpiresAt.Equal(f.now.Add(accounts.ActivationCodeLifetime)) ||
		!result.ResendAvailableAt.Equal(f.now.Add(accounts.ActivationResendCooldown)) {
		t.Fatalf("contact result = %#v", result)
	}
	code := f.delivery.code("pending-google@example.test")
	if code == "" {
		t.Fatal("activation code was not delivered")
	}

	var id, status, role, displayName string
	var passwordHash *string
	var avatar *string
	if err := f.pool.QueryRow(f.ctx, `SELECT id, status, role, display_name, password_hash, avatar_url
		FROM accounts WHERE email = 'pending-google@example.test'`).Scan(&id, &status, &role, &displayName, &passwordHash, &avatar); err != nil {
		t.Fatal(err)
	}
	if status != accounts.StatusPendingActivation || role != accounts.RoleMember || displayName != "Linh Google" ||
		passwordHash != nil || avatar == nil || *avatar != picture {
		t.Fatalf("pending member = %s/%s/%s/%v/%v", status, role, displayName, passwordHash, avatar)
	}
	var linkedID string
	if err := f.pool.QueryRow(f.ctx, `SELECT account_id::text FROM account_identities WHERE provider_subject = 'subject-pending'`).Scan(&linkedID); err != nil || linkedID != id {
		t.Fatalf("reserved identity = %q, err = %v", linkedID, err)
	}

	continuation, err := f.continuations.Parse(result.ContinuationToken, f.now)
	if err != nil || continuation.Purpose != accounts.GoogleVerificationContinuationPurpose ||
		continuation.Subject != "subject-pending" || continuation.AccountID != id || continuation.StartedAt == nil {
		t.Fatalf("verification continuation = %#v, %v", continuation, err)
	}

	session, err := f.verification.Verify(f.ctx, accounts.GoogleRegistrationVerificationInput{
		RegistrationRef: result.RegistrationRef, Code: code, ContinuationToken: result.ContinuationToken,
	}, f.now.Add(time.Minute))
	if err != nil {
		t.Fatalf("verify google registration: %v", err)
	}
	if session.Account.ID != id || session.Account.Email != "pending-google@example.test" ||
		session.Account.DisplayName != "Linh Google" || session.Account.AvatarURL == nil || *session.Account.AvatarURL != picture {
		t.Fatalf("verified session = %#v", session)
	}
	accountID, version, err := f.tokens.Verify(session.AccessToken, f.now.Add(time.Minute))
	if err != nil || accountID != id || version != 1 {
		t.Fatalf("access token = %q/%d, %v", accountID, version, err)
	}
	if err := f.pool.QueryRow(f.ctx, `SELECT status, password_hash FROM accounts WHERE id = $1`, id).Scan(&status, &passwordHash); err != nil ||
		status != accounts.StatusActive || passwordHash != nil {
		t.Fatalf("activated member = %s/%v, err = %v", status, passwordHash, err)
	}
	var grants int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM refresh_grants WHERE account_id = $1`, id).Scan(&grants); err != nil || grants != 1 {
		t.Fatalf("refresh grants = %d, err = %v", grants, err)
	}

	// A consumed code cannot activate again.
	if _, err := f.verification.Verify(f.ctx, accounts.GoogleRegistrationVerificationInput{
		RegistrationRef: result.RegistrationRef, Code: code, ContinuationToken: result.ContinuationToken,
	}, f.now.Add(2*time.Minute)); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
		t.Fatalf("replayed verification error = %v", err)
	}
}

func TestGoogleContactEmailResumesLivePendingChallenge(t *testing.T) {
	f := newGoogleRegistrationFixture(t)
	first, err := f.submit(t, "repeat-google@example.test", "subject-repeat", "Repeat Google", f.now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.submit(t, "repeat-google@example.test", "subject-repeat", "Repeat Google", f.now.Add(30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if second.Outcome != accounts.GoogleOutcomeVerificationRequired || second.RegistrationRef != first.RegistrationRef ||
		second.ContinuationToken == "" || !second.ExpiresAt.Equal(first.ExpiresAt) {
		t.Fatalf("resumed result = %#v, first = %#v", second, first)
	}
	var challenges int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM member_activation_challenges
		WHERE email = 'repeat-google@example.test'`).Scan(&challenges); err != nil || challenges != 1 {
		t.Fatalf("challenges = %d, err = %v", challenges, err)
	}
	code := f.delivery.code("repeat-google@example.test")
	if _, err := f.verification.Verify(f.ctx, accounts.GoogleRegistrationVerificationInput{
		RegistrationRef: first.RegistrationRef, Code: code, ContinuationToken: first.ContinuationToken,
	}, f.now.Add(45*time.Second)); err != nil {
		t.Fatalf("verify resumed registration: %v", err)
	}
}

func TestGoogleContactEmailRejectsExistingAndIneligibleAccounts(t *testing.T) {
	f := newGoogleRegistrationFixture(t)
	for _, tc := range []struct {
		email, role, status string
		passwordHash        *string
		outcome             string
	}{
		{"active-google@example.test", accounts.RoleMember, accounts.StatusActive, ptr("hash"), accounts.GoogleOutcomeExistingSignIn},
		{"suspended-google@example.test", accounts.RoleMember, accounts.StatusSuspended, ptr("hash"), ""},
		{"business-google@example.test", accounts.RoleBusiness, accounts.StatusActive, ptr("hash"), ""},
		{"admin-google@example.test", accounts.RoleAdmin, accounts.StatusActive, ptr("hash"), ""},
	} {
		now := f.now
		activated := now
		if tc.status == accounts.StatusSuspended {
			activated = now
		}
		if _, err := f.pool.Exec(f.ctx, `INSERT INTO accounts
			(id, email, display_name, role, status, password_hash, activated_at)
			VALUES (gen_random_uuid(), $1, 'Existing', $2, $3, $4, $5)`, tc.email, tc.role, tc.status, tc.passwordHash, activated); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		email, outcome string
	}{
		{"active-google@example.test", accounts.GoogleOutcomeExistingSignIn},
		{"suspended-google@example.test", ""},
		{"business-google@example.test", ""},
		{"admin-google@example.test", ""},
	} {
		result, err := f.submit(t, tc.email, "subject-"+tc.email, "Google User", f.now)
		if tc.outcome == "" {
			if !errors.Is(err, accounts.ErrGoogleAccessDenied) {
				t.Fatalf("%s error = %v", tc.email, err)
			}
			continue
		}
		if err != nil || result.Outcome != tc.outcome || result.ContinuationToken == "" {
			t.Fatalf("%s result = %#v, err = %v", tc.email, result, err)
		}
		continuation, err := f.continuations.Parse(result.ContinuationToken, f.now)
		if err != nil || continuation.Purpose != accounts.GoogleLinkContinuationPurpose {
			t.Fatalf("%s continuation = %#v, %v", tc.email, continuation, err)
		}
	}
	var duplicates int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM accounts WHERE email LIKE '%-google@example.test'`).Scan(&duplicates); err != nil || duplicates != 4 {
		t.Fatalf("accounts = %d, err = %v", duplicates, err)
	}
}

func TestGoogleRegistrationVerificationRequiresSameIdentityAndGeneration(t *testing.T) {
	f := newGoogleRegistrationFixture(t)
	result, err := f.submit(t, "proof-google@example.test", "subject-proof", "Proof Google", f.now)
	if err != nil {
		t.Fatal(err)
	}
	code := f.delivery.code("proof-google@example.test")
	pendingRef, err := f.references.Parse(result.RegistrationRef, f.now)
	if err != nil {
		t.Fatal(err)
	}

	otherIdentity, err := f.continuations.Issue(accounts.GoogleVerificationContinuationPurpose,
		"other-subject", pendingRef.AccountID, &pendingRef.StartedAt, f.now.Add(accounts.ActivationCodeLifetime))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.verification.Verify(f.ctx, accounts.GoogleRegistrationVerificationInput{
		RegistrationRef: result.RegistrationRef, Code: code, ContinuationToken: otherIdentity,
	}, f.now); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
		t.Fatalf("different identity error = %v", err)
	}

	later := pendingRef.StartedAt.Add(time.Second)
	otherGeneration, err := f.continuations.Issue(accounts.GoogleVerificationContinuationPurpose,
		"subject-proof", pendingRef.AccountID, &later, f.now.Add(accounts.ActivationCodeLifetime))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.verification.Verify(f.ctx, accounts.GoogleRegistrationVerificationInput{
		RegistrationRef: result.RegistrationRef, Code: code, ContinuationToken: otherGeneration,
	}, f.now); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
		t.Fatalf("different generation error = %v", err)
	}

	wrong := "000000"
	if wrong == code {
		wrong = "000001"
	}
	if _, err := f.verification.Verify(f.ctx, accounts.GoogleRegistrationVerificationInput{
		RegistrationRef: result.RegistrationRef, Code: wrong, ContinuationToken: result.ContinuationToken,
	}, f.now); !errors.Is(err, accounts.ErrRegistrationVerificationRejected) {
		t.Fatalf("wrong code error = %v", err)
	}
	var status string
	if err := f.pool.QueryRow(f.ctx, `SELECT status FROM accounts WHERE email = 'proof-google@example.test'`).Scan(&status); err != nil || status != accounts.StatusPendingActivation {
		t.Fatalf("status = %s, err = %v", status, err)
	}
	var failures int
	if err := f.pool.QueryRow(f.ctx, `SELECT failed_attempts FROM member_activation_challenges WHERE account_id = (
		SELECT id FROM accounts WHERE email = 'proof-google@example.test')`).Scan(&failures); err != nil || failures != 1 {
		t.Fatalf("persisted failed attempts = %d, err = %v", failures, err)
	}
	if _, err := f.verification.Verify(f.ctx, accounts.GoogleRegistrationVerificationInput{
		RegistrationRef: result.RegistrationRef, Code: code, ContinuationToken: result.ContinuationToken,
	}, f.now.Add(time.Second)); err != nil {
		t.Fatalf("correct code after one failure: %v", err)
	}
}

func TestGoogleContactEmailRestartsExpiredPendingRegistration(t *testing.T) {
	f := newGoogleRegistrationFixture(t)
	first, err := f.submit(t, "restart-google@example.test", "subject-restart", "Restart Google", f.now)
	if err != nil {
		t.Fatal(err)
	}
	later := f.now.Add(accounts.RegistrationLifetime)
	proofs := &googleVerifierFixture{
		proofs: map[string]accounts.GoogleProof{
			"restart-token": {Subject: "subject-restart", Name: "Restarted Google", Email: "restart-google@example.test", EmailVerified: true},
		},
		nonces: map[string][32]byte{"restart-token": accounts.GoogleSecretDigest("restart-nonce")},
	}
	if err := f.store.IssueGoogleAttempt(f.ctx, accounts.GoogleAttempt{
		AttemptDigest: accounts.GoogleSecretDigest("restart-attempt"),
		NonceDigest:   accounts.GoogleSecretDigest("restart-nonce"),
		CreatedAt:     later, ExpiresAt: later.Add(accounts.GoogleAttemptLifetime),
	}); err != nil {
		t.Fatal(err)
	}
	googleSignIn := accounts.GoogleSignIn{
		Store: f.store, Verifier: proofs, Continuations: f.continuations, Tokens: f.tokens,
	}
	popup, err := googleSignIn.Exchange(f.ctx, accounts.GoogleSignInInput{
		AttemptRef: "restart-attempt", IDToken: "restart-token",
	}, later)
	if err != nil || popup.Outcome != accounts.GoogleOutcomeContactEmail || popup.Session != nil || popup.ContinuationToken == "" {
		t.Fatalf("fresh Google popup for expired pending member = %#v, %v", popup, err)
	}
	second, err := f.contact.Submit(f.ctx, accounts.GoogleContactEmailInput{
		Email: "restart-google@example.test", ContinuationToken: popup.ContinuationToken,
	}, later)
	if err != nil {
		t.Fatalf("restart expired registration: %v", err)
	}
	if second.Outcome != accounts.GoogleOutcomeVerificationRequired || second.RegistrationRef == first.RegistrationRef {
		t.Fatalf("restart result = %#v, first = %#v", second, first)
	}
	if _, err := f.references.Parse(first.RegistrationRef, later); err == nil {
		t.Fatal("previous registration reference remained usable")
	}
	var startedAt time.Time
	if err := f.pool.QueryRow(f.ctx, `SELECT registration_started_at FROM accounts WHERE email = 'restart-google@example.test'`).Scan(&startedAt); err != nil || !startedAt.Equal(later) {
		t.Fatalf("restarted registration start = %v, err = %v", startedAt, err)
	}
	var live int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM member_activation_challenges
		WHERE email = 'restart-google@example.test' AND consumed_at IS NULL AND revoked_at IS NULL`).Scan(&live); err != nil || live != 1 {
		t.Fatalf("live challenges = %d, err = %v", live, err)
	}
	code := f.delivery.code("restart-google@example.test")
	if _, err := f.verification.Verify(f.ctx, accounts.GoogleRegistrationVerificationInput{
		RegistrationRef: second.RegistrationRef, Code: code, ContinuationToken: second.ContinuationToken,
	}, later.Add(time.Minute)); err != nil {
		t.Fatalf("verify restarted registration: %v", err)
	}
}

func ptr[T any](value T) *T { return &value }
