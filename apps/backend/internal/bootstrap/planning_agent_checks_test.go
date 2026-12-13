package bootstrap

import (
	"maps"
	"slices"
	"testing"
)

// FEAT-006-T03.5-AC-02: a stage owner gets the two mandatory check tools under
// the names the gateway dispatches.
func TestPlanningAgentChecksBindsTheMandatoryTools(t *testing.T) {
	handlers := PlanningAgentChecks(nil, nil, nil, nil)
	if got := slices.Sorted(maps.Keys(handlers)); !slices.Equal(got, []string{"compute_cost", "validate_plan"}) {
		t.Fatalf("tools = %v", got)
	}
	for name, handler := range handlers {
		if handler == nil {
			t.Errorf("%s has no handler", name)
		}
	}
}
