package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

// executable is the built tripmind-eval.
var executable string

func TestMain(m *testing.M) {
	os.Exit(buildAndRun(m))
}

func buildAndRun(m *testing.M) int {
	dir, err := os.MkdirTemp("", "tripmind-eval")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	executable = filepath.Join(dir, "tripmind-eval")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	if output, err := exec.Command("go", "build", "-o", executable, ".").CombinedOutput(); err != nil {
		panic("build tripmind-eval: " + string(output))
	}
	return m.Run()
}

// recorder counts the requests that reach a fake service.
func recorder(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	hits := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(server.Close)
	return server.URL, hits
}

// runCommand runs the built command with a loopback fake model. The forecast
// base URL is fixed in the backend, so a recording proxy stands for the
// forecast source: it receives every request that leaves the loopback. The
// command runs without database settings and away from any .env file.
func runCommand(t *testing.T, args []string) (got result, modelHits, forecastHits int32) {
	t.Helper()
	model, modelCounter := recorder(t)
	proxy, proxyCounter := recorder(t)
	command := exec.CommandContext(t.Context(), executable, args...)
	command.Dir = t.TempDir()
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(strings.ToUpper(entry), "=")
		if strings.HasPrefix(name, "AGENT_") || strings.HasSuffix(name, "_PROXY") || name == "DATABASE_URL" {
			continue
		}
		command.Env = append(command.Env, entry)
	}
	values := modelValues()
	values["AGENT_MODEL_ENDPOINT"] = model + "/v1/chat/completions"
	values["HTTP_PROXY"], values["HTTPS_PROXY"] = proxy, proxy
	for name, value := range values {
		command.Env = append(command.Env, name+"="+value)
	}
	var stdout, stderr strings.Builder
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	got = result{command.ProcessState.ExitCode(), stdout.String(), stderr.String()}
	return got, modelCounter.Load(), proxyCounter.Load()
}

func edit(t *testing.T, path, old, replacement string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("%s does not hold %q", path, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCommandRejectsBeforeAnyModelOrForecastAccess(t *testing.T) {
	for name, tc := range map[string]struct {
		diagnostic string
		damage     func(t *testing.T, root string)
	}{
		"missing in-horizon rain": {"requests.jsonl line 1 date 2026-12-14 hour 0", func(t *testing.T, root string) {
			edit(t, at(root, "data/weather.json"), `"2026-12-14"`, `"2026-12-13"`)
			edit(t, at(root, "requests.jsonl"), `"from":"08:00"`, `"from":"00:00"`)
		}},
		"duplicate request id": {`requests.jsonl line 2: "id" must be unique`, func(t *testing.T, root string) {
			edit(t, at(root, "requests.jsonl"), `"id":"r02"`, `"id":"r01"`)
		}},
		"occupied output": {"--out must not exist", func(t *testing.T, root string) {
			if err := os.Mkdir(at(root, "out"), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at(root, "out/plans.jsonl"), []byte("earlier run"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			root := workspace(t)
			tc.damage(t, root)
			before := tree(t, root)
			got, modelHits, forecastHits := runCommand(t, arguments(root, at(root, "out")))
			if got.code != 2 || !strings.Contains(got.stderr, tc.diagnostic) {
				t.Errorf("code = %d, stderr = %q, want %q", got.code, got.stderr, tc.diagnostic)
			}
			if modelHits != 0 || forecastHits != 0 {
				t.Errorf("model requests = %d, forecast requests = %d", modelHits, forecastHits)
			}
			requireNoKey(t, got, root)
			// No new output directory and no manifest.json.
			requireUnchanged(t, root, before)
		})
	}
}

func TestCommandEndsAnAcceptedBatchAsIncomplete(t *testing.T) {
	root := workspace(t)
	out := at(root, "out")
	got, modelHits, forecastHits := runCommand(t, arguments(root, out))
	if got.code != 1 {
		t.Errorf("code = %d, stderr = %q", got.code, got.stderr)
	}
	if modelHits != 0 || forecastHits != 0 {
		t.Errorf("model requests = %d, forecast requests = %d", modelHits, forecastHits)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 0 {
		t.Errorf("entries = %v, err = %v", entries, err)
	}
	requireNoKey(t, got, root)
}
