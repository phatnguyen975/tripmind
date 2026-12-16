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

// recorder counts the requests that reach a fake service, and answers each
// with the status and body.
func recorder(t *testing.T, status int, body string) (string, *atomic.Int32) {
	t.Helper()
	hits := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server.URL, hits
}

// runCommand runs the built command with a loopback fake model that is down.
func runCommand(t *testing.T, args []string) (got result, modelHits, forecastHits int32) {
	t.Helper()
	return runBuilt(t, executable, args, http.StatusBadGateway, "")
}

// runBuilt runs a built command with a loopback fake model that gives one
// answer.
func runBuilt(t *testing.T, path string, args []string, status int, body string) (got result, modelHits, forecastHits int32) {
	t.Helper()
	model, modelCounter := recorder(t, status, body)
	got, forecastHits = runAgainst(t, path, args, model)
	return got, modelCounter.Load(), forecastHits
}

// runAgainst runs a built command with the loopback model at the URL. The
// forecast base URL is fixed in the backend, so a recording proxy stands for
// the forecast source: it receives every request that leaves the loopback. The
// command runs without database settings and away from any .env file.
func runAgainst(t *testing.T, path string, args []string, model string) (got result, forecastHits int32) {
	t.Helper()
	proxy, proxyCounter := recorder(t, http.StatusBadGateway, "")
	command := exec.CommandContext(t.Context(), path, args...)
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
	return got, proxyCounter.Load()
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

// emptyProposal is a completion that proposes no place, so each request ends in
// a shortfall after one turn.
const emptyProposal = `{"choices":[{"finish_reason":"stop","message":{"content":"{\"candidates\":[],\"dayFrame\":[]}"}}],` +
	`"usage":{"prompt_tokens":11,"completion_tokens":5}}`

func TestCommandCompletesAValidBatch(t *testing.T) {
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		status int
		body   string
		reason string
	}{
		"a shortfall":             {http.StatusOK, emptyProposal, "candidateShortfall"},
		"a provider that is down": {http.StatusBadGateway, "", "providerUnavailable"},
	} {
		t.Run(name, func(t *testing.T) {
			root := workspace(t)
			out := at(root, "out")
			got, modelHits, forecastHits := runBuilt(t, executable, arguments(root, out), tc.status, tc.body)
			if got.code != 0 || modelHits != 2 || forecastHits != 0 {
				t.Fatalf("code = %d with %d model and %d forecast requests, stderr = %q", got.code, modelHits, forecastHits, got.stderr)
			}
			manifest := requireExport(t, out)
			if manifest.CodeRevision != strings.TrimSpace(string(head)) {
				t.Errorf("codeRevision = %q, want %s", manifest.CodeRevision, head)
			}
			if len(manifest.Requests) != 2 || manifest.Requests[0].RequestID != "r01" || manifest.Requests[0].Reason != tc.reason {
				t.Errorf("requests = %+v, want both with %s", manifest.Requests, tc.reason)
			}
			requireNoKey(t, got, root)
			requireNoPath(t, got, out)
		})
	}
}

func TestCommandDebugReportsSafeProviderStatus(t *testing.T) {
	for _, debug := range []bool{false, true} {
		root := workspace(t)
		args := arguments(root, at(root, "out"))
		if debug {
			args = append(args, "--debug")
		}
		const private = "private-provider-response"
		got, hits, _ := runBuilt(t, executable, args, http.StatusBadGateway, private)
		if got.code != 0 || hits == 0 {
			t.Fatalf("debug=%t: code=%d, model calls=%d", debug, got.code, hits)
		}
		if strings.Contains(got.stderr, `"http_status":502`) != debug {
			t.Errorf("debug=%t: provider diagnostic state differs", debug)
		}
		if strings.Contains(got.stdout+got.stderr, private) {
			t.Error("provider response leaked")
		}
		requireNoKey(t, got, root)
	}
}

func TestCommandDebugRedactsProviderFinishReasonAndOutput(t *testing.T) {
	root := workspace(t)
	args := append(arguments(root, at(root, "out")), "--debug")
	const body = `{"choices":[{"finish_reason":"sentinel-provider-reason","message":{"content":"sentinel-raw-output"}}]}`
	got, hits, _ := runBuilt(t, executable, args, http.StatusOK, body)
	if got.code != 0 || hits == 0 || !strings.Contains(got.stderr, `"finish_reason":"other"`) {
		t.Fatalf("expected a categorized provider diagnostic, exit=%d calls=%d", got.code, hits)
	}
	if strings.Contains(got.stderr+got.stdout, "sentinel-") {
		t.Fatal("provider-supplied text leaked into diagnostics")
	}
}

func TestCommandDebugRedactsProviderHeadersURLAndRejectedArguments(t *testing.T) {
	root := workspace(t)
	const privateHeader = "private-response-header"
	const privateURL = "private-provider-path"
	const privateArg = "private-tool-argument"
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/"+privateURL+"/") {
			t.Error("fake provider request did not visit the sentinel path")
		}
		w.Header().Set("X-Provider-Detail", privateHeader)
		if hits.Add(1)%2 == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"bad","type":"function","function":{"name":"get_profile","arguments":"{\"unexpected\":\"private-tool-argument\"}"}}]}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"{\"candidates\":123,\"dayFrame\":[]}"}}]}`))
	}))
	defer server.Close()
	out := at(root, "out")
	got, forecast := runAgainst(t, executable, append(arguments(root, out), "--debug"), server.URL+"/"+privateURL)
	if got.code != 0 || hits.Load() != 2 || forecast != 0 {
		t.Fatalf("exit = %d, model hits = %d, forecast hits = %d", got.code, hits.Load(), forecast)
	}
	for _, marker := range []string{privateHeader, privateURL, privateArg} {
		if strings.Contains(got.stdout+got.stderr, marker) {
			t.Error("a private sentinel reached diagnostic output")
		}
	}
	log, err := os.ReadFile(at(out, "tool-log.jsonl"))
	if err != nil || strings.Contains(string(log), privateArg) {
		t.Fatal("an unadvertised tool argument must not reach the scorer input")
	}
	for _, marker := range []string{`"stage":"proposal"`, "proposal schema rejected", `"field":"candidates"`, `"rule":"type"`} {
		if !strings.Contains(got.stderr, marker) {
			t.Errorf("missing diagnostic %s", marker)
		}
	}
}

func TestCommandStopsAtTheSpendingCap(t *testing.T) {
	root := workspace(t)
	out := at(root, "out")
	got, modelHits, _ := runBuilt(t, executable, arguments(root, out), http.StatusPaymentRequired, "")
	if got.code != 1 || modelHits != 1 {
		t.Errorf("code = %d with %d model requests, stderr = %q", got.code, modelHits, got.stderr)
	}
	if !strings.Contains(got.stderr, `request "r01"`) {
		t.Errorf("stderr = %q, want the request that the provider stopped", got.stderr)
	}
	if _, err := os.Stat(at(out, "manifest.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("manifest.json: %v, want none", err)
	}
}

func TestCommandWithoutARevisionIsRejectedBeforePlanning(t *testing.T) {
	unstamped := filepath.Join(t.TempDir(), filepath.Base(executable))
	if output, err := exec.Command("go", "build", "-buildvcs=false", "-o", unstamped, ".").CombinedOutput(); err != nil {
		t.Fatal(string(output))
	}
	root := workspace(t)
	before := tree(t, root)
	got, modelHits, _ := runBuilt(t, unstamped, arguments(root, at(root, "out")), http.StatusOK, emptyProposal)
	if got.code != 2 || !strings.Contains(got.stderr, "revision") || modelHits != 0 {
		t.Errorf("code = %d with %d model requests, stderr = %q", got.code, modelHits, got.stderr)
	}
	requireUnchanged(t, root, before)
}
