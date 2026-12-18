package planning

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

type AgentAttemptReport struct {
	Outcome           AgentAttemptOutcome
	Evidence          AgentAttemptEvidence
	OriginalArguments json.RawMessage
}

// AgentEvidenceViolation is a sanitized validation violation recorded in
// agent_run_events.details without PII, personal caps, or raw messages.
type AgentEvidenceViolation struct {
	Code    string `json:"code"`
	Date    string `json:"date,omitempty"`
	PlaceID string `json:"placeId,omitempty"`
	StopID  string `json:"stopId,omitempty"`
}

type AgentAttemptEvidence struct {
	Tool           string                   `json:"tool,omitempty"`
	Origin         string                   `json:"origin,omitempty"`
	ArgumentsValid *bool                    `json:"argumentsValid,omitempty"`
	InputTokens    *int64                   `json:"inputTokens,omitempty"`
	OutputTokens   *int64                   `json:"outputTokens,omitempty"`
	CostMicros     *int64                   `json:"costMicros,omitempty"`
	Violations     []AgentEvidenceViolation `json:"violations,omitempty"`
}

func (e AgentAttemptEvidence) Sanitized() AgentAttemptEvidence {
	if !slices.Contains(agentTools, e.Tool) {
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
	if e.Tool != "validate_plan" || len(e.Violations) == 0 {
		e.Violations = nil
		return e
	}
	safe := make([]AgentEvidenceViolation, 0, len(e.Violations))
	for _, v := range e.Violations {
		if !isSafeEvidenceToken(v.Code) {
			continue
		}
		item := AgentEvidenceViolation{Code: v.Code}
		if _, err := time.Parse("2006-01-02", v.Date); err == nil {
			item.Date = v.Date
		}
		if isSafeEvidenceToken(v.PlaceID) {
			item.PlaceID = v.PlaceID
		}
		if isEvidenceUUID(v.StopID) {
			item.StopID = strings.ToLower(v.StopID)
		}
		safe = append(safe, item)
	}
	if len(safe) == 0 {
		e.Violations = nil
	} else {
		e.Violations = safe
	}
	return e
}

func isSafeEvidenceToken(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func isEvidenceUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
				return false
			}
		}
	}
	return true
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
