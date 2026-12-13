package planning

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAgentAttemptEvidenceUsesSafeFields(t *testing.T) {
	valid := false
	zero, negative := int64(0), int64(-1)
	got := (AgentAttemptEvidence{Tool: "search_places", Origin: "model", ArgumentsValid: &valid,
		InputTokens: &zero, OutputTokens: &negative}).Sanitized()
	if got.Tool != "search_places" || got.Origin != "model" || got.ArgumentsValid == nil ||
		*got.ArgumentsValid || got.InputTokens == nil || *got.InputTokens != 0 ||
		got.OutputTokens != nil || got.CostMicros != nil {
		t.Fatalf("safe evidence = %+v", got)
	}
	private := "person@example.test secret prompt"
	encoded, err := json.Marshal((AgentAttemptEvidence{Tool: private, Origin: private}).Sanitized())
	if err != nil || strings.Contains(string(encoded), private) {
		t.Fatalf("unsafe evidence: %s, %v", encoded, err)
	}
}
