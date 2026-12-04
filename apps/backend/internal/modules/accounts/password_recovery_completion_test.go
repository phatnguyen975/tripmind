package accounts

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

func TestPasswordRecoveryCompletionRejectsUnusableLinksBeforeHashing(t *testing.T) {
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	valid := PasswordRecoveryCompletionState{
		Account:   PasswordRecoveryAccount{ID: "id", Role: RoleMember, Status: StatusActive, HasPassword: true},
		CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute),
	}
	consumedAt, revokedAt := now.Add(-time.Second), now.Add(-time.Second)
	consumed, revoked, suspended, noPassword := valid, valid, valid, valid
	consumed.ConsumedAt = &consumedAt
	revoked.RevokedAt = &revokedAt
	suspended.Account.Status = StatusSuspended
	noPassword.Account.HasPassword = false
	expiredAtBoundary, issuedInFuture, administrator := valid, valid, valid
	expiredAtBoundary.ExpiresAt = now
	issuedInFuture.CreatedAt = now.Add(time.Nanosecond)
	administrator.Account.Role = RoleAdmin
	for _, test := range []struct {
		name  string
		token string
		state PasswordRecoveryCompletionState
		found bool
	}{
		{name: "malformed token", token: "not-a-token", state: valid, found: true},
		{name: "unknown token", token: recoveryTestToken(), found: false},
		{name: "expired", token: recoveryTestToken(), state: PasswordRecoveryCompletionState{Account: valid.Account, CreatedAt: now.Add(-31 * time.Minute), ExpiresAt: now.Add(-time.Minute)}, found: true},
		{name: "consumed", token: recoveryTestToken(), state: consumed, found: true},
		{name: "revoked", token: recoveryTestToken(), state: revoked, found: true},
		{name: "suspended", token: recoveryTestToken(), state: suspended, found: true},
		{name: "no password", token: recoveryTestToken(), state: noPassword, found: true},
		{name: "expires at current time", token: recoveryTestToken(), state: expiredAtBoundary, found: true},
		{name: "issued in the future", token: recoveryTestToken(), state: issuedInFuture, found: true},
		{name: "administrator account", token: recoveryTestToken(), state: administrator, found: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &passwordRecoveryCompletionStoreStub{state: test.state, found: test.found}
			hasher := &passwordRecoveryHasherStub{}
			err := (PasswordRecoveryCompletion{Store: store, Passwords: hasher}).Complete(context.Background(), test.token, "Replacement1!", now)
			if !errors.Is(err, ErrPasswordRecoveryRejected) || hasher.calls != 0 || store.completionCalls != 0 {
				t.Fatalf("Complete() err=%v hash calls=%d commit calls=%d", err, hasher.calls, store.completionCalls)
			}
		})
	}
}

func TestPasswordRecoveryCompletionLeavesUsableLinkOnInvalidPassword(t *testing.T) {
	now := time.Now().UTC()
	store := &passwordRecoveryCompletionStoreStub{state: usableRecoveryState(now), found: true}
	hasher := &passwordRecoveryHasherStub{}
	err := (PasswordRecoveryCompletion{Store: store, Passwords: hasher}).Complete(context.Background(), recoveryTestToken(), "NoDigits!", now)
	if !errors.Is(err, ErrInvalidNewPassword) || hasher.calls != 0 || store.completionCalls != 0 {
		t.Fatalf("invalid password err=%v hash calls=%d commit calls=%d", err, hasher.calls, store.completionCalls)
	}
}

func TestPasswordRecoveryCompletionRechecksAndCommitsWithHash(t *testing.T) {
	now := time.Now().UTC()
	token := recoveryTestToken()
	store := &passwordRecoveryCompletionStoreStub{state: usableRecoveryState(now), found: true}
	hasher := &passwordRecoveryHasherStub{hash: "argon2id-verifier"}
	if err := (PasswordRecoveryCompletion{Store: store, Passwords: hasher}).Complete(context.Background(), token, "Replacement1!", now); err != nil {
		t.Fatal(err)
	}
	if hasher.calls != 1 || store.completionCalls != 1 || store.digest != sha256.Sum256([]byte(token)) || store.passwordHash != hasher.hash || !store.completedAt.Equal(now.UTC().Truncate(time.Microsecond)) {
		t.Fatalf("hash calls=%d completion=%#v", hasher.calls, store)
	}
}

func usableRecoveryState(now time.Time) PasswordRecoveryCompletionState {
	return PasswordRecoveryCompletionState{
		Account:   PasswordRecoveryAccount{ID: "id", Role: RoleMember, Status: StatusActive, HasPassword: true},
		CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute),
	}
}

func recoveryTestToken() string {
	return base64.RawURLEncoding.EncodeToString(make([]byte, 32))
}

type passwordRecoveryCompletionStoreStub struct {
	state           PasswordRecoveryCompletionState
	found           bool
	completionCalls int
	digest          [32]byte
	passwordHash    string
	completedAt     time.Time
	err             error
}

func (s *passwordRecoveryCompletionStoreStub) FindPasswordRecoveryCompletion(_ context.Context, digest [32]byte) (PasswordRecoveryCompletionState, error) {
	if !s.found {
		return PasswordRecoveryCompletionState{}, ErrPasswordRecoveryRejected
	}
	s.digest = digest
	return s.state, nil
}

func (s *passwordRecoveryCompletionStoreStub) CompletePasswordRecovery(_ context.Context, digest [32]byte, passwordHash string, now time.Time) error {
	s.completionCalls++
	s.digest, s.passwordHash, s.completedAt = digest, passwordHash, now
	return s.err
}

type passwordRecoveryHasherStub struct {
	calls int
	hash  string
}

func (h *passwordRecoveryHasherStub) Hash(context.Context, string) (string, error) {
	h.calls++
	return h.hash, nil
}
