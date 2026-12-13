package bootstrap

import (
	"context"
	"errors"
	"strings"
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
	client, stages, err := PlanningAgentModel(settings, "prompts-1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.ResolveProfile(context.Background(), stages.ProfileVersion)
	want := planning.AgentExecutionProfile{
		Version: "bundle-1", Provider: "gemini", Model: "fake-model", Endpoint: settings.Endpoint,
		PromptRevision: "prompts-1", ToolSchemaRevision: planning.AgentToolSchemaRevision(),
	}.Pinned()
	if stages.ProfileVersion != want.Version || stages.Execute != nil {
		t.Errorf("stages admit under %q with a stage of their own: %t", stages.ProfileVersion, stages.Execute != nil)
	}
	if err != nil || got != want {
		t.Errorf("profile = %+v, %v; want %+v", got, err, want)
	}
	if _, _, err := PlanningAgentModel(settings, ""); err == nil {
		t.Error("a bundle without a prompt revision was built")
	}
	unlabelled := settings
	unlabelled.ProfileVersion = " "
	if _, _, err := PlanningAgentModel(unlabelled, "prompts-1"); err == nil {
		t.Error("a bundle without a label was built")
	}
}

// FEAT-006-T03 review CMP-01: runs are admitted under the version of the
// deployed bundle, and only the same bundle resolves it again.
func TestAdmittedProfileVersionResolvesOnlyOnItsBundle(t *testing.T) {
	deploy := func(change func(*config.AgentModelConfig), prompts string) (string, func(string) error) {
		t.Helper()
		settings := config.AgentModelConfig{
			ProfileVersion: "bundle-1", Endpoint: "https://models.example.test/chat/completions", Model: "fake-model", APIKey: "fake-key",
		}
		change(&settings)
		_, stages, err := PlanningAgentModel(settings, prompts)
		if err != nil {
			t.Fatal(err)
		}
		services := planningServices(nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))},
			config.AgentPlanningConfig{Enabled: true, ProfileVersion: settings.ProfileVersion, PendingLimit: 1}, stages, nil)
		admissions, ok := services.AgentStart.(planning.AgentAdmissions)
		if !ok {
			t.Fatalf("admission is %T", services.AgentStart)
		}
		return admissions.ProfileVersion, func(version string) error {
			_, err := stages.ResolveProfile(context.Background(), version)
			return err
		}
	}
	unchanged := func(*config.AgentModelConfig) {}
	recorded, resolve := deploy(unchanged, "prompts-1")
	if err := resolve(recorded); err != nil {
		t.Errorf("the admitting bundle does not resolve %q: %v", recorded, err)
	}
	if restarted, _ := deploy(unchanged, "prompts-1"); restarted != recorded {
		t.Errorf("a restart records %q instead of %q", restarted, recorded)
	}
	if err := resolve("bundle-1"); !errors.Is(err, planning.ErrAgentProfileUnavailable) {
		t.Errorf("the bare label resolves: %v", err)
	}
	for name, change := range map[string]struct {
		settings func(*config.AgentModelConfig)
		prompts  string
	}{
		"prompts":  {unchanged, "prompts-2"},
		"model":    {func(c *config.AgentModelConfig) { c.Model = "other-model" }, "prompts-1"},
		"endpoint": {func(c *config.AgentModelConfig) { c.Endpoint = "https://other.example.test/chat/completions" }, "prompts-1"},
	} {
		_, other := deploy(change.settings, change.prompts)
		if err := other(recorded); !errors.Is(err, planning.ErrAgentProfileUnavailable) {
			t.Errorf("changed %s: the recorded version resolves (%v)", name, err)
		}
	}
	// Admission without a stage implementation keeps the configured label.
	plain := planningServices(nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))},
		config.AgentPlanningConfig{Enabled: true, ProfileVersion: "local-v1", PendingLimit: 1}, AgentStages{}, nil)
	if got := plain.AgentStart.(planning.AgentAdmissions).ProfileVersion; got != "local-v1" {
		t.Errorf("admission only records %q", got)
	}
}
