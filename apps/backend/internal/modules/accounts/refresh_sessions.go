package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"
)

var ErrRenewalRejected = errors.New("renewal rejected")

type RefreshStore interface {
	RotateRefresh(context.Context, [32]byte, [32]byte, time.Time) (SessionAccount, int64, time.Time, error)
	RevokeRefresh(context.Context, [32]byte, time.Time) error
}

type RefreshSessions struct {
	Store  RefreshStore
	Tokens AccessTokens
}

func newRefreshCredential() (string, [32]byte, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", [32]byte{}, err
	}
	raw := base64.RawURLEncoding.EncodeToString(secret[:])
	return raw, sha256.Sum256([]byte(raw)), nil
}

func (s RefreshSessions) Renew(ctx context.Context, presented string, now time.Time) (Session, error) {
	if presented == "" {
		return Session{}, ErrRenewalRejected
	}
	raw, digest, err := newRefreshCredential()
	if err != nil {
		return Session{}, err
	}
	account, version, expiry, err := s.Store.RotateRefresh(ctx, sha256.Sum256([]byte(presented)), digest, now)
	if err != nil {
		return Session{}, err
	}
	access, err := s.Tokens.Issue(account.ID, version, now)
	if err != nil {
		return Session{}, err
	}
	return Session{Account: account, AccessToken: access, RefreshToken: raw, RefreshExpiresAt: expiry}, nil
}

func (s RefreshSessions) SignOut(ctx context.Context, presented string, now time.Time) error {
	if presented == "" {
		return nil
	}
	return s.Store.RevokeRefresh(ctx, sha256.Sum256([]byte(presented)), now)
}
