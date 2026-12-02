package accounts

import (
	"context"
	"errors"
	"time"
)

const (
	RegistrationMethodPassword = "password"
	RegistrationMethodGoogle   = "google"
)

var (
	ErrRegistrationVerificationRejected = errors.New("registration verification rejected")
	ErrActivationChallengeUnavailable   = errors.New("activation challenge unavailable")
)

type RegistrationVerificationInput struct {
	Method            string
	RegistrationRef   string
	Code              string
	Password          string
	ContinuationToken string
}

// PendingEmailProof binds provider proof to one pending account, address and generation.
type PendingEmailProof struct {
	AccountID  string
	Recipient  string
	Generation time.Time
}

// PendingEmailProofVerifier validates a prepared Google continuation outside the database transaction.
// The returned identity is checked against the locked pending account before activation.
type PendingEmailProofVerifier interface {
	Verify(context.Context, string) (PendingEmailProof, error)
}

type RegistrationVerificationTransaction interface {
	LockPendingRegistration(context.Context, string) (RegistrationAccount, error)
	LockCurrentActivationChallenge(context.Context, string) (ActivationChallenge, error)
	RecentActivationFailures(context.Context, string, time.Time) (int, error)
	RecordActivationFailure(context.Context, string, time.Time) error
	ActivateMember(context.Context, string, string, *string, time.Time, [32]byte, time.Time) (SessionAccount, error)
}

type RegistrationVerificationStore interface {
	WithRegistrationVerificationTransaction(context.Context, func(RegistrationVerificationTransaction) error) error
}

type RegistrationPasswordHasher interface {
	Hash(context.Context, string) (string, error)
}

type RegistrationVerification struct {
	Store        RegistrationVerificationStore
	References   RegistrationReferences
	Codes        ActivationCodes
	Passwords    RegistrationPasswordHasher
	Tokens       AccessTokens
	GoogleProofs PendingEmailProofVerifier
}

func (s RegistrationVerification) Verify(ctx context.Context, input RegistrationVerificationInput, now time.Time) (Session, error) {
	now = now.UTC().Truncate(time.Microsecond)
	if s.Store == nil || s.Passwords == nil {
		return Session{}, errors.New("registration verification is not configured")
	}
	pending, err := s.References.Parse(input.RegistrationRef, now)
	if err != nil {
		return Session{}, ErrRegistrationVerificationRejected
	}

	var passwordHash *string
	var googleProof PendingEmailProof
	switch input.Method {
	case RegistrationMethodPassword:
		if !ValidNewPassword(input.Password) {
			return Session{}, ErrInvalidNewPassword
		}
	case RegistrationMethodGoogle:
		if s.GoogleProofs == nil {
			return Session{}, ErrRegistrationVerificationRejected
		}
		googleProof, err = s.GoogleProofs.Verify(ctx, input.ContinuationToken)
		if err != nil {
			return Session{}, ErrRegistrationVerificationRejected
		}
	default:
		return Session{}, ErrRegistrationVerificationRejected
	}

	refreshToken, refreshDigest := newRefreshCredential()
	refreshExpiresAt := now.Add(RefreshFamilyLifetime)
	if input.Method == RegistrationMethodPassword {
		_, verified, err := s.verifyPendingRegistration(ctx, pending, input, googleProof, now, nil, false, refreshDigest, refreshExpiresAt, refreshToken)
		if err != nil {
			return Session{}, err
		}
		if !verified {
			return Session{}, ErrRegistrationVerificationRejected
		}
		hash, err := s.Passwords.Hash(ctx, input.Password)
		if err != nil {
			return Session{}, err
		}
		passwordHash = &hash
	}
	session, verified, err := s.verifyPendingRegistration(ctx, pending, input, googleProof, now, passwordHash, true, refreshDigest, refreshExpiresAt, refreshToken)
	if err != nil {
		return Session{}, err
	}
	if !verified {
		return Session{}, ErrRegistrationVerificationRejected
	}
	return session, nil
}

func (s RegistrationVerification) verifyPendingRegistration(ctx context.Context, pending PendingRegistration, input RegistrationVerificationInput, googleProof PendingEmailProof, now time.Time, passwordHash *string, activate bool, refreshDigest [32]byte, refreshExpiresAt time.Time, refreshToken string) (Session, bool, error) {
	var session Session
	rejected := false
	verified := false
	err := s.Store.WithRegistrationVerificationTransaction(ctx, func(tx RegistrationVerificationTransaction) error {
		account, err := tx.LockPendingRegistration(ctx, pending.AccountID)
		if errors.Is(err, ErrRegistrationAccountNotFound) || errors.Is(err, ErrInvalidRegistrationReference) {
			rejected = true
			return nil
		}
		if err != nil {
			return err
		}
		if account.Role != "member" || account.Status != "pending_activation" || account.StartedAt == nil ||
			!account.StartedAt.Equal(pending.StartedAt) || !now.Before(account.StartedAt.Add(RegistrationLifetime)) {
			rejected = true
			return nil
		}

		challenge, err := tx.LockCurrentActivationChallenge(ctx, account.ID)
		if errors.Is(err, ErrActivationChallengeUnavailable) {
			rejected = true
			return nil
		}
		if err != nil {
			return err
		}
		if challenge.AccountID != account.ID || challenge.Email != account.Email ||
			challenge.CreatedAt.Before(account.StartedAt.UTC()) || challenge.ConsumedAt != nil || challenge.RevokedAt != nil ||
			now.Before(challenge.CreatedAt) || !now.Before(challenge.ExpiresAt) {
			rejected = true
			return nil
		}

		failures, err := tx.RecentActivationFailures(ctx, account.ID, now.Add(-30*time.Minute))
		if err != nil {
			return err
		}
		if failures >= 5 {
			rejected = true
			return nil
		}
		if !s.Codes.Verify(challenge.Digest, challenge.ID, account.ID, account.Email, input.Code) {
			if err := tx.RecordActivationFailure(ctx, challenge.ID, now); err != nil {
				return err
			}
			rejected = true
			return nil
		}

		if input.Method == RegistrationMethodGoogle &&
			(googleProof.AccountID != account.ID || googleProof.Recipient != account.Email || !googleProof.Generation.Equal(*account.StartedAt)) {
			rejected = true
			return nil
		}
		verified = true
		if !activate {
			return nil
		}

		accessToken, err := s.Tokens.Issue(account.ID, account.AuthVersion, now)
		if err != nil {
			return err
		}
		profile, err := tx.ActivateMember(ctx, account.ID, challenge.ID, passwordHash, now, refreshDigest, refreshExpiresAt)
		if err != nil {
			return err
		}
		session = Session{Account: profile, AccessToken: accessToken, RefreshToken: refreshToken, RefreshExpiresAt: refreshExpiresAt}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrInvalidRegistrationReference) || errors.Is(err, ErrActivationChallengeUnavailable) {
			return Session{}, false, ErrRegistrationVerificationRejected
		}
		return Session{}, false, err
	}
	if rejected {
		return Session{}, false, nil
	}
	return session, verified, nil
}
