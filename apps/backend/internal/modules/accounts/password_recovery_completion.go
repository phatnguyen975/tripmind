package accounts

import (
	"context"
	"errors"
	"time"
)

var ErrPasswordRecoveryRejected = errors.New("password recovery rejected")

type PasswordRecoveryCompletionState struct {
	Account    PasswordRecoveryAccount
	CreatedAt  time.Time
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	RevokedAt  *time.Time
}

type PasswordRecoveryCompletionStore interface {
	FindPasswordRecoveryCompletion(context.Context, [32]byte) (PasswordRecoveryCompletionState, error)
	CompletePasswordRecovery(context.Context, [32]byte, string, time.Time) error
}

type PasswordRecoveryPasswordHasher interface {
	Hash(context.Context, string) (string, error)
}

type PasswordRecoveryCompletion struct {
	Store     PasswordRecoveryCompletionStore
	Passwords PasswordRecoveryPasswordHasher
}

func (s PasswordRecoveryCompletion) Complete(ctx context.Context, token, password string, now time.Time) error {
	if !ValidNewPassword(password) {
		return ErrInvalidNewPassword
	}
	if s.Store == nil || s.Passwords == nil {
		return errors.New("password recovery completion is not configured")
	}
	digest, err := passwordRecoveryDigest(token)
	if err != nil {
		return ErrPasswordRecoveryRejected
	}
	now = now.UTC().Truncate(time.Microsecond)
	state, err := s.Store.FindPasswordRecoveryCompletion(ctx, digest)
	if errors.Is(err, ErrPasswordRecoveryRejected) {
		return ErrPasswordRecoveryRejected
	}
	if err != nil {
		return err
	}
	if !usablePasswordRecovery(state, now) {
		return ErrPasswordRecoveryRejected
	}
	passwordHash, err := s.Passwords.Hash(ctx, password)
	if err != nil {
		return err
	}
	if err := s.Store.CompletePasswordRecovery(ctx, digest, passwordHash, now); errors.Is(err, ErrPasswordRecoveryRejected) {
		return ErrPasswordRecoveryRejected
	} else if err != nil {
		return err
	}
	return nil
}

func usablePasswordRecovery(state PasswordRecoveryCompletionState, now time.Time) bool {
	return state.Account.ID != "" && state.Account.Role == RoleMember && state.Account.Status == StatusActive && state.Account.HasPassword &&
		state.ConsumedAt == nil && state.RevokedAt == nil && !now.Before(state.CreatedAt) && now.Before(state.ExpiresAt)
}
