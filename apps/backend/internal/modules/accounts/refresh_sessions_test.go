package accounts

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"
)

func TestRefreshSessionsRenewRotatesCredentialAndIssuesAccessToken(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	expiresAt := now.Add(5 * 24 * time.Hour)
	store := &refreshStoreStub{account: SessionAccount{ID: "account-1", Role: "member", Email: "member@example.test"}, version: 2, expiresAt: expiresAt}
	tokens := NewAccessTokens(make([]byte, 32))
	service := RefreshSessions{Store: store, Tokens: tokens}
	presented := "previous-refresh-credential"

	session, err := service.Renew(context.Background(), presented, now)
	if err != nil {
		t.Fatal(err)
	}
	if store.rotations != 1 || store.presentedDigest != sha256.Sum256([]byte(presented)) {
		t.Fatal("renewal did not look up the presented credential by digest")
	}
	if session.Account.Email != "member@example.test" {
		t.Fatalf("renewed session email = %q, want the account email", session.Account.Email)
	}
	if session.RefreshToken == "" || session.RefreshToken == presented || session.RefreshExpiresAt != expiresAt {
		t.Fatal("renewal did not return a replacement credential with the original family expiry")
	}
	if store.replacementDigest == [32]byte{} || store.replacementDigest == store.presentedDigest {
		t.Fatal("renewal did not persist a distinct replacement digest")
	}
	id, version, err := tokens.Verify(session.AccessToken, now)
	if err != nil || id != "account-1" || version != 2 {
		t.Fatalf("renewed access token identity/version = %q/%d, err = %v", id, version, err)
	}
}

func TestRefreshSessionsRejectsMissingCredentialWithoutStoreCall(t *testing.T) {
	store := &refreshStoreStub{}
	service := RefreshSessions{Store: store}
	if _, err := service.Renew(context.Background(), "", time.Now()); !errors.Is(err, ErrRenewalRejected) {
		t.Fatalf("Renew() error = %v, want renewal rejection", err)
	}
	if store.rotations != 0 {
		t.Fatal("missing credential reached the refresh store")
	}
}

func TestRefreshSessionsSignOutIsIdempotentWithoutCredential(t *testing.T) {
	store := &refreshStoreStub{}
	service := RefreshSessions{Store: store}
	if err := service.SignOut(context.Background(), "", time.Now()); err != nil {
		t.Fatalf("SignOut() with no credential = %v, want nil", err)
	}
	if store.revocations != 0 {
		t.Fatal("sign-out without a credential reached the refresh store")
	}
}

func TestRefreshSessionsSignOutPassesOnlyCredentialDigest(t *testing.T) {
	store := &refreshStoreStub{}
	service := RefreshSessions{Store: store}
	presented := "refresh-credential"
	now := time.Now()
	if err := service.SignOut(context.Background(), presented, now); err != nil {
		t.Fatal(err)
	}
	if store.revocations != 1 || store.revokedDigest != sha256.Sum256([]byte(presented)) || !store.revokedAt.Equal(now) {
		t.Fatal("sign-out did not revoke the presented credential by digest at the supplied time")
	}
}

func TestRefreshSessionsPropagatesStoreFailures(t *testing.T) {
	storeErr := errors.New("database unavailable")
	store := &refreshStoreStub{rotateErr: storeErr, revokeErr: storeErr}
	service := RefreshSessions{Store: store}
	if _, err := service.Renew(context.Background(), "credential", time.Now()); !errors.Is(err, storeErr) {
		t.Fatalf("Renew() error = %v, want store failure", err)
	}
	if err := service.SignOut(context.Background(), "credential", time.Now()); !errors.Is(err, storeErr) {
		t.Fatalf("SignOut() error = %v, want store failure", err)
	}
}

type refreshStoreStub struct {
	account           SessionAccount
	version           int64
	expiresAt         time.Time
	rotateErr         error
	revokeErr         error
	presentedDigest   [32]byte
	replacementDigest [32]byte
	revokedDigest     [32]byte
	revokedAt         time.Time
	rotations         int
	revocations       int
}

func (s *refreshStoreStub) RotateRefresh(_ context.Context, presented, replacement [32]byte, _ time.Time) (SessionAccount, int64, time.Time, error) {
	s.rotations++
	s.presentedDigest = presented
	s.replacementDigest = replacement
	return s.account, s.version, s.expiresAt, s.rotateErr
}

func (s *refreshStoreStub) RevokeRefresh(_ context.Context, presented [32]byte, at time.Time) error {
	s.revocations++
	s.revokedDigest = presented
	s.revokedAt = at
	return s.revokeErr
}
