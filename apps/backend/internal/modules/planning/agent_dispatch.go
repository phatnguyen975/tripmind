package planning

import "time"

type AgentDispatchRequest struct {
	Operation AgentOperation
	BatchSize int
	Window    time.Duration
}

type AgentDispatchReservation struct {
	RunID        string
	FirstEventNo int64
	AttemptCount int
	Deadline     time.Time
}

type AgentAttemptOutcome string

const (
	AgentAttemptSucceeded AgentAttemptOutcome = "succeeded"
	AgentAttemptRejected  AgentAttemptOutcome = "rejected"
	AgentAttemptFailed    AgentAttemptOutcome = "failed"
)

type AgentDispatchSettlement struct {
	CompletedAt time.Time
	Outcomes    []AgentAttemptOutcome
}
