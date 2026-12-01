package accounts

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRegistrationReferenceBindsGenerationAndDeadline(t *testing.T) {
	started := time.Date(2030, 1, 1, 0, 0, 0, 123456000, time.UTC)
	refs := NewRegistrationReferences(bytes.Repeat([]byte{1}, 32))
	raw, err := refs.Issue("account-one", started)
	if err != nil || len(raw) == 0 || len(raw) > 512 {
		t.Fatal("expected bounded signed registration reference")
	}
	if err := refs.Verify(raw, "account-one", started, started.Add(24*time.Hour-time.Nanosecond)); err != nil {
		t.Fatal("reference must remain usable until its exclusive deadline")
	}
	for _, tc := range []struct {
		name, account   string
		generation, now time.Time
	}{
		{"other account", "account-two", started, started},
		{"other generation", "account-one", started.Add(time.Microsecond), started.Add(time.Second)},
		{"at deadline", "account-one", started, started.Add(24 * time.Hour)},
		{"after deadline", "account-one", started, started.Add(25 * time.Hour)},
		{"before generation", "account-one", started, started.Add(-time.Nanosecond)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if refs.Verify(raw, tc.account, tc.generation, tc.now) == nil {
				t.Fatal("invalid reference context accepted")
			}
		})
	}
}

func TestRegistrationReferenceRejectsForgery(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	refs := NewRegistrationReferences(key)
	started := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	raw, err := refs.Issue("account", started)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "malformed", strings.Repeat("x", 513), "x" + raw, raw + "x"} {
		if refs.Verify(invalid, "account", started, started) == nil {
			t.Fatal("forged reference accepted")
		}
	}
	other := NewRegistrationReferences(bytes.Repeat([]byte{2}, 32))
	if other.Verify(raw, "account", started, started) == nil {
		t.Fatal("wrong key accepted")
	}
	for _, change := range []string{"purpose", "expiry"} {
		ref := registrationReference{Purpose: registrationPurpose, AccountID: "account", StartedAt: started, ExpiresAt: started.Add(24 * time.Hour)}
		if change == "purpose" {
			ref.Purpose = "password-recovery"
		} else {
			ref.ExpiresAt = ref.ExpiresAt.Add(time.Hour)
		}
		payload, err := json.Marshal(ref)
		if err != nil {
			t.Fatal(err)
		}
		encoded := base64.RawURLEncoding.EncodeToString(payload)
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(encoded))
		forged := encoded + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
		if refs.Verify(forged, "account", started, started) == nil {
			t.Fatal("wrong purpose or deadline accepted despite valid signature")
		}
	}
	key[0] = 9
	if refs.Verify(raw, "account", started, started) != nil {
		t.Fatal("caller mutated owned signing key")
	}
	for _, short := range [][]byte{nil, make([]byte, 31)} {
		invalid := NewRegistrationReferences(short)
		if _, err := invalid.Issue("account", started); err == nil {
			t.Fatal("short signing key accepted")
		}
		if invalid.Verify(raw, "account", started, started) == nil {
			t.Fatal("short verification key accepted")
		}
	}
}

func TestRegistrationReferenceResolvesAuthenticatedGeneration(t *testing.T) {
	refs := NewRegistrationReferences(bytes.Repeat([]byte{1}, 32))
	started := time.Date(2030, 1, 1, 0, 0, 0, 123456000, time.UTC)
	raw, err := refs.Issue("account", started)
	if err != nil {
		t.Fatal(err)
	}
	got, err := refs.Parse(raw, started)
	if err != nil || got.AccountID != "account" || !got.StartedAt.Equal(started) {
		t.Fatal("signed generation could not be resolved")
	}
	for _, value := range []string{"", raw + "x"} {
		got, err := refs.Parse(value, started)
		if err == nil || got.AccountID != "" {
			t.Fatal("unauthenticated account identity returned")
		}
	}
	if _, err := refs.Parse(raw, started.Add(24*time.Hour)); err == nil {
		t.Fatal("expired identity returned")
	}
}
