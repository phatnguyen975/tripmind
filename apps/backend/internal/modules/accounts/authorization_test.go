package accounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestAuthorizationChecksCurrentAccountEligibilityAndVersion(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	tokens := NewAccessTokens(make([]byte, 32))
	valid, err := tokens.Issue("account-1", 3, now)
	if err != nil {
		t.Fatal(err)
	}
	wrongVersion, err := tokens.Issue("account-1", 2, now)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name      string
		token     string
		authority Authority
		storeErr  error
		wantErr   error
	}{
		{name: "malformed token", token: "invalid", authority: Authority{AccountID: "account-1", Status: "active"}, wantErr: ErrInvalidAccessToken},
		{name: "revoked version", token: wrongVersion, authority: Authority{AccountID: "account-1", Status: "active", AuthVersion: 3}, wantErr: ErrInvalidAccessToken},
		{name: "ineligible account", token: valid, authority: Authority{AccountID: "account-1", Status: "suspended", AuthVersion: 3}, wantErr: ErrAccessDenied},
		{name: "lookup failure", token: valid, storeErr: errors.New("database unavailable")},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &authorityStoreStub{authority: test.authority, err: test.storeErr}
			service := Authorization{Tokens: tokens, Store: store}
			_, err := service.Authenticate(context.Background(), test.token, now)
			if test.storeErr != nil {
				if !errors.Is(err, test.storeErr) {
					t.Fatalf("Authenticate() error = %v, want store failure", err)
				}
			} else if !errors.Is(err, test.wantErr) {
				t.Fatalf("Authenticate() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestAuthorizationReturnsCurrentAuthority(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	tokens := NewAccessTokens(make([]byte, 32))
	token, err := tokens.Issue("account-1", 3, now)
	if err != nil {
		t.Fatal(err)
	}
	want := Authority{AccountID: "account-1", Role: "member", Status: "active", AuthVersion: 3}
	service := Authorization{Tokens: tokens, Store: &authorityStoreStub{authority: want}}

	got, err := service.Authenticate(context.Background(), token, now)
	if err != nil || got != want {
		t.Fatalf("Authenticate() = (%#v, %v), want (%#v, nil)", got, err, want)
	}
}

type authorityStoreStub struct {
	authority Authority
	err       error
}

func (s *authorityStoreStub) FindCurrentAuthority(context.Context, string) (Authority, error) {
	return s.authority, s.err
}
