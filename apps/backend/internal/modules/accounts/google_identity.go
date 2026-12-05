package accounts

import (
	"context"
	"errors"
	"time"
)

// GoogleProviderKey is the identity namespace for Google accounts.
const GoogleProviderKey = "google"

var (
	ErrGoogleIdentityNotFound = errors.New("google identity not found")
	ErrGoogleAttemptRejected  = errors.New("google attempt rejected")
)

// GoogleIdentity is a verified external identity linked to one member account.
type GoogleIdentity struct {
	ProviderKey string
	Subject     string
	AccountID   string
	LinkedAt    time.Time
}

// GoogleAttempt is one popup attempt. Only digests of the reference and nonce
// are stored, so the raw values never reach the database.
type GoogleAttempt struct {
	AttemptDigest [32]byte
	NonceDigest   [32]byte
	CreatedAt     time.Time
	ExpiresAt     time.Time
	ConsumedAt    *time.Time
}

// GoogleTransaction is the persistence surface shared by Google sign-in,
// fallback registration and authenticated linking. Each method runs inside the
// caller's transaction so identity ownership and local writes commit together.
type GoogleTransaction interface {
	ConsumeGoogleAttempt(context.Context, [32]byte, [32]byte, time.Time) (bool, error)
	FindGoogleIdentity(context.Context, string) (GoogleIdentity, error)
	BindGoogleIdentity(context.Context, string, string, time.Time) (bool, error)
}

// GoogleStore owns Google attempt issuance, cleanup and transactional identity
// work.
type GoogleStore interface {
	IssueGoogleAttempt(context.Context, GoogleAttempt) error
	FindGoogleAttempt(context.Context, [32]byte) (GoogleAttempt, bool, error)
	PurgeExpiredGoogleAttempts(context.Context, time.Time, int) (int, error)
	WithGoogleTransaction(context.Context, func(GoogleTransaction) error) error
}
