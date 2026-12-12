package planning

import "time"

type AgentAttemptEvidence struct {
	Tool           string `json:"tool,omitempty"`
	Origin         string `json:"origin,omitempty"`
	ArgumentsValid *bool  `json:"argumentsValid,omitempty"`
	InputTokens    *int64 `json:"inputTokens,omitempty"`
	OutputTokens   *int64 `json:"outputTokens,omitempty"`
	CostMicros     *int64 `json:"costMicros,omitempty"`
}

func (e AgentAttemptEvidence) Sanitized() AgentAttemptEvidence {
	return AgentAttemptEvidence{}
}

type AgentRunEvidence struct {
	RunID             string
	Stage             string
	StageRevision     int64
	SelectionRevision *int64
	EventNo           int64
	Kind              string
	Outcome           string
	At                time.Time
	Duration          time.Duration
	Attempt           AgentAttemptEvidence
}
