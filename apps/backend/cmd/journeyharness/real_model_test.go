package main

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const realTestKey = "real-model-test-key-7f3a"

func writeSettings(t *testing.T, dir string, settings map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "real-model.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func validSettings() map[string]any {
	return map[string]any{
		"endpoint": "https://models.example.test/v1beta/openai/chat/completions", "modelId": "gemini-test",
		"profileVersion": "real-1", "apiKey": realTestKey, "maxRequests": 40, "maxTokens": 400000,
	}
}

// gitRepository makes a repository that ignores *.local.json.
func gitRepository(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("ignored/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"ignored", "tracked"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRealModelSettingsComeOnlyFromAnIgnoredFile(t *testing.T) {
	repo := gitRepository(t)

	got, err := loadRealModelSettings(writeSettings(t, filepath.Join(repo, "ignored"), validSettings()))
	want := realModelSettings{
		Endpoint: "https://models.example.test/v1beta/openai/chat/completions", ModelID: "gemini-test",
		ProfileVersion: "real-1", APIKey: realTestKey, MaxRequests: 40, MaxTokens: 400000,
	}
	if err != nil || got != want {
		t.Fatalf("an ignored file: %+v, %v", got, err)
	}
	if _, err := loadRealModelSettings(writeSettings(t, t.TempDir(), validSettings())); err != nil {
		t.Errorf("a file outside any repository: %v", err)
	}

	_, err = loadRealModelSettings(writeSettings(t, filepath.Join(repo, "tracked"), validSettings()))
	if err == nil || !strings.Contains(err.Error(), "git-ignored") {
		t.Errorf("a file git would track: %v", err)
	}

	for name, change := range map[string]func(map[string]any){
		"no endpoint":      func(s map[string]any) { delete(s, "endpoint") },
		"no model":         func(s map[string]any) { s["modelId"] = " " },
		"no profile":       func(s map[string]any) { delete(s, "profileVersion") },
		"no key":           func(s map[string]any) { delete(s, "apiKey") },
		"no request cap":   func(s map[string]any) { delete(s, "maxRequests") },
		"a zero token cap": func(s map[string]any) { s["maxTokens"] = 0 },
		"an unknown field": func(s map[string]any) { s["apiKeys"] = realTestKey },
		"a bad endpoint":   func(s map[string]any) { s["endpoint"] = "::" + realTestKey },
	} {
		settings := validSettings()
		change(settings)
		_, err := loadRealModelSettings(writeSettings(t, t.TempDir(), settings))
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), realTestKey) {
			t.Errorf("%s: the error quotes the key", name)
		}
	}
}

func TestAgentModelEnvSelectsTheProvider(t *testing.T) {
	scripted := agentModelEnv(nil)
	if scripted["AGENT_MODEL_ENDPOINT"] != modelEndpoint || scripted["AGENT_MODEL_ID"] != "journey-scripted" ||
		scripted["AGENT_MODEL_PROFILE_VERSION"] != "journey-1" || scripted["AGENT_MODE_ENABLED"] != "true" ||
		scripted["AGENT_PENDING_LIMIT"] != "10" || scripted["AGENT_MODEL_API_KEY"] == "" {
		t.Errorf("scripted settings: %v", scripted)
	}

	settings := realModelSettings{
		Endpoint: "https://models.example.test/v1beta/openai/chat/completions", ModelID: "gemini-test",
		ProfileVersion: "real-1", APIKey: realTestKey, MaxRequests: 40, MaxTokens: 400000,
	}
	real := agentModelEnv(&settings)
	want := map[string]string{
		"AGENT_MODE_ENABLED": "true", "AGENT_PENDING_LIMIT": "10", "AGENT_MODEL_PROFILE_VERSION": "real-1",
		"AGENT_MODEL_ENDPOINT": settings.Endpoint, "AGENT_MODEL_ID": "gemini-test", "AGENT_MODEL_API_KEY": realTestKey,
	}
	if !maps.Equal(real, want) {
		t.Errorf("real settings: %v", real)
	}
}

func TestReadyLineKeepsTheScriptedFormAndNamesTheRelease(t *testing.T) {
	line, err := readyLine("http://127.0.0.1:1", "http://127.0.0.1:2", "/tmp/backend.log", nil)
	if err != nil {
		t.Fatal(err)
	}
	var scripted map[string]any
	if err := json.Unmarshal(line, &scripted); err != nil {
		t.Fatal(err)
	}
	if len(scripted) != 4 || scripted["apiUrl"] != "http://127.0.0.1:1" || scripted["controlUrl"] != "http://127.0.0.1:2" ||
		scripted["googleClientId"] != journeyGoogleClientID || scripted["logFile"] != "/tmp/backend.log" {
		t.Errorf("scripted ready line: %s", line)
	}

	line, err = readyLine("http://127.0.0.1:1", "http://127.0.0.1:2", "", &publishedRelease{Version: "hcm-r9", Digest: "3ae5"})
	if err != nil {
		t.Fatal(err)
	}
	var real struct {
		Model   string           `json:"model"`
		Release publishedRelease `json:"release"`
	}
	if err := json.Unmarshal(line, &real); err != nil {
		t.Fatal(err)
	}
	if real.Model != "real" || real.Release != (publishedRelease{Version: "hcm-r9", Digest: "3ae5"}) {
		t.Errorf("real ready line: %s", line)
	}
}
