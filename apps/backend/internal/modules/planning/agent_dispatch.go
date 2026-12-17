package planning

import "time"

// AgentDispatchRequest describes one model call, one complete optional tool
// round, a mandatory check, or the start of a repair. Window is the maximum
// time the caller requests for this work.
type AgentDispatchRequest struct {
	Operation AgentOperation
	BatchSize int
	Window    time.Duration
}

// AgentDispatchReservation is usable only after the store commits. Each
// attempt owns one consecutive event number beginning at FirstEventNo.
// The dispatcher must apply Deadline to the entire reserved work unit.
type AgentDispatchReservation struct {
	RunID        string
	FirstEventNo int64
	AttemptCount int
	Deadline     time.Time
	// Usage is the cumulative charge after this reservation.
	Usage AgentUsage
}

type AgentAttemptOutcome string

const (
	AgentAttemptSucceeded AgentAttemptOutcome = "succeeded"
	AgentAttemptRejected  AgentAttemptOutcome = "rejected"
	AgentAttemptFailed    AgentAttemptOutcome = "failed"
)

// AgentDispatchSettlement reports the observed finish time and safe outcomes
// in the same order as the reserved attempts. An exact replay is safe.
type AgentDispatchSettlement struct {
	CompletedAt time.Time
	Outcomes    []AgentAttemptOutcome
	Evidence    []AgentAttemptEvidence
}
