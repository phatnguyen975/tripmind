package accounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

type signInStoreStub struct {
	attempt  GoogleAttempt
	found    bool
	findErr  error
	txErr    error
	txCalls  int
	consumed bool
}

func (s *signInStoreStub) IssueGoogleAttempt(context.Context, GoogleAttempt) error { return nil }

func (s *signInStoreStub) FindGoogleAttempt(context.Context, [32]byte) (GoogleAttempt, bool, error) {
	return s.attempt, s.found, s.findErr
}

func (s *signInStoreStub) PurgeExpiredGoogleAttempts(context.Context, time.Time, int) (int, error) {
	return 0, nil
}

func (s *signInStoreStub) WithGoogleTransaction(_ context.Context, run func(GoogleTransaction) error) error {
	s.txCalls++
	if s.txErr != nil {
		return s.txErr
	}
	return run(signInTransactionStub{consumed: &s.consumed})
}

type signInTransactionStub struct {
	consumed *bool
}

func (tx signInTransactionStub) LockGoogleIdentity(context.Context, string) error { return nil }

func (tx signInTransactionStub) ConsumeGoogleAttempt(context.Context, [32]byte, [32]byte, time.Time) (bool, error) {
	if *tx.consumed {
		return false, nil
	}
	*tx.consumed = true
	return true, nil
}

func (tx signInTransactionStub) FindGoogleIdentity(context.Context, string) (GoogleIdentity, error) {
	return GoogleIdentity{}, ErrGoogleIdentityNotFound
}

func (tx signInTransactionStub) FindGoogleIdentityByAccount(context.Context, string) (GoogleIdentity, error) {
	return GoogleIdentity{}, ErrGoogleIdentityNotFound
}

func (tx signInTransactionStub) BindGoogleIdentity(context.Context, string, string, time.Time) (bool, error) {
	return true, nil
}

func (tx signInTransactionStub) LockGoogleAccount(context.Context, string) (GoogleAccount, error) {
	return GoogleAccount{}, ErrGoogleAccountNotFound
}

func (tx signInTransactionStub) FindGoogleAccountByEmail(context.Context, string) (GoogleAccount, error) {
	return GoogleAccount{}, ErrGoogleAccountNotFound
}

func (tx signInTransactionStub) CreateGoogleMember(context.Context, GoogleMember) (GoogleAccount, error) {
	return GoogleAccount{}, errors.New("not implemented")
}

func (tx signInTransactionStub) CreateGoogleRefreshFamily(context.Context, string, [32]byte, time.Time) error {
	return nil
}

type signInVerifierStub struct {
	proof GoogleProof
	err   error
	calls int
	nonce [32]byte
}

func (s *signInVerifierStub) Verify(_ context.Context, _ string, nonce [32]byte, _ time.Time) (GoogleProof, error) {
	s.calls++
	s.nonce = nonce
	return s.proof, s.err
}

func TestGoogleSignInRejectsUnusableAttemptsBeforeVerification(t *testing.T) {
	now := time.Date(2030, 4, 5, 6, 7, 8, 0, time.UTC)
	consumed := now
	for _, tc := range []struct {
		name     string
		store    *signInStoreStub
		input    GoogleSignInInput
		verifier *signInVerifierStub
	}{
		{"empty input", &signInStoreStub{}, GoogleSignInInput{}, &signInVerifierStub{}},
		{"unknown attempt", &signInStoreStub{}, GoogleSignInInput{AttemptRef: "ref", IDToken: "token"}, &signInVerifierStub{}},
		{"consumed attempt", &signInStoreStub{found: true, attempt: GoogleAttempt{ExpiresAt: now.Add(time.Minute), ConsumedAt: &consumed}},
			GoogleSignInInput{AttemptRef: "ref", IDToken: "token"}, &signInVerifierStub{}},
		{"expired attempt", &signInStoreStub{found: true, attempt: GoogleAttempt{ExpiresAt: now}},
			GoogleSignInInput{AttemptRef: "ref", IDToken: "token"}, &signInVerifierStub{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := GoogleSignIn{Store: tc.store, Verifier: tc.verifier, Tokens: NewAccessTokens(testContinuationKey())}
			if _, err := service.Exchange(context.Background(), tc.input, now); !errors.Is(err, ErrGoogleSignInRejected) {
				t.Fatalf("exchange error = %v", err)
			}
			if tc.verifier.calls != 0 || tc.store.txCalls != 0 {
				t.Fatalf("verifier calls = %d, transaction calls = %d", tc.verifier.calls, tc.store.txCalls)
			}
		})
	}
}

func TestGoogleSignInRejectsFailedProofAndConsumedExchange(t *testing.T) {
	now := time.Date(2030, 4, 5, 6, 7, 8, 0, time.UTC)
	var nonce [32]byte
	nonce[0] = 0x44
	attempt := GoogleAttempt{NonceDigest: nonce, ExpiresAt: now.Add(time.Minute)}
	invalid := &signInVerifierStub{err: errors.New("invalid proof")}
	store := &signInStoreStub{found: true, attempt: attempt}
	service := GoogleSignIn{Store: store, Verifier: invalid, Tokens: NewAccessTokens(testContinuationKey()), Continuations: NewGoogleContinuations(testContinuationKey())}
	if _, err := service.Exchange(context.Background(), GoogleSignInInput{AttemptRef: "ref", IDToken: "token"}, now); !errors.Is(err, ErrGoogleSignInRejected) {
		t.Fatalf("invalid proof error = %v", err)
	}
	if store.txCalls != 0 {
		t.Fatal("failed proof reached the transaction")
	}

	valid := &signInVerifierStub{proof: GoogleProof{Subject: "subject"}}
	store = &signInStoreStub{found: true, attempt: attempt}
	service = GoogleSignIn{Store: store, Verifier: valid, Tokens: NewAccessTokens(testContinuationKey()), Continuations: NewGoogleContinuations(testContinuationKey())}
	if _, err := service.Exchange(context.Background(), GoogleSignInInput{AttemptRef: "ref", IDToken: "token"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Exchange(context.Background(), GoogleSignInInput{AttemptRef: "ref", IDToken: "token"}, now); !errors.Is(err, ErrGoogleSignInRejected) {
		t.Fatalf("replayed exchange error = %v", err)
	}
}

func TestGoogleSignInRequiresConfiguration(t *testing.T) {
	now := time.Now()
	for _, service := range []GoogleSignIn{
		{},
		{Store: &signInStoreStub{}},
		{Verifier: &signInVerifierStub{}},
	} {
		if _, err := service.Exchange(context.Background(), GoogleSignInInput{AttemptRef: "ref", IDToken: "token"}, now); err == nil {
			t.Fatal("unconfigured sign-in accepted a request")
		}
	}
}
