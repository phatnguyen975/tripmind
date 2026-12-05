package accounts

import (
	"context"
	"errors"
	"time"
)

var (
	ErrRegistrationVerificationRejected = errors.New("registration verification rejected")
	ErrActivationChallengeUnavailable   = errors.New("activation challenge unavailable")
)

type RegistrationVerificationInput struct {
	RegistrationRef string
	Code            string
	Password        string
}

type RegistrationVerificationTransaction interface {
	LockPendingRegistration(context.Context, string) (RegistrationAccount, error)
	LockCurrentActivationChallenge(context.Context, string) (ActivationChallenge, error)
	RecentActivationFailures(context.Context, string, time.Time) (int, error)
	RecordActivationFailure(context.Context, string, time.Time) error
	ActivateMember(context.Context, string, string, string, time.Time, [32]byte, time.Time) (SessionAccount, error)
}

type RegistrationVerificationStore interface {
	WithRegistrationVerificationTransaction(context.Context, func(RegistrationVerificationTransaction) error) error
}

type RegistrationPasswordHasher interface {
	Hash(context.Context, string) (string, error)
}

type RegistrationVerification struct {
	Store      RegistrationVerificationStore
	References RegistrationReferences
	Codes      ActivationCodes
	Passwords  RegistrationPasswordHasher
	Tokens     AccessTokens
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

	if !ValidNewPassword(input.Password) {
		return Session{}, ErrInvalidNewPassword
	}

	refreshToken, refreshDigest, err := newRefreshCredential()
	if err != nil {
		return Session{}, err
	}
	refreshExpiresAt := now.Add(RefreshFamilyLifetime)
	_, verified, err := s.verifyPendingRegistration(ctx, pending, input, now, "", false, refreshDigest, refreshExpiresAt, refreshToken)
	if err != nil {
		return Session{}, err
	}
	if !verified {
		return Session{}, ErrRegistrationVerificationRejected
	}
	passwordHash, err := s.Passwords.Hash(ctx, input.Password)
	if err != nil {
		return Session{}, err
	}
	session, verified, err := s.verifyPendingRegistration(ctx, pending, input, now, passwordHash, true, refreshDigest, refreshExpiresAt, refreshToken)
	if err != nil {
		return Session{}, err
	}
	if !verified {
		return Session{}, ErrRegistrationVerificationRejected
	}
	return session, nil
}

func (s RegistrationVerification) verifyPendingRegistration(ctx context.Context, pending PendingRegistration, input RegistrationVerificationInput, now time.Time, passwordHash string, activate bool, refreshDigest [32]byte, refreshExpiresAt time.Time, refreshToken string) (Session, bool, error) {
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
		if !pendingRegistrationMatches(account, pending, now) {
			rejected = true
			return nil
		}

		challenge, ok, err := verifyPendingActivationChallenge(ctx, tx, s.Codes, account, input.Code, now)
		if err != nil {
			return err
		}
		if !ok {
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

type pendingChallengeVerifier interface {
	LockCurrentActivationChallenge(context.Context, string) (ActivationChallenge, error)
	RecentActivationFailures(context.Context, string, time.Time) (int, error)
	RecordActivationFailure(context.Context, string, time.Time) error
}

func pendingRegistrationMatches(account RegistrationAccount, pending PendingRegistration, now time.Time) bool {
	return account.Role == RoleMember &&
		account.Status == StatusPendingActivation &&
		account.StartedAt != nil &&
		account.StartedAt.Equal(pending.StartedAt) &&
		now.Before(account.StartedAt.Add(RegistrationLifetime))
}

func verifyPendingActivationChallenge(
	ctx context.Context,
	tx pendingChallengeVerifier,
	codes ActivationCodes,
	account RegistrationAccount,
	code string,
	now time.Time,
) (ActivationChallenge, bool, error) {
	challenge, err := tx.LockCurrentActivationChallenge(ctx, account.ID)
	if errors.Is(err, ErrActivationChallengeUnavailable) {
		return ActivationChallenge{}, false, nil
	}
	if err != nil {
		return ActivationChallenge{}, false, err
	}
	if challenge.AccountID != account.ID || challenge.Email != account.Email ||
		challenge.CreatedAt.Before(account.StartedAt.UTC()) || challenge.ConsumedAt != nil || challenge.RevokedAt != nil ||
		now.Before(challenge.CreatedAt) || !now.Before(challenge.ExpiresAt) {
		return ActivationChallenge{}, false, nil
	}
	failures, err := tx.RecentActivationFailures(ctx, account.ID, now.Add(-30*time.Minute))
	if err != nil {
		return ActivationChallenge{}, false, err
	}
	if failures >= 5 {
		return ActivationChallenge{}, false, nil
	}
	if !codes.Verify(challenge.Digest, challenge.ID, account.ID, account.Email, code) {
		if err := tx.RecordActivationFailure(ctx, challenge.ID, now); err != nil {
			return ActivationChallenge{}, false, err
		}
		return ActivationChallenge{}, false, nil
	}
	return challenge, true, nil
}
