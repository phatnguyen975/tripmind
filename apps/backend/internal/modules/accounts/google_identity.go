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
	ErrGoogleAccountNotFound  = errors.New("google account not found")
	ErrGoogleAttemptRejected  = errors.New("google attempt rejected")
	ErrGoogleLinkRejected     = errors.New("google link rejected")
	ErrGoogleLinkConflict     = errors.New("google link conflict")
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

// GoogleProof is the verified provider result used by account operations.
type GoogleProof struct {
	Subject            string
	Name               string
	Email              string
	EmailVerified      bool
	EmailAuthoritative bool
	PictureURL         *string
}

// GoogleProofVerifier validates an ID token against the attempt's nonce.
type GoogleProofVerifier interface {
	Verify(context.Context, string, [32]byte, time.Time) (GoogleProof, error)
}

// GoogleAccount is the account projection needed while completing a Google
// sign-in.
type GoogleAccount struct {
	ID          string
	Email       string
	DisplayName string
	AvatarURL   *string
	Role        string
	Status      string
	AuthVersion int64
}

// GoogleMember is one member provisioned from a verified Google identity.
type GoogleMember struct {
	ID          string
	Email       string
	DisplayName string
	AvatarURL   *string
	ActivatedAt time.Time
}

// GoogleTransaction is the persistence surface shared by Google sign-in,
// fallback registration and authenticated linking. Each method runs inside the
// caller's transaction so identity ownership and local writes commit together.
type GoogleTransaction interface {
	LockGoogleIdentity(context.Context, string) error
	ConsumeGoogleAttempt(context.Context, [32]byte, [32]byte, time.Time) (bool, error)
	FindGoogleIdentity(context.Context, string) (GoogleIdentity, error)
	FindGoogleIdentityByAccount(context.Context, string) (GoogleIdentity, error)
	BindGoogleIdentity(context.Context, string, string, time.Time) (bool, error)
	LockGoogleAccount(context.Context, string) (GoogleAccount, error)
	FindGoogleAccountByEmail(context.Context, string) (GoogleAccount, error)
	CreateGoogleMember(context.Context, GoogleMember) (GoogleAccount, error)
	CreateGoogleRefreshFamily(context.Context, string, [32]byte, time.Time) error
}

// GoogleStore owns Google attempt issuance, cleanup and transactional identity
// work.
type GoogleStore interface {
	IssueGoogleAttempt(context.Context, GoogleAttempt) error
	FindGoogleAttempt(context.Context, [32]byte) (GoogleAttempt, bool, error)
	PurgeExpiredGoogleAttempts(context.Context, time.Time, int) (int, error)
	WithGoogleTransaction(context.Context, func(GoogleTransaction) error) error
}
