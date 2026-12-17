package planning

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrSharedScheduleRevisionStale reports a shared edit or update whose
	// expected revision no longer matches the schedule's current revision.
	ErrSharedScheduleRevisionStale = errors.New("shared schedule revision is stale")
	// ErrSharedScheduleRequired reports an attempt to evaluate or update an
	// individual schedule through the shared editing endpoints.
	ErrSharedScheduleRequired = errors.New("shared editing requires a group schedule")
)

// SharedScheduleUpdateCommand names one atomic shared schedule update
// transaction and its lock scopes.
type SharedScheduleUpdateCommand struct {
	ScheduleID       string
	GroupID          string
	EditorID         string
	ExpectedRevision int64
	// AccountIDs are the accounts whose rows the update locks FOR SHARE:
	// the editor and every saved participant, deduplicated and sorted ascending.
	AccountIDs []string
	// CoveredYears are the civil years the trip covers, ascending, whether or
	// not a calendar release exists for them.
	CoveredYears []int
	At           time.Time
}

// LockedSharedScheduleUpdate is what an update transaction reads once its
// publication, account, group, and schedule locks are held.
type LockedSharedScheduleUpdate struct {
	Current  StoredSchedule
	Evidence Evidence
	Group    *GroupInputs
	// AccountEligibility reports whether each locked account is currently an
	// active member.
	AccountEligibility map[string]bool
}

// AcceptedSharedUpdate is the complete successor revision to persist atomically.
type AcceptedSharedUpdate struct {
	NextRevisionNo   int64
	AcceptedAt       time.Time
	AcceptedBy       string
	ReleaseID        string
	OriginPlaceID    string
	StartDate        LocalDate
	EndDate          LocalDate
	Days             []DayDocument
	BudgetVnd        int64
	Warnings         []StoredWarning
	Weather          WeatherEvidence
	OriginatingRunID *string
	Participants     []AcceptedParticipant
	Stops            []AcceptedStop
	CalendarVersions []string
}

// DecideSharedScheduleUpdate runs inside the update transaction after all
// locks are held. It returns the successor revision or an error to roll back.
type DecideSharedScheduleUpdate func(ctx context.Context, locked LockedSharedScheduleUpdate) (AcceptedSharedUpdate, error)
