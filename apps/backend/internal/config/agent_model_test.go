package config

import (
	"strings"
	"testing"
)

func agentModelSettings(changes map[string]string) Settings {
	values := map[string]string{
		"AGENT_MODEL_PROFILE_VERSION": "bundle-1",
		"AGENT_MODEL_ENDPOINT":        "https://models.example.test/v1beta/openai/chat/completions",
		"AGENT_MODEL_ID":              "fake-model",
		"AGENT_MODEL_API_KEY":         "fake-key",
	}
	for name, value := range changes {
		values[name] = value
	}
	return func(name string) string { return values[name] }
}

// FEAT-006-T03.6-AC-01
func TestAgentModelReadsTheDeploymentBundle(t *testing.T) {
	for _, endpoint := range []string{
		"https://models.example.test/v1beta/openai/chat/completions",
		"http://127.0.0.1:8099/chat/completions",
		"http://localhost:8099/v1/chat/completions",
	} {
		got, err := agentModelSettings(map[string]string{"AGENT_MODEL_ENDPOINT": endpoint}).AgentModel()
		want := AgentModelConfig{ProfileVersion: "bundle-1", Endpoint: endpoint, Model: "fake-model", APIKey: "fake-key"}
		if err != nil || got != want {
			t.Errorf("%s: config = %+v, %v", endpoint, got, err)
		}
	}
}

// FEAT-006-T03.6-AC-01
func TestAgentModelRefusesAnUnsafeOrIncompleteBundle(t *testing.T) {
	cases := []struct{ name, variable, value string }{
		{"no version", "AGENT_MODEL_PROFILE_VERSION", " "},
		{"no model", "AGENT_MODEL_ID", ""},
		{"no key", "AGENT_MODEL_API_KEY", " "},
		{"a key with a line break", "AGENT_MODEL_API_KEY", "leaked-value\r\nX-Other: 1"},
		{"no endpoint", "AGENT_MODEL_ENDPOINT", ""},
		{"plain HTTP off loopback", "AGENT_MODEL_ENDPOINT", "http://leaked-value.test/chat/completions"},
		{"credentials in the URL", "AGENT_MODEL_ENDPOINT", "https://user:leaked-value@models.example.test/chat/completions"},
		{"a key in the query", "AGENT_MODEL_ENDPOINT", "https://models.example.test/chat/completions?key=leaked-value"},
		{"a fragment", "AGENT_MODEL_ENDPOINT", "https://models.example.test/chat/completions#leaked-value"},
		{"another operation", "AGENT_MODEL_ENDPOINT", "https://models.example.test/leaked-value"},
		{"no host", "AGENT_MODEL_ENDPOINT", "https:///chat/completions"},
	}
	for _, tc := range cases {
		got, err := agentModelSettings(map[string]string{tc.variable: tc.value}).AgentModel()
		if err == nil || got != (AgentModelConfig{}) {
			t.Errorf("%s: config = %+v, %v; want an error", tc.name, got, err)
			continue
		}
		if !strings.Contains(err.Error(), tc.variable) || strings.Contains(err.Error(), "leaked-value") {
			t.Errorf("%s: error = %q, want it to name the variable and no value", tc.name, err)
		}
	}
}

// FEAT-006-T04.4-AC-01: any model setting means a model is meant, so that an
// incomplete one is reported. The profile version alone only labels admission.
func TestAgentModelConfiguredByAnyOfItsOwnSettings(t *testing.T) {
	only := func(name string) Settings {
		return func(asked string) string { return map[string]string{name: "value"}[asked] }
	}
	if only("AGENT_MODEL_PROFILE_VERSION").AgentModelConfigured() {
		t.Error("the profile version alone configures a model")
	}
	for _, name := range []string{"AGENT_MODEL_ENDPOINT", "AGENT_MODEL_ID", "AGENT_MODEL_API_KEY"} {
		if !only(name).AgentModelConfigured() {
			t.Errorf("%s does not configure a model", name)
		}
	}
}
