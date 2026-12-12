package planning

import (
	"encoding/json"
	"time"
)

type AgentAttemptReport struct {
	Outcome           AgentAttemptOutcome
	Evidence          AgentAttemptEvidence
	OriginalArguments json.RawMessage
}

type AgentAttemptEvidence struct {
	Tool           string `json:"tool,omitempty"`
	Origin         string `json:"origin,omitempty"`
	ArgumentsValid *bool  `json:"argumentsValid,omitempty"`
	InputTokens    *int64 `json:"inputTokens,omitempty"`
	OutputTokens   *int64 `json:"outputTokens,omitempty"`
	CostMicros     *int64 `json:"costMicros,omitempty"`
}

func (e AgentAttemptEvidence) Sanitized() AgentAttemptEvidence {
	switch e.Tool {
	case "get_profile", "search_places", "get_menu", "get_travel_time", "get_weather", "compute_cost", "validate_plan":
	default:
		e.Tool = ""
	}
	switch e.Origin {
	case "model", "backend":
	default:
		e.Origin = ""
	}
	e.InputTokens = nonnegativeAgentUsage(e.InputTokens)
	e.OutputTokens = nonnegativeAgentUsage(e.OutputTokens)
	e.CostMicros = nonnegativeAgentUsage(e.CostMicros)
	return e
}

func nonnegativeAgentUsage(value *int64) *int64 {
	if value == nil || *value < 0 {
		return nil
	}
	copy := *value
	return &copy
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
