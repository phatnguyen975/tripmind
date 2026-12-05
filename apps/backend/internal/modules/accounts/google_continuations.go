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

const (
	GoogleContactContinuationPurpose      = "google-contact-v1"
	GoogleLinkContinuationPurpose         = "google-link-v1"
	GoogleVerificationContinuationPurpose = "google-verification-v1"

	GoogleContinuationLifetime             = 5 * time.Minute
	GoogleVerificationContinuationLifetime = ActivationCodeLifetime
)

var ErrInvalidGoogleContinuation = errors.New("invalid google continuation")

// GoogleContinuation is a verified short-lived proof for one Google follow-up.
// Name and PictureURL are only carried by the contact-email proof so fresh
// pending registration can initialize the Google profile.
type GoogleContinuation struct {
	Purpose    string
	Subject    string
	AccountID  string
	StartedAt  *time.Time
	ExpiresAt  time.Time
	Name       string
	PictureURL *string
}

// GoogleContinuations signs purpose-bound Google follow-up proofs with the
// registration key, so no additional secret is required.
type GoogleContinuations struct{ key []byte }

func NewGoogleContinuations(key []byte) GoogleContinuations {
	return GoogleContinuations{key: bytes.Clone(key)}
}

func (c GoogleContinuations) Issue(purpose, subject, accountID string, startedAt *time.Time, expiresAt time.Time) (string, error) {
	return c.IssueProfile(purpose, subject, accountID, startedAt, expiresAt, "", nil)
}

// IssueProfile issues a continuation that also carries the verified Google
// profile for pending registration.
func (c GoogleContinuations) IssueProfile(purpose, subject, accountID string, startedAt *time.Time, expiresAt time.Time, name string, pictureURL *string) (string, error) {
	if !validGoogleContinuationShape(purpose, subject, accountID, startedAt) || len(c.key) < 32 ||
		expiresAt.IsZero() || (startedAt != nil && expiresAt.After(startedAt.Add(RegistrationLifetime))) ||
		len(name) > 512 || !safeContinuationPicture(pictureURL) {
		return "", ErrInvalidGoogleContinuation
	}
	payload := googleContinuationPayload{
		Purpose: purpose, Subject: subject, AccountID: accountID, ExpiresAt: expiresAt.UTC(),
		Name: name, PictureURL: pictureURL,
	}
	if startedAt != nil {
		utc := startedAt.UTC()
		payload.StartedAt = &utc
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", ErrInvalidGoogleContinuation
	}
	body := base64.RawURLEncoding.EncodeToString(encoded)
	raw := body + "." + base64.RawURLEncoding.EncodeToString(c.sign(body))
	if len(raw) > 4096 {
		return "", ErrInvalidGoogleContinuation
	}
	return raw, nil
}

func (c GoogleContinuations) Parse(raw string, now time.Time) (GoogleContinuation, error) {
	if len(c.key) < 32 || len(raw) == 0 || len(raw) > 4096 {
		return GoogleContinuation{}, ErrInvalidGoogleContinuation
	}
	body, signature, ok := strings.Cut(raw, ".")
	if !ok {
		return GoogleContinuation{}, ErrInvalidGoogleContinuation
	}
	got, err := base64.RawURLEncoding.Strict().DecodeString(signature)
	if err != nil || !hmac.Equal(got, c.sign(body)) {
		return GoogleContinuation{}, ErrInvalidGoogleContinuation
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(body)
	if err != nil {
		return GoogleContinuation{}, ErrInvalidGoogleContinuation
	}
	var payload googleContinuationPayload
	if json.Unmarshal(decoded, &payload) != nil ||
		!validGoogleContinuationShape(payload.Purpose, payload.Subject, payload.AccountID, payload.StartedAt) ||
		len(payload.Name) > 512 || !safeContinuationPicture(payload.PictureURL) ||
		payload.ExpiresAt.IsZero() || !now.Before(payload.ExpiresAt) {
		return GoogleContinuation{}, ErrInvalidGoogleContinuation
	}
	return GoogleContinuation{
		Purpose: payload.Purpose, Subject: payload.Subject, AccountID: payload.AccountID,
		StartedAt: payload.StartedAt, ExpiresAt: payload.ExpiresAt.UTC(),
		Name: payload.Name, PictureURL: payload.PictureURL,
	}, nil
}

func (c GoogleContinuations) sign(body string) []byte {
	mac := hmac.New(sha256.New, c.key)
	mac.Write([]byte(body))
	return mac.Sum(nil)
}

type googleContinuationPayload struct {
	Purpose    string     `json:"p"`
	Subject    string     `json:"s"`
	AccountID  string     `json:"a,omitempty"`
	StartedAt  *time.Time `json:"g,omitempty"`
	ExpiresAt  time.Time  `json:"e"`
	Name       string     `json:"n,omitempty"`
	PictureURL *string    `json:"u,omitempty"`
}

func safeContinuationPicture(pictureURL *string) bool {
	if pictureURL == nil {
		return true
	}
	raw := *pictureURL
	return len(raw) <= 2048 && strings.HasPrefix(raw, "https://") && !strings.ContainsAny(raw, " \t\r\n")
}

func validGoogleContinuationShape(purpose, subject, accountID string, startedAt *time.Time) bool {
	if subject == "" || len(subject) > 256 || len(accountID) > 128 {
		return false
	}
	switch purpose {
	case GoogleContactContinuationPurpose:
		return accountID == "" && startedAt == nil
	case GoogleLinkContinuationPurpose:
		return accountID != "" && startedAt == nil
	case GoogleVerificationContinuationPurpose:
		return accountID != "" && startedAt != nil && !startedAt.IsZero()
	default:
		return false
	}
}
