// Package matching implements companion matching consent, blocks, and member reports.
package matching

import (
	"errors"
	"time"
)

var (
	// ErrAccessDenied indicates the caller's role or status is not permitted.
	ErrAccessDenied = errors.New("matching access denied")
	// ErrConsentRequired indicates the member has not opted in to companion matching.
	ErrConsentRequired = errors.New("matching consent required")
	// ErrInterestsRequired indicates the member must save at least one interest tag before opting in.
	ErrInterestsRequired = errors.New("matching interests required")
	// ErrMemberNotFound indicates an unknown or non-member target account.
	ErrMemberNotFound = errors.New("matching member not found")
	// ErrSelfTarget indicates the caller targeted their own account.
	ErrSelfTarget = errors.New("cannot target own account")
	// ErrIdempotencyKeyReused indicates an Idempotency-Key was reused with different report content.
	ErrIdempotencyKeyReused = errors.New("idempotency key reused with different content")
	// ErrInvalidInput indicates a field validation failure.
	ErrInvalidInput = errors.New("invalid matching input")
	// ErrInvalidQuery indicates malformed, unknown, or out-of-range query parameters.
	ErrInvalidQuery = errors.New("invalid matching query")
	// ErrInvalidIdempotencyKey indicates a missing or malformed Idempotency-Key header.
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
)

// Actor identifies the authenticated account performing a matching operation.
type Actor struct {
	AccountID string
	Role      string
	Status    string
}

// IsActiveMember reports whether the actor is an active member account.
func (a Actor) IsActiveMember() bool {
	return a.Role == "member" && a.Status == "active"
}

// IsActiveAdmin reports whether the actor is an active administrator account.
func (a Actor) IsActiveAdmin() bool {
	return a.Role == "admin" && a.Status == "active"
}

// ConsentState represents the member's companion matching consent projection.
type ConsentState struct {
	OptedIn      bool
	OptedInAt    *time.Time
	HasInterests bool
}

// AccountConsentRecord holds the current account attributes needed for consent checks.
type AccountConsentRecord struct {
	Role         string
	Status       string
	OptedInAt    *time.Time
	HasInterests bool
}
