package matchingscorer_test

import (
	"os/exec"
	"strings"
	"testing"
)

// TestScorerDoesNotDependOnPlanning covers FEAT-015-T02.2-AC-4: no direct or
// transitive import of the scorer reaches Itinerary Planning.
func TestScorerDoesNotDependOnPlanning(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	dependencies := strings.Fields(string(out))
	if len(dependencies) == 0 {
		t.Fatal("go list returned no packages")
	}
	for _, dependency := range dependencies {
		if strings.Contains(dependency, "/internal/modules/planning") {
			t.Errorf("the scorer depends on %s", dependency)
		}
	}
}
