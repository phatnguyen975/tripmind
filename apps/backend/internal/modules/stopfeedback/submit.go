package stopfeedback

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// SubmitInput captures a traveler's stop-report submission.
type SubmitInput struct {
	ScheduleID string
	Revision   int64
	StopID     string
	Reason     Reason
}

// CreateReportParams holds validated inputs passed to SubmitStore.
type CreateReportParams struct {
	ReportID   string
	Actor      Actor
	ScheduleID string
	Revision   int64
	StopID     string
	Reason     Reason
	ReportedAt time.Time
}

// SubmitStore persists a new immutable stop report while enforcing schedule access,
// revision currency, stop membership, and per-reason uniqueness atomically.
type SubmitStore interface {
	CreateStopReport(ctx context.Context, params CreateReportParams) (TravelerReport, error)
}

// Submitter validates and records immutable traveler stop reports.
type Submitter struct {
	Store SubmitStore
	Now   func() time.Time
	NewID func() string
}

// Submit records one immutable stop report on the current revision of an accessible schedule.
func (s Submitter) Submit(ctx context.Context, actor Actor, input SubmitInput) (TravelerReport, error) {
	if !actor.isActiveMember() {
		return TravelerReport{}, ErrForbidden
	}
	if _, err := uuid.Parse(input.ScheduleID); err != nil {
		return TravelerReport{}, ErrScheduleNotFound
	}
	if input.Revision <= 0 || !ValidReason(input.Reason) {
		return TravelerReport{}, ErrInvalidInput
	}
	if _, err := uuid.Parse(input.StopID); err != nil {
		return TravelerReport{}, ErrInvalidInput
	}

	nowFn := s.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	idFn := s.NewID
	if idFn == nil {
		idFn = uuid.NewString
	}

	return s.Store.CreateStopReport(ctx, CreateReportParams{
		ReportID:   idFn(),
		Actor:      actor,
		ScheduleID: input.ScheduleID,
		Revision:   input.Revision,
		StopID:     input.StopID,
		Reason:     input.Reason,
		ReportedAt: nowFn().UTC(),
	})
}
