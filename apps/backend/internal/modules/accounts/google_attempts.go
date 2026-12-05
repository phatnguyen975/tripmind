package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"
)

const (
	GoogleAttemptLifetime = 5 * time.Minute
	googleSecretBytes     = 32
)

// GoogleAttemptResult is the public result of an issued popup attempt.
type GoogleAttemptResult struct {
	AttemptRef string
	Nonce      string
	ExpiresAt  time.Time
}

// GoogleAttemptIssuer issues nonce-bound popup attempts. Only digests of the
// reference and nonce reach storage.
type GoogleAttemptIssuer struct {
	Store GoogleStore
}

func (s GoogleAttemptIssuer) Prepare(ctx context.Context, now time.Time) (GoogleAttemptResult, error) {
	if s.Store == nil {
		return GoogleAttemptResult{}, errors.New("google sign-in is not configured")
	}
	now = now.UTC().Truncate(time.Microsecond)
	reference, err := newGoogleSecret()
	if err != nil {
		return GoogleAttemptResult{}, err
	}
	nonce, err := newGoogleSecret()
	if err != nil {
		return GoogleAttemptResult{}, err
	}
	expiresAt := now.Add(GoogleAttemptLifetime)
	err = s.Store.IssueGoogleAttempt(ctx, GoogleAttempt{
		AttemptDigest: GoogleSecretDigest(reference),
		NonceDigest:   GoogleSecretDigest(nonce),
		CreatedAt:     now,
		ExpiresAt:     expiresAt,
	})
	if err != nil {
		return GoogleAttemptResult{}, err
	}
	return GoogleAttemptResult{AttemptRef: reference, Nonce: nonce, ExpiresAt: expiresAt}, nil
}

// GoogleSecretDigest is the stored representation of an opaque attempt or
// nonce value.
func GoogleSecretDigest(raw string) [32]byte {
	return sha256.Sum256([]byte(raw))
}

func newGoogleSecret() (string, error) {
	var secret [googleSecretBytes]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", errors.New("cannot create Google sign-in proof")
	}
	return base64.RawURLEncoding.EncodeToString(secret[:]), nil
}
