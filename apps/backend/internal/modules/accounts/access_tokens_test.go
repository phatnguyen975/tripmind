package accounts

import (
	"bytes"
	"testing"
	"time"
)

func TestAccessTokens(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tokens := NewAccessTokens(bytes.Repeat([]byte{0x42}, 32))
	raw, err := tokens.Issue("example-account", 7, now)
	if err != nil {
		t.Fatal(err)
	}
	id, version, err := tokens.Verify(raw, now.Add(9*time.Minute))
	if err != nil || id != "example-account" || version != 7 {
		t.Fatal("valid token did not resolve to issued account and version")
	}
	if _, _, err := tokens.Verify(raw, now.Add(10*time.Minute)); err == nil {
		t.Fatal("accepted token at expiry")
	}
	other := NewAccessTokens(bytes.Repeat([]byte{0x43}, 32))
	if _, _, err := other.Verify(raw, now); err == nil {
		t.Fatal("accepted token signed by another key")
	}
}
