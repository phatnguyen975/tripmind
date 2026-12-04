package accounts

import (
	"context"
	"errors"
	"time"
)

var ErrAccessDenied = errors.New("access denied")

type Authority struct {
	AccountID   string
	Role        string
	Status      string
	AuthVersion int64
}

type AuthorityStore interface {
	FindCurrentAuthority(context.Context, string) (Authority, error)
}

type Authorization struct {
	Tokens AccessTokens
	Store  AuthorityStore
}

func (a Authorization) Authenticate(ctx context.Context, raw string, now time.Time) (Authority, error) {
	id, version, err := a.Tokens.Verify(raw, now)
	if err != nil {
		return Authority{}, ErrInvalidAccessToken
	}
	current, err := a.Store.FindCurrentAuthority(ctx, id)
	if err != nil {
		return Authority{}, err
	}
	if current.AuthVersion != version {
		return Authority{}, ErrInvalidAccessToken
	}
	if current.Status != StatusActive {
		return Authority{}, ErrAccessDenied
	}
	return current, nil
}
