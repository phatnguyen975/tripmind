package bootstrap

import (
	"context"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// FEAT-006-T03.6-AC-01: the bundle pins the runtime schemas and the prompts of
// its stage owner.
func TestPlanningAgentModelPinsTheConfiguredBundle(t *testing.T) {
	settings := config.AgentModelConfig{
		ProfileVersion: "bundle-1", Endpoint: "https://models.example.test/chat/completions", Model: "fake-model", APIKey: "fake-key",
	}
	client, err := PlanningAgentModel(settings, "prompts-1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.ResolveProfile(context.Background(), "bundle-1")
	want := planning.AgentExecutionProfile{
		Version: "bundle-1", Provider: "gemini", Model: "fake-model", Endpoint: settings.Endpoint,
		PromptRevision: "prompts-1", ToolSchemaRevision: planning.AgentToolSchemaRevision(),
	}
	if err != nil || got != want {
		t.Errorf("profile = %+v, %v; want %+v", got, err, want)
	}
	if _, err := PlanningAgentModel(settings, ""); err == nil {
		t.Error("a bundle without a prompt revision was built")
	}
}
