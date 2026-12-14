package main

import (
	"bytes"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func TestExpiringAccessTokenExpiresAfterItsLifetime(t *testing.T) {
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{7}, 32))
	now := time.Date(2026, time.March, 2, 9, 0, 0, 0, time.UTC)

	token, err := expiringAccessToken(tokens, "account-1", 3, now, 12*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	accountID, version, err := tokens.Verify(token, now.Add(11*time.Second))
	if err != nil || accountID != "account-1" || version != 3 {
		t.Fatalf("before expiry: account %q, version %d, error %v", accountID, version, err)
	}
	if _, _, err := tokens.Verify(token, now.Add(13*time.Second)); err == nil {
		t.Fatal("the token is still accepted after its lifetime")
	}
}
