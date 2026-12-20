package config

import (
	"os"
	"strings"
	"testing"
)

func TestAgentPlanningConfiguration(t *testing.T) {
	for _, tt := range []struct {
		name, enabled, profile, limit, processing, errorKey string
		want                                                AgentPlanningConfig
	}{
		{name: "disabled ignores admission values", limit: "bad"},
		{name: "enabled", enabled: "true", profile: " profile-v1 ", limit: "20",
			want: AgentPlanningConfig{Enabled: true, ProfileVersion: "profile-v1", PendingLimit: 20, ProcessingLimit: 2}},
		{name: "processing override", enabled: "true", profile: "profile-v1", limit: "20", processing: "1",
			want: AgentPlanningConfig{Enabled: true, ProfileVersion: "profile-v1", PendingLimit: 20, ProcessingLimit: 1}},
		{name: "invalid processing bound", enabled: "true", profile: "profile-v1", limit: "20", processing: "0", errorKey: "AGENT_PROCESSING_LIMIT"},
		{name: "invalid gate", enabled: "yes", errorKey: "AGENT_MODE_ENABLED"},
		{name: "missing profile", enabled: "true", limit: "20", errorKey: "AGENT_MODEL_PROFILE_VERSION"},
		{name: "missing bound", enabled: "true", profile: "profile-v1", errorKey: "AGENT_PENDING_LIMIT"},
		{name: "zero bound", enabled: "true", profile: "profile-v1", limit: "0", errorKey: "AGENT_PENDING_LIMIT"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			values := map[string]string{
				"AGENT_MODE_ENABLED": tt.enabled, "AGENT_MODEL_PROFILE_VERSION": tt.profile, "AGENT_PENDING_LIMIT": tt.limit,
				"AGENT_PROCESSING_LIMIT": tt.processing,
			}
			got, err := Settings(func(key string) string { return values[key] }).AgentPlanning()
			if tt.errorKey != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errorKey) {
					t.Fatalf("error = %v, want %s", err, tt.errorKey)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("configuration = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestLoadConfigurationPrecedence(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, key := range []string{"PORT", "GIN_MODE"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}

	check := func(want ServerConfig) {
		t.Helper()
		get, err := Environment()
		if err != nil {
			t.Fatal(err)
		}
		got, err := get.Server()
		if err != nil || got != want {
			t.Fatalf("Server() = %+v, %v; want %+v", got, err, want)
		}
	}

	check(ServerConfig{Port: 8080, GinMode: "release"})
	if err := os.WriteFile(".env", []byte("PORT=9000\nGIN_MODE=test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(ServerConfig{Port: 9000, GinMode: "test"})

	t.Setenv("PORT", "10000")
	check(ServerConfig{Port: 10000, GinMode: "test"})

	t.Setenv("GIN_MODE", "release")
	check(ServerConfig{Port: 10000, GinMode: "release"})

	t.Setenv("PORT", "")
	check(ServerConfig{Port: 8080, GinMode: "release"})
}

func TestLoadServerValidation(t *testing.T) {
	for _, tt := range []struct {
		name, port, mode string
		want             ServerConfig
		errorKey         string
	}{
		{name: "minimum port", port: "1", mode: "debug", want: ServerConfig{Port: 1, GinMode: "debug"}},
		{name: "maximum port", port: "65535", mode: "release", want: ServerConfig{Port: 65535, GinMode: "release"}},
		{name: "zero port", port: "0", errorKey: "PORT"},
		{name: "negative port", port: "-1", errorKey: "PORT"},
		{name: "port above range", port: "65536", errorKey: "PORT"},
		{name: "non-numeric port", port: "http", errorKey: "PORT"},
		{name: "unsupported mode", mode: "verbose", errorKey: "GIN_MODE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			values := map[string]string{"PORT": tt.port, "GIN_MODE": tt.mode}
			got, err := Settings(func(key string) string { return values[key] }).Server()
			if tt.errorKey != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errorKey) {
					t.Fatalf("expected %s validation error, got %v", tt.errorKey, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("Server() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestLoadServerOriginValidationDoesNotLeakValue(t *testing.T) {
	const canary = "app.example.com"
	_, err := Settings(func(key string) string {
		if key == "WEB_ORIGIN" {
			return canary
		}
		return ""
	}).Server()
	if err == nil || !strings.Contains(err.Error(), "WEB_ORIGIN") {
		t.Fatalf("Server() error = %v, want WEB_ORIGIN error", err)
	}
	if strings.Contains(err.Error(), canary) {
		t.Fatalf("Server() error = %q leaked rejected value %q", err.Error(), canary)
	}
}
