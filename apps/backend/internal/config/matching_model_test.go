package config

import (
	"strings"
	"testing"
	"time"
)

func matchingSettings(changes map[string]string) Settings {
	values := map[string]string{
		"MATCHING_MODEL_ENDPOINT": "https://models.example.test/v1beta/openai/chat/completions",
		"MATCHING_MODEL_ID":       "fake-matching-model",
		"MATCHING_MODEL_API_KEY":  "fake-matching-key",
	}
	for name, value := range changes {
		values[name] = value
	}
	return func(name string) string { return values[name] }
}

// TestMatchingModelReadsItsOwnSettings covers FEAT-015-T02.2-AC-4: the five
// MATCHING_MODEL_* settings, their defaults and no fallback to AGENT_MODEL_*.
func TestMatchingModelReadsItsOwnSettings(t *testing.T) {
	want := MatchingModelConfig{
		Endpoint: "https://models.example.test/v1beta/openai/chat/completions",
		Model:    "fake-matching-model", APIKey: "fake-matching-key",
		Timeout: 10 * time.Second, MaxInFlight: 4,
	}
	got, configured, err := matchingSettings(nil).MatchingModel()
	if err != nil || !configured || got != want {
		t.Errorf("defaults = %+v, %t, %v; want %+v", got, configured, err, want)
	}

	want.Timeout, want.MaxInFlight = 2500*time.Millisecond, 7
	got, configured, err = matchingSettings(map[string]string{
		"MATCHING_MODEL_TIMEOUT": "2500ms", "MATCHING_MODEL_MAX_IN_FLIGHT": "7",
	}).MatchingModel()
	if err != nil || !configured || got != want {
		t.Errorf("explicit bounds = %+v, %t, %v; want %+v", got, configured, err, want)
	}

	agentOnly := Settings(func(name string) string {
		if strings.HasPrefix(name, "AGENT_MODEL_") {
			return "https://agent.example.test/chat/completions"
		}
		return ""
	})
	if got, configured, err := agentOnly.MatchingModel(); err != nil || configured || got != (MatchingModelConfig{}) {
		t.Errorf("agent settings only = %+v, %t, %v; want unconfigured", got, configured, err)
	}
}

// TestMatchingModelRefusesAPartialOrUnsafeConfiguration covers
// FEAT-015-T02.2-AC-4: the error names the setting and never quotes a value.
func TestMatchingModelRefusesAPartialOrUnsafeConfiguration(t *testing.T) {
	cases := []struct{ name, variable, value string }{
		{"no endpoint", "MATCHING_MODEL_ENDPOINT", ""},
		{"no model", "MATCHING_MODEL_ID", " "},
		{"no key", "MATCHING_MODEL_API_KEY", ""},
		{"a key with a line break", "MATCHING_MODEL_API_KEY", "leaked-value\r\nX-Other: 1"},
		{"plain HTTP off loopback", "MATCHING_MODEL_ENDPOINT", "http://leaked-value.test/chat/completions"},
		{"a key in the query", "MATCHING_MODEL_ENDPOINT", "https://models.example.test/chat/completions?key=leaked-value"},
		{"an unreadable timeout", "MATCHING_MODEL_TIMEOUT", "leaked-value"},
		{"a zero timeout", "MATCHING_MODEL_TIMEOUT", "0s"},
		{"an unreadable limit", "MATCHING_MODEL_MAX_IN_FLIGHT", "leaked-value"},
		{"a zero limit", "MATCHING_MODEL_MAX_IN_FLIGHT", "0"},
	}
	for _, tc := range cases {
		got, configured, err := matchingSettings(map[string]string{tc.variable: tc.value}).MatchingModel()
		if err == nil || configured || got != (MatchingModelConfig{}) {
			t.Errorf("%s: config = %+v, %t, %v; want an error", tc.name, got, configured, err)
			continue
		}
		if !strings.Contains(err.Error(), tc.variable) {
			t.Errorf("%s: error %q does not name %s", tc.name, err, tc.variable)
		}
		if strings.Contains(err.Error(), "leaked-value") || strings.Contains(err.Error(), "fake-matching-key") {
			t.Errorf("%s: error quotes a value: %q", tc.name, err)
		}
	}
}
