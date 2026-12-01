package accounts

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const RegistrationLifetime = 24 * time.Hour

var ErrInvalidRegistrationCredential = errors.New("invalid registration credential")

type RegistrationReferences struct{ key []byte }

// PendingRegistration identifies a signed generation; callers must recheck it under the account lock.
type PendingRegistration struct {
	AccountID string
	StartedAt time.Time
}

func NewRegistrationReferences(key []byte) RegistrationReferences {
	return RegistrationReferences{key: bytes.Clone(key)}
}

type registrationReference struct {
	Purpose   string    `json:"p"`
	AccountID string    `json:"a"`
	StartedAt time.Time `json:"s"`
	ExpiresAt time.Time `json:"e"`
}

const registrationPurpose = "member-registration-v1"

func (r RegistrationReferences) Issue(accountID string, startedAt time.Time) (string, error) {
	if len(r.key) < 32 || accountID == "" || len(accountID) > 128 || startedAt.IsZero() {
		return "", ErrInvalidRegistrationCredential
	}
	payload, err := json.Marshal(registrationReference{
		Purpose: registrationPurpose, AccountID: accountID,
		StartedAt: startedAt.UTC(), ExpiresAt: startedAt.Add(RegistrationLifetime).UTC(),
	})
	if err != nil {
		return "", ErrInvalidRegistrationCredential
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, r.key)
	mac.Write([]byte(encoded))
	raw := encoded + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if len(raw) > 512 {
		return "", ErrInvalidRegistrationCredential
	}
	return raw, nil
}

func (r RegistrationReferences) Verify(raw, accountID string, startedAt, now time.Time) error {
	ref, err := r.Parse(raw, now)
	if err != nil || ref.AccountID != accountID || !ref.StartedAt.Equal(startedAt) {
		return ErrInvalidRegistrationCredential
	}
	return nil
}

// Parse verifies authenticity and time bounds before returning a lookup identity.
// It does not prove current account eligibility or that the stored generation is unchanged.
func (r RegistrationReferences) Parse(raw string, now time.Time) (PendingRegistration, error) {
	if len(r.key) < 32 || len(raw) > 512 {
		return PendingRegistration{}, ErrInvalidRegistrationCredential
	}
	encoded, signature, ok := strings.Cut(raw, ".")
	if !ok {
		return PendingRegistration{}, ErrInvalidRegistrationCredential
	}
	got, err := base64.RawURLEncoding.Strict().DecodeString(signature)
	mac := hmac.New(sha256.New, r.key)
	mac.Write([]byte(encoded))
	if err != nil || !hmac.Equal(got, mac.Sum(nil)) {
		return PendingRegistration{}, ErrInvalidRegistrationCredential
	}
	payload, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return PendingRegistration{}, ErrInvalidRegistrationCredential
	}
	var ref registrationReference
	if json.Unmarshal(payload, &ref) != nil || ref.Purpose != registrationPurpose ||
		ref.AccountID == "" || ref.StartedAt.IsZero() ||
		!ref.ExpiresAt.Equal(ref.StartedAt.Add(RegistrationLifetime)) ||
		now.Before(ref.StartedAt) || !now.Before(ref.ExpiresAt) {
		return PendingRegistration{}, ErrInvalidRegistrationCredential
	}
	return PendingRegistration{AccountID: ref.AccountID, StartedAt: ref.StartedAt}, nil
}
