package accounts

import (
	"context"
	"errors"
	"time"
)

var ErrInvalidRegistrationReference = errors.New("invalid registration reference")

type RegistrationResendTransaction interface {
	LockPendingRegistration(context.Context, string) (RegistrationAccount, error)
	ActivationIssuanceHistory(context.Context, string, time.Time) (ActivationIssuanceHistory, error)
	ReplaceActivationChallenge(context.Context, string, ActivationChallenge) error
}

type RegistrationResendStore interface {
	WithRegistrationResendTransaction(context.Context, func(RegistrationResendTransaction) error) error
}

type RegistrationCodeResend struct {
	Store      RegistrationResendStore
	References RegistrationReferences
	Codes      ActivationCodes
	Delivery   ActivationDelivery
}

func (s RegistrationCodeResend) Resend(ctx context.Context, rawReference string, now time.Time) (RegistrationResult, error) {
	now = now.UTC().Truncate(time.Microsecond)
	pending, err := s.References.Parse(rawReference, now)
	if err != nil {
		return RegistrationResult{}, ErrInvalidRegistrationReference
	}
	if s.Store == nil || s.Delivery == nil {
		return RegistrationResult{}, errors.New("registration resend is not configured")
	}
	challengeID, err := newRegistrationID()
	if err != nil {
		return RegistrationResult{}, errors.New("cannot create activation challenge")
	}
	code, err := s.Codes.Generate()
	if err != nil {
		return RegistrationResult{}, errors.New("cannot create activation challenge")
	}
	var challenge ActivationChallenge
	var startedAt time.Time
	err = s.Store.WithRegistrationResendTransaction(ctx, func(tx RegistrationResendTransaction) error {
		account, err := tx.LockPendingRegistration(ctx, pending.AccountID)
		if errors.Is(err, ErrInvalidRegistrationReference) {
			return ErrInvalidRegistrationReference
		}
		if err != nil {
			return err
		}
		if account.Status != StatusPendingActivation || account.Role != RoleMember || account.StartedAt == nil ||
			!account.StartedAt.Equal(pending.StartedAt) || !now.Before(account.StartedAt.Add(RegistrationLifetime)) {
			return ErrInvalidRegistrationReference
		}
		history, err := tx.ActivationIssuanceHistory(ctx, account.ID, now.Add(-30*time.Minute))
		if err != nil {
			return err
		}
		if retry := registrationIssuanceRetry(history, now); retry > 0 {
			return &RegistrationRateLimitError{RetryAfter: retry}
		}
		startedAt = account.StartedAt.UTC()
		expires := now.Add(ActivationCodeLifetime)
		if deadline := startedAt.Add(RegistrationLifetime); deadline.Before(expires) {
			expires = deadline
		}
		digest, err := s.Codes.Digest(challengeID, account.ID, account.Email, code)
		if err != nil {
			return err
		}
		challenge = ActivationChallenge{ID: challengeID, AccountID: account.ID, Email: account.Email, Digest: digest, CreatedAt: now, ExpiresAt: expires}
		return tx.ReplaceActivationChallenge(ctx, account.ID, challenge)
	})
	if err != nil {
		return RegistrationResult{}, err
	}
	reference, err := s.References.Issue(pending.AccountID, startedAt)
	if err != nil {
		return RegistrationResult{}, err
	}
	delivery := "queued"
	if s.Delivery.SendActivation(ctx, challenge.Email, code) != nil {
		delivery = "unavailable"
	}
	return RegistrationResult{
		Outcome:           "verificationRequired",
		RegistrationRef:   reference,
		Delivery:          delivery,
		ExpiresAt:         challenge.ExpiresAt,
		ResendAvailableAt: challenge.CreatedAt.Add(ActivationResendCooldown),
	}, nil
}
