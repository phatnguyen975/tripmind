package planning

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// FEAT-006-T03.6-AC-02
func TestAgentToolDeclarationsFollowTheStageAllowlist(t *testing.T) {
	cases := []struct {
		stage  string
		checks bool
		want   []string
	}{
		{"proposal", true, []string{"get_profile", "search_places", "get_menu"}},
		{"generation", false, []string{"get_menu", "get_travel_time", "get_weather"}},
		{"repair", true, []string{"get_menu", "get_travel_time", "get_weather", "compute_cost", "validate_plan"}},
	}
	for _, tc := range cases {
		declarations, err := AgentToolDeclarations(tc.stage, tc.checks)
		if err != nil {
			t.Fatalf("%s: %v", tc.stage, err)
		}
		var names []string
		for _, declaration := range declarations {
			names = append(names, declaration.Name)
			var parameters map[string]any
			if declaration.Description == "" || json.Unmarshal(declaration.Parameters, &parameters) != nil ||
				strings.Contains(string(declaration.Parameters), `"$ref"`) {
				t.Errorf("%s declaration = %q %s", declaration.Name, declaration.Description, declaration.Parameters)
			}
		}
		if !slices.Equal(names, tc.want) {
			t.Errorf("%s checks=%t declares %v, want %v", tc.stage, tc.checks, names, tc.want)
		}
	}
	if declarations, err := AgentToolDeclarations("confirmation", true); err == nil {
		t.Errorf("a stage without tools declares %v, want an error", declarations)
	}
}

// FEAT-006-T03.6-AC-02
func TestAgentStageOutputSchemaNamesTheStageDefinition(t *testing.T) {
	cases := map[string]struct{ name, field string }{
		"proposal":   {"proposal", "candidates"},
		"generation": {"draft", "stops"},
		"repair":     {"draft", "stops"},
	}
	for stage, want := range cases {
		name, schema, err := AgentStageOutputSchema(stage)
		var document struct {
			Required []string `json:"required"`
		}
		if err != nil || name != want.name || json.Unmarshal(schema, &document) != nil || !slices.Contains(document.Required, want.field) {
			t.Errorf("%s output = %q %s, %v", stage, name, schema, err)
		}
	}
	if name, _, err := AgentStageOutputSchema("confirmation"); err == nil {
		t.Errorf("a stage without output gives %q, want an error", name)
	}
}

// FEAT-006-T03.6-AC-04: each failure reads as its own safe outcome.
func TestAgentModelErrorNamesOnlyTheFailure(t *testing.T) {
	want := map[AgentProviderFailure]string{
		AgentProviderThrottled:       "model provider failure: throttled",
		AgentProviderQuotaExhausted:  "model provider failure: quota exhausted",
		AgentProviderSpendCapReached: "model provider failure: spending cap reached",
		AgentProviderUnavailable:     "model provider failure: unavailable",
	}
	for failure, message := range want {
		if got := (&AgentModelError{Failure: failure}).Error(); got != message {
			t.Errorf("failure %d = %q, want %q", failure, got, message)
		}
	}
}
