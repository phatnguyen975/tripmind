package accounts

import (
	"context"
	"errors"
	"time"
)

type GoogleRegistrationVerificationInput struct {
	RegistrationRef   string
	Code              string
	ContinuationToken string
}

// GoogleRegistrationVerification activates a pending Google registration once
// its email code and same-identity continuation both prove the same generation.
type GoogleRegistrationVerification struct {
	Store         GoogleRegistrationStore
	References    RegistrationReferences
	Codes         ActivationCodes
	Continuations GoogleContinuations
	Tokens        AccessTokens
}

func (s GoogleRegistrationVerification) Verify(ctx context.Context, input GoogleRegistrationVerificationInput, now time.Time) (Session, error) {
	if s.Store == nil {
		return Session{}, errors.New("google registration verification is not configured")
	}
	now = now.UTC().Truncate(time.Microsecond)
	pending, err := s.References.Parse(input.RegistrationRef, now)
	if err != nil {
		return Session{}, ErrRegistrationVerificationRejected
	}
	continuation, err := s.Continuations.Parse(input.ContinuationToken, now)
	if err != nil || continuation.Purpose != GoogleVerificationContinuationPurpose ||
		continuation.AccountID != pending.AccountID || continuation.StartedAt == nil ||
		!continuation.StartedAt.Equal(pending.StartedAt) {
		return Session{}, ErrRegistrationVerificationRejected
	}

	refreshToken, refreshDigest, err := newRefreshCredential()
	if err != nil {
		return Session{}, err
	}
	refreshExpiresAt := now.Add(RefreshFamilyLifetime)
	var session Session
	rejected := false
	err = s.Store.WithGoogleRegistrationTransaction(ctx, func(tx GoogleRegistrationTransaction) error {
		if err := tx.LockGoogleIdentity(ctx, continuation.Subject); err != nil {
			return err
		}
		identity, err := tx.FindGoogleIdentity(ctx, continuation.Subject)
		if errors.Is(err, ErrGoogleIdentityNotFound) || (err == nil && identity.AccountID != pending.AccountID) {
			rejected = true
			return nil
		}
		if err != nil {
			return err
		}

		account, err := tx.LockGoogleRegistration(ctx, pending.AccountID)
		if errors.Is(err, ErrRegistrationAccountNotFound) {
			rejected = true
			return nil
		}
		if err != nil {
			return err
		}
		if account.Role != RoleMember || account.Status != StatusPendingActivation || account.StartedAt == nil ||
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

		access, err := s.Tokens.Issue(account.ID, account.AuthVersion, now)
		if err != nil {
			return err
		}
		profile, err := tx.ActivateGoogleMember(ctx, account.ID, challenge.ID, now, refreshDigest, refreshExpiresAt)
		if err != nil {
			return err
		}
		session = Session{Account: profile, AccessToken: access, RefreshToken: refreshToken, RefreshExpiresAt: refreshExpiresAt}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrActivationChallengeUnavailable) || errors.Is(err, ErrInvalidRegistrationReference) {
			return Session{}, ErrRegistrationVerificationRejected
		}
		return Session{}, err
	}
	if rejected {
		return Session{}, ErrRegistrationVerificationRejected
	}
	return session, nil
}
