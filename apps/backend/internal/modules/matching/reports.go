package matching

import (
	"context"
	"crypto/sha256"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const maxReportReasonLength = 500

var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

// SubmitReportInput holds unvalidated caller input for submitting a member report.
type SubmitReportInput struct {
	IdempotencyKey   string
	ReportedMemberID string
	Reason           string
}

// CreateReportParams holds validated inputs and digest for storing a member report.
type CreateReportParams struct {
	Actor            Actor
	ReportID         string
	ReportedMemberID string
	Reason           string
	ReportedAt       time.Time
	IdempotencyKey   string
	CreateDigest     []byte
}

// MemberReport represents an immutable stored member report.
type MemberReport struct {
	ReportID         string
	ReportedMemberID string
	Reason           string
	ReportedAt       time.Time
}

// StoredMemberReport pairs a stored report with its idempotency digest for fake/unit testing.
type StoredMemberReport struct {
	Report       MemberReport
	CreateDigest []byte
}

// SubmitReportResult reports the stored member report and whether it was newly created.
type SubmitReportResult struct {
	Report  MemberReport
	Created bool
}

// ReportStore persists and replays immutable member reports.
type ReportStore interface {
	EnsureConsent(ctx context.Context, actor Actor) error
	CreateReport(ctx context.Context, params CreateReportParams) (SubmitReportResult, error)
}

// ReportService validates and submits immutable member reports.
type ReportService struct {
	Store ReportStore
	Now   func() time.Time
	NewID func() string
}

// EnsureConsent verifies the caller is an active member with matching consent.
func (s ReportService) EnsureConsent(ctx context.Context, actor Actor) error {
	if !actor.IsActiveMember() {
		return ErrAccessDenied
	}
	return s.Store.EnsureConsent(ctx, actor)
}

// Submit validates and stores an immutable member report with Idempotency-Key replay handling.
func (s ReportService) Submit(ctx context.Context, actor Actor, input SubmitReportInput) (SubmitReportResult, error) {
	if !actor.IsActiveMember() {
		return SubmitReportResult{}, ErrAccessDenied
	}
	if !idempotencyKeyPattern.MatchString(input.IdempotencyKey) {
		return SubmitReportResult{}, ErrInvalidIdempotencyKey
	}
	parsedTarget, err := uuid.Parse(input.ReportedMemberID)
	if err != nil {
		return SubmitReportResult{}, ErrInvalidInput
	}
	if parsedTarget.String() == actor.AccountID {
		return SubmitReportResult{}, ErrSelfTarget
	}
	trimmedReason := strings.TrimSpace(input.Reason)
	reasonLen := utf8.RuneCountInString(trimmedReason)
	if reasonLen < 1 || reasonLen > maxReportReasonLength {
		return SubmitReportResult{}, ErrInvalidInput
	}

	nowFn := s.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	newIDFn := s.NewID
	if newIDFn == nil {
		newIDFn = uuid.NewString
	}

	targetID := parsedTarget.String()
	digest := sha256.Sum256([]byte(targetID + ":" + trimmedReason))

	return s.Store.CreateReport(ctx, CreateReportParams{
		Actor:            actor,
		ReportID:         newIDFn(),
		ReportedMemberID: targetID,
		Reason:           trimmedReason,
		ReportedAt:       nowFn().UTC(),
		IdempotencyKey:   input.IdempotencyKey,
		CreateDigest:     digest[:],
	})
}
