package accounts

import (
	"errors"
	"testing"
	"time"
)

func testContinuationKey() []byte {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	return key
}

func TestGoogleContinuationsRoundTripPurposeBoundProofs(t *testing.T) {
	now := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	continuations := NewGoogleContinuations(testContinuationKey())
	started := now.Add(-time.Minute)
	for _, tc := range []struct {
		name      string
		purpose   string
		accountID string
		startedAt *time.Time
	}{
		{"contact", GoogleContactContinuationPurpose, "", nil},
		{"link", GoogleLinkContinuationPurpose, "account-id", nil},
		{"verification", GoogleVerificationContinuationPurpose, "account-id", &started},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, err := continuations.Issue(tc.purpose, "subject", tc.accountID, tc.startedAt, now.Add(5*time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := continuations.Parse(token, now)
			if err != nil {
				t.Fatalf("parse issued continuation: %v", err)
			}
			if parsed.Purpose != tc.purpose || parsed.Subject != "subject" || parsed.AccountID != tc.accountID {
				t.Fatalf("parsed continuation = %#v", parsed)
			}
			if !parsed.ExpiresAt.Equal(now.Add(5 * time.Minute)) {
				t.Fatalf("continuation expiry = %v", parsed.ExpiresAt)
			}
			if (parsed.StartedAt == nil) != (tc.startedAt == nil) {
				t.Fatalf("continuation start = %v", parsed.StartedAt)
			}
		})
	}
}

func TestGoogleContinuationsRejectTamperingAndExpiry(t *testing.T) {
	now := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	continuations := NewGoogleContinuations(testContinuationKey())
	token, err := continuations.Issue(GoogleContactContinuationPurpose, "subject", "", nil, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	other := NewGoogleContinuations(func() []byte {
		key := testContinuationKey()
		key[0] ^= 0xff
		return key
	}())
	for _, tc := range []struct {
		name  string
		value string
		at    time.Time
		key   GoogleContinuations
	}{
		{"tampered", token + "x", now, continuations},
		{"other key", token, now, other},
		{"expired", token, now.Add(time.Minute), continuations},
		{"malformed", "not-a-continuation", now, continuations},
		{"empty", "", now, continuations},
		{"short key", token, now, NewGoogleContinuations([]byte("short"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.key.Parse(tc.value, tc.at); !errors.Is(err, ErrInvalidGoogleContinuation) {
				t.Fatalf("parse error = %v", err)
			}
		})
	}
}

func TestGoogleContinuationsRejectInvalidShapes(t *testing.T) {
	now := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	continuations := NewGoogleContinuations(testContinuationKey())
	started := now
	for _, tc := range []struct {
		name      string
		purpose   string
		subject   string
		accountID string
		startedAt *time.Time
		expiresAt time.Time
	}{
		{"unknown purpose", "other", "subject", "", nil, now.Add(time.Minute)},
		{"blank subject", GoogleContactContinuationPurpose, "", "", nil, now.Add(time.Minute)},
		{"contact with account", GoogleContactContinuationPurpose, "subject", "account", nil, now.Add(time.Minute)},
		{"link without account", GoogleLinkContinuationPurpose, "subject", "", nil, now.Add(time.Minute)},
		{"verification without start", GoogleVerificationContinuationPurpose, "subject", "account", nil, now.Add(time.Minute)},
		{"missing expiry", GoogleContactContinuationPurpose, "subject", "", nil, time.Time{}},
		{"beyond registration window", GoogleVerificationContinuationPurpose, "subject", "account", &started, now.Add(RegistrationLifetime + time.Second)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := continuations.Issue(tc.purpose, tc.subject, tc.accountID, tc.startedAt, tc.expiresAt); !errors.Is(err, ErrInvalidGoogleContinuation) {
				t.Fatalf("issue error = %v", err)
			}
		})
	}
}
