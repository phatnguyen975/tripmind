package accounts

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

func TestRegistrationVerificationActivatesPendingMemberAndCreatesOneSession(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store, references, _, input := verificationFixture(t, now)
	startedAt := *store.account.StartedAt
	service := registrationVerifier(store)
	session, err := service.Verify(context.Background(), input, now)
	if err != nil {
		t.Fatal(err)
	}
	if session.Account.ID != store.account.ID || session.Account.Role != "member" || session.Account.DisplayName != store.account.DisplayName ||
		session.AccessToken == "" || session.RefreshToken == "" || !session.RefreshExpiresAt.Equal(now.Add(RefreshFamilyLifetime)) {
		t.Fatalf("session = %#v", session)
	}
	if store.account.Status != "active" || store.passwordHash == "" || !store.challengeConsumed || store.refreshFamilies != 1 {
		t.Fatalf("activation state = account:%#v hash:%t consumed:%t families:%d", store.account, store.passwordHash != "", store.challengeConsumed, store.refreshFamilies)
	}
	if len(store.lockOrder) != 4 || store.lockOrder[0] != "account" || store.lockOrder[1] != "challenge" ||
		store.lockOrder[2] != "account" || store.lockOrder[3] != "challenge" {
		t.Fatalf("verification lock order = %v", store.lockOrder)
	}
	if _, err := service.Verify(context.Background(), input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
		t.Fatalf("replay error = %v", err)
	}
	if store.refreshFamilies != 1 {
		t.Fatalf("replay created another refresh family: %d", store.refreshFamilies)
	}
	if err := references.Verify(input.RegistrationRef, store.account.ID, startedAt, now); err != nil {
		t.Fatalf("fixture reference unexpectedly invalid: %v", err)
	}
}

func TestRegistrationVerificationPersistsWrongCodeFailureAndEnforcesAggregateBudget(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store, _, _, input := verificationFixture(t, now)
	store.failures = 4
	input.Code = "999999"
	if _, err := registrationVerifier(store).Verify(context.Background(), input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
		t.Fatalf("wrong code error = %v", err)
	}
	if store.failures != 5 || store.account.Status != "pending_activation" || store.refreshFamilies != 0 {
		t.Fatalf("wrong-code state = failures:%d account:%s families:%d", store.failures, store.account.Status, store.refreshFamilies)
	}

	input.Code = "012345"
	if _, err := registrationVerifier(store).Verify(context.Background(), input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
		t.Fatalf("verification at failure limit error = %v", err)
	}
	if store.account.Status != "pending_activation" || store.refreshFamilies != 0 {
		t.Fatalf("blocked verification changed account or session state: %#v families:%d", store.account, store.refreshFamilies)
	}
}

func TestRegistrationVerificationAllowsCodeAfterFailureWindowAgesOut(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store, _, _, input := verificationFixture(t, now)
	store.failures = 5
	store.failuresSince = now.Add(-30 * time.Minute)
	if _, err := registrationVerifier(store).Verify(context.Background(), input, now); err != nil {
		t.Fatalf("verification after failure window aged out: %v", err)
	}
	if store.account.Status != "active" || store.refreshFamilies != 1 {
		t.Fatalf("recovered verification state = account:%s families:%d", store.account.Status, store.refreshFamilies)
	}
}

func TestRegistrationVerificationRejectsStaleGenerationAndUnsupportedGoogleProof(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	t.Run("stale generation", func(t *testing.T) {
		store, _, _, input := verificationFixture(t, now)
		started := store.account.StartedAt.Add(-time.Minute)
		store.account.StartedAt = &started
		if _, err := registrationVerifier(store).Verify(context.Background(), input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
			t.Fatalf("stale reference error = %v", err)
		}
		if store.account.Status != "pending_activation" || store.refreshFamilies != 0 {
			t.Fatalf("stale reference changed persistent state: account:%s families:%d", store.account.Status, store.refreshFamilies)
		}
	})

	t.Run("unsupported Google proof", func(t *testing.T) {
		store, _, _, input := verificationFixture(t, now)
		input.Method = RegistrationMethodGoogle
		input.Password = ""
		input.ContinuationToken = "synthetic-google-token"
		if _, err := registrationVerifier(store).Verify(context.Background(), input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
			t.Fatalf("unconfigured Google proof error = %v", err)
		}
		if store.account.Status != "pending_activation" || store.failures != 0 || store.refreshFamilies != 0 {
			t.Fatalf("unsupported proof changed state: account:%s failures:%d families:%d", store.account.Status, store.failures, store.refreshFamilies)
		}
	})
}

func TestRegistrationVerificationBindsGoogleProofToPendingEmailGeneration(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	t.Run("matching proof activates without creating a password", func(t *testing.T) {
		store, _, _, input := verificationFixture(t, now)
		input.Method, input.Password = RegistrationMethodGoogle, ""
		input.ContinuationToken = "synthetic-token"
		service := registrationVerifier(store)
		service.GoogleProofs = registrationGoogleProofStub{proof: PendingEmailProof{
			AccountID: store.account.ID, Recipient: store.account.Email, Generation: *store.account.StartedAt,
		}}
		if _, err := service.Verify(context.Background(), input, now); err != nil {
			t.Fatalf("verified Google continuation was rejected: %v", err)
		}
		if store.account.Status != "active" || store.passwordHash != "" || store.refreshFamilies != 1 {
			t.Fatalf("Google activation state=status:%s password:%t families:%d", store.account.Status, store.passwordHash != "", store.refreshFamilies)
		}
	})

	for _, test := range []struct {
		name  string
		proof func(PendingEmailProof) PendingEmailProof
	}{
		{name: "different account", proof: func(proof PendingEmailProof) PendingEmailProof { proof.AccountID = "other"; return proof }},
		{name: "different recipient", proof: func(proof PendingEmailProof) PendingEmailProof { proof.Recipient = "other@example.test"; return proof }},
		{name: "different generation", proof: func(proof PendingEmailProof) PendingEmailProof {
			proof.Generation = proof.Generation.Add(-time.Second)
			return proof
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			store, _, _, input := verificationFixture(t, now)
			input.Method, input.Password = RegistrationMethodGoogle, ""
			input.ContinuationToken = "synthetic-token"
			proof := test.proof(PendingEmailProof{AccountID: store.account.ID, Recipient: store.account.Email, Generation: *store.account.StartedAt})
			service := registrationVerifier(store)
			service.GoogleProofs = registrationGoogleProofStub{proof: proof}
			if _, err := service.Verify(context.Background(), input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
				t.Fatalf("mismatched Google proof error = %v", err)
			}
			if store.account.Status != "pending_activation" || store.failures != 0 || store.challengeConsumed || store.refreshFamilies != 0 {
				t.Fatalf("mismatched proof changed state: status=%s failures=%d consumed=%t families=%d", store.account.Status, store.failures, store.challengeConsumed, store.refreshFamilies)
			}
		})
	}
}

func TestRegistrationVerificationRejectsInvalidPasswordWithoutConsumingChallenge(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store, _, _, input := verificationFixture(t, now)
	input.Password = "weak"
	if _, err := registrationVerifier(store).Verify(context.Background(), input, now); !errors.Is(err, ErrInvalidNewPassword) {
		t.Fatalf("invalid password error = %v", err)
	}
	if store.account.Status != "pending_activation" || store.challengeConsumed || store.failures != 0 || store.refreshFamilies != 0 {
		t.Fatalf("invalid password changed state: account:%s consumed:%t failures:%d families:%d", store.account.Status, store.challengeConsumed, store.failures, store.refreshFamilies)
	}
}

func TestRegistrationVerificationChecksUsableCodeBeforePasswordHashing(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store, _, _, input := verificationFixture(t, now)
	input.Code = "999999"
	hasher := &registrationVerificationHasherStub{}
	service := registrationVerifier(store)
	service.Passwords = hasher
	if _, err := service.Verify(context.Background(), input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
		t.Fatalf("wrong code error = %v", err)
	}
	if hasher.calls != 0 {
		t.Fatalf("password was hashed %d times for an unusable code", hasher.calls)
	}
}

func TestRegistrationVerificationDoesNotAcceptCodeBeforeChallengeIssuance(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store, _, _, input := verificationFixture(t, now)
	store.challenge.CreatedAt = now.Add(time.Second)
	store.challenge.ExpiresAt = now.Add(10 * time.Minute)
	if _, err := registrationVerifier(store).Verify(context.Background(), input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
		t.Fatalf("future-issued challenge error = %v, want generic rejection", err)
	}
	if store.account.Status != "pending_activation" || store.failures != 0 || store.challengeConsumed || store.refreshFamilies != 0 {
		t.Fatalf("pre-issuance request changed state: status=%s failures=%d consumed=%t families=%d", store.account.Status, store.failures, store.challengeConsumed, store.refreshFamilies)
	}
}

func TestRegistrationVerificationMapsConcurrentActivationLossToGenericRejection(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store, _, _, input := verificationFixture(t, now)
	store.activationError = ErrActivationChallengeUnavailable
	if _, err := registrationVerifier(store).Verify(context.Background(), input, now); !errors.Is(err, ErrRegistrationVerificationRejected) {
		t.Fatalf("activation race error = %v, want generic verification rejection", err)
	}
	if store.account.Status != "pending_activation" || store.challengeConsumed || store.refreshFamilies != 0 {
		t.Fatalf("losing activation persisted state: status=%s consumed=%t families=%d", store.account.Status, store.challengeConsumed, store.refreshFamilies)
	}
}

func verificationFixture(t *testing.T, now time.Time) (*registrationVerificationMemoryStore, RegistrationReferences, ActivationCodes, RegistrationVerificationInput) {
	t.Helper()
	started := now.Add(-time.Minute)
	codes := NewActivationCodes(bytes.Repeat([]byte{0x33}, 32))
	digest, err := codes.Digest("challenge-id", "member-id", "member@example.test", "012345")
	if err != nil {
		t.Fatal(err)
	}
	references := NewRegistrationReferences(bytes.Repeat([]byte{0x11}, 32))
	reference, err := references.Issue("member-id", started)
	if err != nil {
		t.Fatal(err)
	}
	store := &registrationVerificationMemoryStore{
		account: RegistrationAccount{
			ID: "member-id", DisplayName: "Member", Email: "member@example.test", Role: "member",
			Status: "pending_activation", StartedAt: &started, AuthVersion: 1,
		},
		challenge: ActivationChallenge{
			ID: "challenge-id", AccountID: "member-id", Email: "member@example.test", Digest: digest,
			CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(9 * time.Minute),
		},
		failuresSince: now.Add(-time.Minute),
	}
	return store, references, codes, RegistrationVerificationInput{
		Method: RegistrationMethodPassword, RegistrationRef: reference, Code: "012345", Password: "Example1!",
	}
}

func registrationVerifier(store RegistrationVerificationStore) RegistrationVerification {
	return RegistrationVerification{
		Store: store, References: NewRegistrationReferences(bytes.Repeat([]byte{0x11}, 32)),
		Codes: NewActivationCodes(bytes.Repeat([]byte{0x33}, 32)), Passwords: NewPasswords(),
		Tokens: NewAccessTokens(bytes.Repeat([]byte{0x44}, 32)),
	}
}

type registrationVerificationMemoryStore struct {
	account           RegistrationAccount
	challenge         ActivationChallenge
	failures          int
	failuresSince     time.Time
	passwordHash      string
	challengeConsumed bool
	refreshFamilies   int
	transactionError  error
	activationError   error
	lockOrder         []string
}

func (s *registrationVerificationMemoryStore) WithRegistrationVerificationTransaction(ctx context.Context, run func(RegistrationVerificationTransaction) error) error {
	beforeAccount, beforeHash := s.account, s.passwordHash
	beforeFailures, beforeConsumed, beforeFamilies := s.failures, s.challengeConsumed, s.refreshFamilies
	err := run(registrationVerificationMemoryTransaction{store: s})
	if err != nil {
		s.account, s.passwordHash = beforeAccount, beforeHash
		s.failures, s.challengeConsumed, s.refreshFamilies = beforeFailures, beforeConsumed, beforeFamilies
		return err
	}
	return s.transactionError
}

type registrationVerificationMemoryTransaction struct {
	store *registrationVerificationMemoryStore
}

type registrationGoogleProofStub struct{ proof PendingEmailProof }

func (s registrationGoogleProofStub) Verify(context.Context, string) (PendingEmailProof, error) {
	return s.proof, nil
}

type registrationVerificationHasherStub struct{ calls int }

func (s *registrationVerificationHasherStub) Hash(context.Context, string) (string, error) {
	s.calls++
	return "synthetic-password-hash", nil
}

func (tx registrationVerificationMemoryTransaction) LockPendingRegistration(context.Context, string) (RegistrationAccount, error) {
	tx.store.lockOrder = append(tx.store.lockOrder, "account")
	return tx.store.account, nil
}

func (tx registrationVerificationMemoryTransaction) LockCurrentActivationChallenge(context.Context, string) (ActivationChallenge, error) {
	tx.store.lockOrder = append(tx.store.lockOrder, "challenge")
	if tx.store.challengeConsumed {
		return ActivationChallenge{}, ErrActivationChallengeUnavailable
	}
	return tx.store.challenge, nil
}

func (tx registrationVerificationMemoryTransaction) RecentActivationFailures(_ context.Context, _ string, since time.Time) (int, error) {
	if !tx.store.failuresSince.After(since) {
		return 0, nil
	}
	return tx.store.failures, nil
}

func (tx registrationVerificationMemoryTransaction) RecordActivationFailure(_ context.Context, _ string, at time.Time) error {
	tx.store.failures++
	tx.store.failuresSince = at
	return nil
}

func (tx registrationVerificationMemoryTransaction) ActivateMember(_ context.Context, _, _ string, passwordHash *string, _ time.Time, _ [32]byte, _ time.Time) (SessionAccount, error) {
	if tx.store.activationError != nil {
		return SessionAccount{}, tx.store.activationError
	}
	tx.store.account.Status = "active"
	tx.store.account.StartedAt = nil
	if passwordHash != nil {
		tx.store.passwordHash = *passwordHash
	}
	tx.store.challengeConsumed = true
	tx.store.refreshFamilies++
	return SessionAccount{ID: tx.store.account.ID, Role: tx.store.account.Role, DisplayName: tx.store.account.DisplayName}, nil
}

func (tx registrationVerificationMemoryTransaction) LockOrder() []string {
	return []string{"account", "challenge"}
}
