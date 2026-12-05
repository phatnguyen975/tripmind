package accounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

type googleAttemptStoreStub struct {
	issued  []GoogleAttempt
	err     error
	attempt GoogleAttempt
	found   bool
}

func (s *googleAttemptStoreStub) IssueGoogleAttempt(_ context.Context, attempt GoogleAttempt) error {
	s.issued = append(s.issued, attempt)
	return s.err
}

func (s *googleAttemptStoreStub) FindGoogleAttempt(context.Context, [32]byte) (GoogleAttempt, bool, error) {
	return s.attempt, s.found, s.err
}

func (s *googleAttemptStoreStub) PurgeExpiredGoogleAttempts(context.Context, time.Time, int) (int, error) {
	return 0, s.err
}

func (s *googleAttemptStoreStub) WithGoogleTransaction(context.Context, func(GoogleTransaction) error) error {
	return s.err
}

func TestGoogleAttemptIssuerStoresOnlyDigests(t *testing.T) {
	now := time.Date(2030, 7, 8, 9, 10, 11, 123456789, time.UTC)
	store := &googleAttemptStoreStub{}
	result, err := (GoogleAttemptIssuer{Store: store}).Prepare(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if result.AttemptRef == "" || result.Nonce == "" || result.AttemptRef == result.Nonce ||
		len(result.AttemptRef) > 512 || len(result.Nonce) > 512 {
		t.Fatalf("attempt result = %#v", result)
	}
	if !result.ExpiresAt.Equal(now.Truncate(time.Microsecond).Add(GoogleAttemptLifetime)) {
		t.Fatalf("attempt expiry = %v", result.ExpiresAt)
	}
	if len(store.issued) != 1 {
		t.Fatalf("issued attempts = %d", len(store.issued))
	}
	issued := store.issued[0]
	if issued.AttemptDigest != GoogleSecretDigest(result.AttemptRef) ||
		issued.NonceDigest != GoogleSecretDigest(result.Nonce) {
		t.Fatal("stored digests do not match the issued values")
	}
	if issued.AttemptDigest == GoogleSecretDigest(result.Nonce) {
		t.Fatal("attempt and nonce digests collide")
	}
	if !issued.CreatedAt.Equal(now.Truncate(time.Microsecond)) || !issued.ExpiresAt.Equal(result.ExpiresAt) ||
		issued.ConsumedAt != nil {
		t.Fatalf("stored attempt = %#v", issued)
	}
}

func TestGoogleAttemptIssuerIsUniquePerCall(t *testing.T) {
	store := &googleAttemptStoreStub{}
	issuer := GoogleAttemptIssuer{Store: store}
	now := time.Date(2030, 7, 8, 9, 10, 11, 0, time.UTC)
	first, err := issuer.Prepare(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := issuer.Prepare(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if first.AttemptRef == second.AttemptRef || first.Nonce == second.Nonce {
		t.Fatal("attempt preparation reused proof")
	}
}

func TestGoogleAttemptIssuerReportsStoreFailures(t *testing.T) {
	sentinel := errors.New("storage unavailable")
	store := &googleAttemptStoreStub{err: sentinel}
	if _, err := (GoogleAttemptIssuer{Store: store}).Prepare(context.Background(), time.Now()); !errors.Is(err, sentinel) {
		t.Fatalf("prepare error = %v, want storage failure", err)
	}
	if _, err := (GoogleAttemptIssuer{}).Prepare(context.Background(), time.Now()); err == nil {
		t.Fatal("unconfigured issuer accepted a request")
	}
}
