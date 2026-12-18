package stopfeedback

import (
	"errors"
	"fmt"
	"time"
)

// Reason is a standardized traveler classification of a scheduled stop problem.
type Reason string

const (
	ReasonClosed     Reason = "closed"
	ReasonWrongPrice Reason = "wrong_price"
	ReasonTooFar     Reason = "too_far"
	ReasonPoorFit    Reason = "poor_fit"
)

// ValidReason reports whether r is one of the four supported stop-report reasons.
func ValidReason(r Reason) bool {
	switch r {
	case ReasonClosed, ReasonWrongPrice, ReasonTooFar, ReasonPoorFit:
		return true
	default:
		return false
	}
}

var (
	// ErrForbidden indicates an authenticated account that is not an active member.
	ErrForbidden = errors.New("stop feedback requires an active member account")
	// ErrAdminForbidden indicates an authenticated account that is not an active administrator.
	ErrAdminForbidden = errors.New("admin stop feedback requires an active administrator account")
	// ErrScheduleNotFound indicates an unknown, inaccessible, or unsaved schedule target.
	ErrScheduleNotFound = errors.New("schedule not found")
	// ErrStopNotFound indicates a stop ID absent from the schedule's current revision.
	ErrStopNotFound = errors.New("stop not found on current revision")
	// ErrDuplicateReport indicates an existing report for the same (reporter, schedule, revision, stop, reason).
	ErrDuplicateReport = errors.New("duplicate stop report")
	// ErrInvalidInput indicates a malformed submission field.
	ErrInvalidInput = errors.New("invalid stop report input")
	// ErrInvalidQuery indicates unsupported, repeated, or malformed list query parameters.
	ErrInvalidQuery = errors.New("invalid stop report query")
	// ErrReportNotFound indicates an unknown or malformed stop report identifier.
	ErrReportNotFound = errors.New("stop report not found")
)

// StaleRevisionError indicates that the submitted revision is not the schedule's current revision.
type StaleRevisionError struct {
	CurrentRevision int64
}

func (e *StaleRevisionError) Error() string {
	return fmt.Sprintf("schedule revision is stale; current revision is %d", e.CurrentRevision)
}

// Actor identifies the authenticated caller evaluated by stop-feedback operations.
type Actor struct {
	AccountID string
	Role      string
	Status    string
}

func (a Actor) isActiveMember() bool {
	return a.Role == "member" && a.Status == "active"
}

func (a Actor) isActiveAdmin() bool {
	return a.Role == "admin" && a.Status == "active"
}

// GroupRef identifies the owning travel group for a group schedule.
type GroupRef struct {
	GroupID string
	Name    string
}

// PlaceSummary holds the bilingual place facts from the reported revision's checked release.
type PlaceSummary struct {
	PlaceID       string
	NameVI        string
	NameEN        *string
	IndoorOutdoor string
	Available     bool
}

// ReportedStop holds the accepted stop snapshot from the reported schedule revision.
type ReportedStop struct {
	StopID      string
	DayDate     string
	StartMinute int
	EndMinute   int
	Place       PlaceSummary
}

// Reporter identifies the member who submitted a stop report without exposing email or caps.
type Reporter struct {
	MemberID    string
	DisplayName string
}

// AdminReporter identifies the report submitter in administrator projections without exposing email or caps.
type AdminReporter struct {
	AccountID   string
	DisplayName string
}

// AdminReportSummary is the administrator list projection of an immutable stop report.
type AdminReportSummary struct {
	ReportID          string
	ScheduleID        string
	Revision          int64
	IsCurrentRevision bool
	Mode              string
	Scope             string
	Group             *GroupRef
	Stop              ReportedStop
	Reason            Reason
	Reporter          AdminReporter
	ReportedAt        time.Time
	OriginatingRunID  *string
}

// AgentToolCallEvidence is a sanitized tool-call or validation attempt from agent_run_events.
type AgentToolCallEvidence struct {
	EventNo        int64
	StageRevision  int64
	Tool           *string
	Origin         *string
	ArgumentsValid *bool
	Outcome        string
	RecordedAt     time.Time
	DurationMs     *int64
}

// AgentRepairEvidence is a sanitized repair round event from agent_run_events.
type AgentRepairEvidence struct {
	EventNo       int64
	StageRevision int64
	Round         int
	Outcome       string
	RecordedAt    time.Time
	DurationMs    *int64
}

// BlockedViolationEvidence is a sanitized validation violation recorded during generation or repair.
type BlockedViolationEvidence struct {
	EventNo *int64
	Code    string
	Date    *string
	PlaceID *string
	StopID  *string
}

// AgentRunEvidence holds durable, sanitized execution facts for an Agent Mode schedule revision.
type AgentRunEvidence struct {
	RunID             string
	Status            string
	ToolAttemptCount  int
	RepairRoundsUsed  int
	ProcessingMs      int
	ToolCalls         []AgentToolCallEvidence
	Repairs           []AgentRepairEvidence
	BlockedViolations []BlockedViolationEvidence
}

// AdminReportDetail is the administrator detail projection including optional sanitized run evidence.
type AdminReportDetail struct {
	Summary     AdminReportSummary
	RunEvidence *AgentRunEvidence
}

// ScheduleAccess summarizes schedule existence, current revision, and access state for tests and stores.
type ScheduleAccess struct {
	ScheduleID      string
	CurrentRevision int64
	Mode            string
	Scope           string
	Group           *GroupRef
	Accessible      bool
}

// TravelerReport is the traveler-facing projection of an immutable stop report.
// It strictly omits internal agent run provenance, emails, and personal caps.
type TravelerReport struct {
	ReportID          string
	ScheduleID        string
	Revision          int64
	IsCurrentRevision bool
	Mode              string
	Scope             string
	Group             *GroupRef
	Stop              ReportedStop
	Reason            Reason
	Reporter          Reporter
	IsOwnReport       bool
	ReportedAt        time.Time
}
