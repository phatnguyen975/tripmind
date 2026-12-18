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
	encoded, err := json.Marshal((AgentAttemptEvidence{
		Tool:   private,
		Origin: private,
		Violations: []AgentEvidenceViolation{
			{Code: "outdoorRain", Date: "2027-01-01", PlaceID: "p015", StopID: "not-a-uuid"},
			{Code: private, Date: "invalid-date", PlaceID: private, StopID: "5a7b9c1d-3e5f-4a7b-9c1d-3e5f7a9b1c3d"},
		},
	}).Sanitized())
	if err != nil || strings.Contains(string(encoded), private) {
		t.Fatalf("unsafe evidence: %s, %v", encoded, err)
	}

	gotViolations := (AgentAttemptEvidence{
		Tool:   "validate_plan",
		Origin: "backend",
		Violations: []AgentEvidenceViolation{
			{Code: "outdoorRain", Date: "2027-01-01", PlaceID: "p015", StopID: "not-a-uuid"},
			{Code: private, Date: "not-a-date", PlaceID: "p016", StopID: "5a7b9c1d-3e5f-4a7b-9c1d-3e5f7a9b1c3d"},
		},
	}).Sanitized()
	if len(gotViolations.Violations) != 1 {
		t.Fatalf("sanitized violations = %+v, want 1 valid item", gotViolations.Violations)
	}
	v := gotViolations.Violations[0]
	if v.Code != "outdoorRain" || v.Date != "2027-01-01" || v.PlaceID != "p015" || v.StopID != "" {
		t.Fatalf("sanitized violation = %+v", v)
	}
}
