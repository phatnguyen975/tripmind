package bootstrap

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var enabledAgent = config.AgentPlanningConfig{Enabled: true, ProfileVersion: "bundle-1", PendingLimit: 1}

// FEAT-006-T13.4: a proposal for a full group writes a score and a rationale
// for every traveler and place in one turn, which took longer than 30 seconds
// with the real model. One model turn may now take up to 60 seconds, and the
// run's 90 active seconds still bound it.
func TestAgentModelWindowLeavesRoomForALargeAnswer(t *testing.T) {
	if agentModelWindow != 60*time.Second || agentModelWindow >= planning.AgentProcessingLimit {
		t.Errorf("model window = %v, want 60s and below the %v run limit", agentModelWindow, planning.AgentProcessingLimit)
	}
}

var modelValues = map[string]string{
	"AGENT_MODEL_PROFILE_VERSION": "bundle-1", "AGENT_MODEL_ENDPOINT": "https://model.invalid/chat/completions",
	"AGENT_MODEL_ID": "fake-model", "AGENT_MODEL_API_KEY": tripKey,
}

func settingsOf(values map[string]string) config.Settings {
	return func(name string) string { return values[name] }
}

// FEAT-006-T06.8-AC-01: a configured model is composed with the proposal and
// generation stages, whose prompt revisions the profile records.
func TestPlanningStagesRunBothStagesOnTheConfiguredModel(t *testing.T) {
	compose, err := planningStages(settingsOf(modelValues), enabledAgent, AgentStages{})
	if err != nil {
		t.Fatal(err)
	}
	stages := compose(nil)
	if !slices.Equal(stages.Stages, []string{"proposal", "generation"}) {
		t.Errorf("claimed stages = %q, want the proposal and generation stages", stages.Stages)
	}
	if stages.Execute == nil || stages.ResolveProfile == nil {
		t.Fatalf("stages run: %t, resolve: %t", stages.Execute != nil, stages.ResolveProfile != nil)
	}
	profile, err := stages.ResolveProfile(context.Background(), stages.ProfileVersion)
	if err != nil || profile.Model != "fake-model" || profile.PromptRevision != planning.AgentPromptRevision {
		t.Errorf("profile of %q = %+v, %v", stages.ProfileVersion, profile, err)
	}
}

// FEAT-006-T04.4-AC-01: without a model, or with Agent Mode off, nothing runs.
func TestPlanningStagesNeedAModelAndAgentMode(t *testing.T) {
	for name, tc := range map[string]struct {
		values map[string]string
		agent  config.AgentPlanningConfig
	}{
		"admission only": {map[string]string{"AGENT_MODEL_PROFILE_VERSION": "bundle-1"}, enabledAgent},
		"agent mode off": {map[string]string{"AGENT_MODEL_ENDPOINT": "not a URL"}, config.AgentPlanningConfig{}},
	} {
		compose, err := planningStages(settingsOf(tc.values), tc.agent, AgentStages{})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if stages := compose(nil); stages.Execute != nil || stages.ResolveProfile != nil || stages.ProfileVersion != "" {
			t.Errorf("%s composed stages under %q", name, stages.ProfileVersion)
		}
	}
}

// Stages that a caller supplies are not replaced by the configured model.
func TestSuppliedAgentStagesAreKept(t *testing.T) {
	supplied := AgentStages{ProfileVersion: "supplied-1"}
	compose, err := planningStages(settingsOf(modelValues), enabledAgent, supplied)
	if err != nil {
		t.Fatal(err)
	}
	if stages := compose(nil); stages.ProfileVersion != "supplied-1" || stages.Execute != nil {
		t.Errorf("supplied stages were replaced by %q", stages.ProfileVersion)
	}
}

// FEAT-006-T04.4-AC-03: a partly configured model stops startup, before the
// database opens, with an error that names the variable and quotes no value.
func TestIncompleteModelConfigurationStopsStartup(t *testing.T) {
	for _, missing := range []string{"AGENT_MODEL_ENDPOINT", "AGENT_MODEL_ID", "AGENT_MODEL_API_KEY"} {
		values := accountSettingsValues()
		maps.Copy(values, modelValues)
		values["AGENT_MODE_ENABLED"], values["AGENT_PENDING_LIMIT"] = "true", "1"
		// Nothing listens there: startup must stop before the database opens.
		values["DATABASE_URL"] = "postgres://tripmind@127.0.0.1:1/tripmind"
		delete(values, missing)
		_, closeHandler, err := NewHandler(context.Background(), settingsOf(values), "https://tripmind.example.test")
		if err == nil {
			closeHandler()
			t.Errorf("startup without %s succeeded", missing)
			continue
		}
		if !strings.Contains(err.Error(), missing) || strings.Contains(err.Error(), tripKey) ||
			strings.Contains(err.Error(), "model.invalid") {
			t.Errorf("startup without %s: %v", missing, err)
		}
	}
}
