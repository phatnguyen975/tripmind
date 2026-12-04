package accounts

import (
	"context"
	"errors"
	"time"
)

var ErrSignInRejected = errors.New("sign-in rejected")

type PasswordAccount struct {
	ID, Status   string
	PasswordHash *string
	AuthVersion  int64
}

type SignInStore interface {
	FindPasswordAccount(context.Context, string) (PasswordAccount, error)
	CreatePasswordSession(context.Context, PasswordAccount, [32]byte, time.Time) (SessionAccount, error)
}

type PasswordSignIn struct {
	Store     SignInStore
	Passwords *Passwords
	Tokens    AccessTokens
}

func (s PasswordSignIn) SignIn(ctx context.Context, email, password string, now time.Time) (Session, error) {
	email = CanonicalEmail(email)
	if email == "" {
		return Session{}, ErrSignInRejected
	}
	account, err := s.Store.FindPasswordAccount(ctx, email)
	if err != nil && !errors.Is(err, ErrSignInRejected) {
		return Session{}, err
	}

	// Use a synthetic verifier for an ineligible account, so it still incurs verification work.
	const dummyHash = "$argon2id$v=19$m=19456,t=2,p=1$c3ludGhldGljLXNhbHQxMg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	eligible := err == nil && account.Status == StatusActive && account.PasswordHash != nil
	hash := dummyHash
	if eligible {
		hash = *account.PasswordHash
	}
	if !s.Passwords.Verify(ctx, hash, password) || !eligible {
		return Session{}, ErrSignInRejected
	}

	access, err := s.Tokens.Issue(account.ID, account.AuthVersion, now)
	if err != nil {
		return Session{}, err
	}
	refresh, digest, err := newRefreshCredential()
	if err != nil {
		return Session{}, err
	}
	expiresAt := now.Add(RefreshFamilyLifetime)
	profile, err := s.Store.CreatePasswordSession(ctx, account, digest, expiresAt)
	if err != nil {
		return Session{}, err
	}
	return Session{Account: profile, AccessToken: access, RefreshToken: refresh, RefreshExpiresAt: expiresAt}, nil
}
