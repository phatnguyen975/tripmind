//go:build integration

package accountintegration

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

type googleVerifierFixture struct {
	proofs map[string]accounts.GoogleProof
	nonces map[string][32]byte
}

func (f *googleVerifierFixture) Verify(_ context.Context, token string, nonce [32]byte, _ time.Time) (accounts.GoogleProof, error) {
	proof, ok := f.proofs[token]
	if !ok || f.nonces[token] != nonce {
		return accounts.GoogleProof{}, errors.New("invalid proof")
	}
	return proof, nil
}

type googleSignInFixture struct {
	ctx        context.Context
	store      postgres.AccountGoogle
	signIn     accounts.GoogleSignIn
	tokens     accounts.AccessTokens
	proofs     *googleVerifierFixture
	references accounts.GoogleContinuations
	delivery   *googleRegistrationDelivery
	now        time.Time
}

func newGoogleSignInFixture(t *testing.T) *googleSignInFixture {
	t.Helper()
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	_ = db
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	var signingKey [32]byte
	var referenceKey [32]byte
	if _, err := rand.Read(signingKey[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := rand.Read(referenceKey[:]); err != nil {
		t.Fatal(err)
	}
	tokens := accounts.NewAccessTokens(signingKey[:])
	store := postgres.AccountGoogle{Pool: pool}
	continuations := accounts.NewGoogleContinuations(referenceKey[:])
	delivery := &googleRegistrationDelivery{}
	contactEmail := accounts.GoogleContactEmail{
		Store:      store,
		References: accounts.NewRegistrationReferences(referenceKey[:]),
		Codes:      accounts.NewActivationCodes(signingKey[:]),
		Delivery:   delivery, Continuations: continuations,
	}
	proofs := &googleVerifierFixture{
		proofs: map[string]accounts.GoogleProof{},
		nonces: map[string][32]byte{},
	}
	return &googleSignInFixture{
		ctx: ctx, store: store,
		signIn: accounts.GoogleSignIn{
			Store: store, Verifier: proofs, Continuations: continuations,
			ContactEmail: contactEmail, Tokens: tokens,
		},
		tokens: tokens, proofs: proofs, references: continuations, delivery: delivery,
		now: time.Date(2030, 9, 10, 11, 12, 13, 0, time.UTC),
	}
}

func (f *googleSignInFixture) attempt(t *testing.T, reference, nonce, token string, proof accounts.GoogleProof) {
	t.Helper()
	if err := f.store.IssueGoogleAttempt(f.ctx, accounts.GoogleAttempt{
		AttemptDigest: accounts.GoogleSecretDigest(reference),
		NonceDigest:   accounts.GoogleSecretDigest(nonce),
		CreatedAt:     f.now,
		ExpiresAt:     f.now.Add(accounts.GoogleAttemptLifetime),
	}); err != nil {
		t.Fatal(err)
	}
	f.proofs.proofs[token] = proof
	f.proofs.nonces[token] = accounts.GoogleSecretDigest(nonce)
}

func (f *googleSignInFixture) exchange(reference, token string) (accounts.GoogleSignInResult, error) {
	return f.signIn.Exchange(f.ctx, accounts.GoogleSignInInput{AttemptRef: reference, IDToken: token}, f.now)
}

func TestGoogleSignInProvisionsAndResolvesIdentity(t *testing.T) {
	f := newGoogleSignInFixture(t)
	picture := "https://lh3.googleusercontent.com/first"
	f.attempt(t, "attempt-provision", "nonce-provision", "token-provision", accounts.GoogleProof{
		Subject: "subject-provision", Name: "Linh Google", Email: "google-linh@example.test",
		EmailVerified: true, EmailAuthoritative: true, PictureURL: &picture,
	})

	result, err := f.exchange("attempt-provision", "token-provision")
	if err != nil || result.Outcome != accounts.GoogleOutcomeSignedIn || result.Session == nil {
		t.Fatalf("first exchange = %#v, %v", result, err)
	}
	session := result.Session
	if session.Account.Email != "google-linh@example.test" || session.Account.DisplayName != "Linh Google" ||
		session.Account.AvatarURL == nil || *session.Account.AvatarURL != picture || session.Account.Role != accounts.RoleMember {
		t.Fatalf("provisioned session account = %#v", session.Account)
	}
	accountID, version, err := f.tokens.Verify(session.AccessToken, f.now)
	if err != nil || accountID != session.Account.ID || version != 1 {
		t.Fatalf("access token = %q/%d, %v", accountID, version, err)
	}
	var status, role string
	var passwordHash *string
	var avatar *string
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT status, role, password_hash, avatar_url FROM accounts WHERE id = $1`,
		session.Account.ID).Scan(&status, &role, &passwordHash, &avatar); err != nil {
		t.Fatal(err)
	}
	if status != accounts.StatusActive || role != accounts.RoleMember || passwordHash != nil || avatar == nil || *avatar != picture {
		t.Fatalf("stored member = %s/%s/%v/%v", status, role, passwordHash, avatar)
	}
	var grants int
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT count(*) FROM refresh_grants WHERE account_id = $1 AND revoked_at IS NULL`,
		session.Account.ID).Scan(&grants); err != nil || grants != 1 {
		t.Fatalf("refresh grants = %d, err = %v", grants, err)
	}

	// A returning sign-in resolves the same member and preserves its profile.
	if _, err := f.store.Pool.Exec(f.ctx, `UPDATE accounts SET avatar_url = NULL WHERE id = $1`, session.Account.ID); err != nil {
		t.Fatal(err)
	}
	returnedPicture := "https://lh3.googleusercontent.com/changed"
	f.attempt(t, "attempt-returning", "nonce-returning", "token-returning", accounts.GoogleProof{
		Subject: "subject-provision", Name: "Renamed", Email: "different@example.test",
		EmailVerified: true, EmailAuthoritative: true, PictureURL: &returnedPicture,
	})
	returned, err := f.exchange("attempt-returning", "token-returning")
	if err != nil || returned.Outcome != accounts.GoogleOutcomeSignedIn || returned.Session == nil ||
		returned.Session.Account.ID != session.Account.ID ||
		returned.Session.Account.Email != "google-linh@example.test" ||
		returned.Session.Account.DisplayName != "Linh Google" || returned.Session.Account.AvatarURL != nil {
		t.Fatalf("returning exchange = %#v, %v", returned, err)
	}
}

func TestGoogleSignInRequiresAccountAuthorityForOwnedEmail(t *testing.T) {
	f := newGoogleSignInFixture(t)
	const owner = "00000000-0000-0000-0000-000000000071"
	if _, err := f.store.Pool.Exec(f.ctx, `INSERT INTO accounts
		(id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'owner@example.test', 'Owner', 'member', 'active', 'hash', $2)`, owner, f.now); err != nil {
		t.Fatal(err)
	}
	f.attempt(t, "attempt-owner", "nonce-owner", "token-owner", accounts.GoogleProof{
		Subject: "subject-owner", Name: "Owner Google", Email: "owner@example.test", EmailVerified: true, EmailAuthoritative: true,
	})
	result, err := f.exchange("attempt-owner", "token-owner")
	if err != nil || result.Outcome != accounts.GoogleOutcomeExistingSignIn || result.Session != nil {
		t.Fatalf("owned email exchange = %#v, %v", result, err)
	}
	continuation, err := f.references.Parse(result.ContinuationToken, f.now)
	if err != nil || continuation.Purpose != accounts.GoogleLinkContinuationPurpose ||
		continuation.AccountID != owner || continuation.Subject != "subject-owner" {
		t.Fatalf("linking continuation = %#v, %v", continuation, err)
	}
	var identities int
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT count(*) FROM account_identities WHERE provider_subject = 'subject-owner'`).Scan(&identities); err != nil || identities != 0 {
		t.Fatalf("identity rows = %d, err = %v", identities, err)
	}
	var accountsForEmail int
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT count(*) FROM accounts WHERE email = 'owner@example.test'`).Scan(&accountsForEmail); err != nil || accountsForEmail != 1 {
		t.Fatalf("accounts for owned email = %d, err = %v", accountsForEmail, err)
	}
}

func TestGoogleSignInRequiresContactEmailWithoutAuthority(t *testing.T) {
	f := newGoogleSignInFixture(t)
	f.attempt(t, "attempt-contact", "nonce-contact", "token-contact", accounts.GoogleProof{
		Subject: "subject-contact", Name: "Contact Google", Email: "unverified@example.test",
	})
	contact, err := f.exchange("attempt-contact", "token-contact")
	if err != nil || contact.Outcome != accounts.GoogleOutcomeContactEmail || contact.Session != nil {
		t.Fatalf("contact exchange = %#v, %v", contact, err)
	}
	continuation, err := f.references.Parse(contact.ContinuationToken, f.now)
	if err != nil || continuation.Purpose != accounts.GoogleContactContinuationPurpose ||
		continuation.Subject != "subject-contact" || continuation.AccountID != "" {
		t.Fatalf("contact continuation = %#v, %v", continuation, err)
	}

	f.attempt(t, "attempt-third-party", "nonce-third-party", "token-third-party", accounts.GoogleProof{
		Subject: "subject-third-party", Name: "Third Party Google", Email: "external@example.test", EmailVerified: true,
	})
	verified, err := f.exchange("attempt-third-party", "token-third-party")
	if err != nil || verified.Outcome != accounts.GoogleOutcomeVerificationRequired || verified.Session != nil ||
		verified.RegistrationRef == "" || verified.Delivery != "queued" || verified.ContinuationToken == "" ||
		verified.ExpiresAt.IsZero() || verified.ResendAvailableAt.IsZero() || verified.ContinuationExpiresAt.IsZero() {
		t.Fatalf("verified third-party email exchange = %#v, %v", verified, err)
	}
	if code := f.delivery.code("external@example.test"); code == "" {
		t.Fatal("activation code was not delivered for verified third-party email")
	}
	var status, linkedSubject string
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT a.status, i.provider_subject
		FROM accounts a JOIN account_identities i ON i.account_id = a.id
		WHERE a.email = 'external@example.test'`).Scan(&status, &linkedSubject); err != nil ||
		status != accounts.StatusPendingActivation || linkedSubject != "subject-third-party" {
		t.Fatalf("verified third-party registration = %q/%q, err = %v", status, linkedSubject, err)
	}
}

func TestGoogleSignInRejectsIneligibleAccounts(t *testing.T) {
	f := newGoogleSignInFixture(t)
	const suspended = "00000000-0000-0000-0000-000000000072"
	const admin = "00000000-0000-0000-0000-000000000073"
	if _, err := f.store.Pool.Exec(f.ctx, `INSERT INTO accounts
		(id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'suspended@example.test', 'Suspended', 'member', 'suspended', 'hash', $3),
		       ($2, 'admin@example.test', 'Admin', 'admin', 'active', 'hash', $3)`, suspended, admin, f.now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Pool.Exec(f.ctx, `INSERT INTO account_identities
		(provider_key, provider_subject, account_id, linked_at) VALUES ('google', 'subject-suspended', $1, $2)`, suspended, f.now); err != nil {
		t.Fatal(err)
	}
	f.attempt(t, "attempt-suspended", "nonce-suspended", "token-suspended", accounts.GoogleProof{
		Subject: "subject-suspended", Name: "Suspended", Email: "suspended@example.test", EmailVerified: true, EmailAuthoritative: true,
	})
	if _, err := f.exchange("attempt-suspended", "token-suspended"); !errors.Is(err, accounts.ErrGoogleAccessDenied) {
		t.Fatalf("suspended exchange error = %v", err)
	}
	var consumed bool
	suspendedDigest := accounts.GoogleSecretDigest("attempt-suspended")
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT consumed_at IS NOT NULL FROM google_sign_in_attempts WHERE attempt_digest = $1`,
		suspendedDigest[:]).Scan(&consumed); err != nil || !consumed {
		t.Fatalf("suspended sign-in attempt consumed = %v, err = %v", consumed, err)
	}
	f.attempt(t, "attempt-admin", "nonce-admin", "token-admin", accounts.GoogleProof{
		Subject: "subject-admin", Name: "Admin", Email: "admin@example.test", EmailVerified: true, EmailAuthoritative: true,
	})
	if _, err := f.exchange("attempt-admin", "token-admin"); !errors.Is(err, accounts.ErrGoogleAccessDenied) {
		t.Fatalf("administrator address exchange error = %v", err)
	}
	adminDigest := accounts.GoogleSecretDigest("attempt-admin")
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT consumed_at IS NOT NULL FROM google_sign_in_attempts WHERE attempt_digest = $1`,
		adminDigest[:]).Scan(&consumed); err != nil || !consumed {
		t.Fatalf("administrator sign-in attempt consumed = %v, err = %v", consumed, err)
	}
	var identities int
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT count(*) FROM account_identities WHERE provider_subject = 'subject-admin'`).Scan(&identities); err != nil || identities != 0 {
		t.Fatalf("administrator identity rows = %d, err = %v", identities, err)
	}
}

func TestGoogleSignInRejectsExpiredAndReplayedAttempts(t *testing.T) {
	f := newGoogleSignInFixture(t)
	if err := f.store.IssueGoogleAttempt(f.ctx, accounts.GoogleAttempt{
		AttemptDigest: accounts.GoogleSecretDigest("attempt-expired"),
		NonceDigest:   accounts.GoogleSecretDigest("nonce-expired"),
		CreatedAt:     f.now.Add(-time.Hour), ExpiresAt: f.now.Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	f.proofs.proofs["token-expired"] = accounts.GoogleProof{Subject: "subject-expired", EmailVerified: false}
	f.proofs.nonces["token-expired"] = accounts.GoogleSecretDigest("nonce-expired")
	if _, err := f.exchange("attempt-expired", "token-expired"); !errors.Is(err, accounts.ErrGoogleSignInRejected) {
		t.Fatalf("expired attempt error = %v", err)
	}

	f.attempt(t, "attempt-replay", "nonce-replay", "token-replay", accounts.GoogleProof{
		Subject: "subject-replay", Email: "replay@example.test", EmailVerified: true, EmailAuthoritative: true,
	})
	if _, err := f.exchange("attempt-replay", "token-replay"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exchange("attempt-replay", "token-replay"); !errors.Is(err, accounts.ErrGoogleSignInRejected) {
		t.Fatalf("replayed attempt error = %v", err)
	}
}

func TestGoogleSignInConcurrentFirstSignInsShareOneMember(t *testing.T) {
	f := newGoogleSignInFixture(t)
	f.attempt(t, "attempt-concurrent-a", "nonce-concurrent-a", "token-concurrent-a", accounts.GoogleProof{
		Subject: "subject-concurrent", Name: "Concurrent", Email: "concurrent@example.test", EmailVerified: true, EmailAuthoritative: true,
	})
	f.attempt(t, "attempt-concurrent-b", "nonce-concurrent-b", "token-concurrent-b", accounts.GoogleProof{
		Subject: "subject-concurrent", Name: "Concurrent", Email: "concurrent@example.test", EmailVerified: true, EmailAuthoritative: true,
	})
	var wg sync.WaitGroup
	results := make(chan accounts.GoogleSignInResult, 2)
	errorsFound := make(chan error, 2)
	for _, token := range []string{"token-concurrent-a", "token-concurrent-b"} {
		wg.Add(1)
		go func(token string) {
			defer wg.Done()
			result, err := f.exchange("attempt-"+token[len("token-"):], token)
			results <- result
			errorsFound <- err
		}(token)
	}
	wg.Wait()
	close(results)
	close(errorsFound)
	for err := range errorsFound {
		if err != nil {
			t.Fatalf("concurrent exchange error = %v", err)
		}
	}
	accountIDs := map[string]struct{}{}
	for result := range results {
		if result.Outcome != accounts.GoogleOutcomeSignedIn || result.Session == nil {
			t.Fatalf("concurrent result = %#v", result)
		}
		accountIDs[result.Session.Account.ID] = struct{}{}
	}
	if len(accountIDs) != 1 {
		t.Fatalf("concurrent accounts = %d, want one", len(accountIDs))
	}
	var accountsForEmail, identities int
	if err := f.store.Pool.QueryRow(f.ctx, `SELECT
		(SELECT count(*) FROM accounts WHERE email = 'concurrent@example.test'),
		(SELECT count(*) FROM account_identities WHERE provider_subject = 'subject-concurrent')`).
		Scan(&accountsForEmail, &identities); err != nil || accountsForEmail != 1 || identities != 1 {
		t.Fatalf("accounts=%d identities=%d err=%v", accountsForEmail, identities, err)
	}
}

var _ = base64.RawURLEncoding
