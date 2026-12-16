package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	fixtures             = "../../internal/evaluation/testdata/valid"
	calendarFile         = "calendar/2026/holidays-VN-2026-r1.json"
	secretKey            = "sentinel-api-key-value"
	privateWorkspaceName = "tmprivat"
)

// workspace is a writable copy of the valid synthetic batch.
func workspace(t *testing.T) string {
	t.Helper()
	// A private directory name lets the leak check recognize the workspace
	// through aliases of its ancestors and in JSON-escaped Windows paths.
	root := at(t.TempDir(), privateWorkspaceName)
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(root, os.DirFS(fixtures)); err != nil {
		t.Fatal(err)
	}
	return root
}

func at(root, name string) string { return filepath.Join(root, filepath.FromSlash(name)) }

// arguments is a valid command line for the batch in root.
func arguments(root, out string) []string {
	return []string{
		"--data", at(root, "data"),
		"--requests", at(root, "requests.jsonl"),
		"--calendar", at(root, calendarFile),
		"--out", out,
	}
}

func modelValues() map[string]string {
	return map[string]string{
		"AGENT_MODEL_ENDPOINT":        "https://model.invalid/v1/chat/completions",
		"AGENT_MODEL_ID":              "fake-model",
		"AGENT_MODEL_API_KEY":         secretKey,
		"AGENT_MODEL_PROFILE_VERSION": "evaluation-test",
	}
}

func settings(values map[string]string) func() (config.Settings, error) {
	return func() (config.Settings, error) {
		return func(name string) string { return values[name] }, nil
	}
}

type result struct {
	code           int
	stdout, stderr string
}

func invoke(args []string, environment func() (config.Settings, error)) result {
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr, environment, build{revision: "test-revision"})
	return result{code, stdout.String(), stderr.String()}
}

// tree lists every file and directory below root with its content.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			files[path] = ""
			return err
		}
		raw, err := os.ReadFile(path)
		files[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func requireUnchanged(t *testing.T, root string, before map[string]string) {
	t.Helper()
	after := tree(t, root)
	for path, content := range after {
		if old, ok := before[path]; !ok || old != content {
			t.Errorf("changed or new: %s", path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			t.Errorf("removed: %s", path)
		}
	}
}

func requireNoKey(t *testing.T, got result, root string) {
	t.Helper()
	if strings.Contains(got.stdout+got.stderr, secretKey) {
		t.Errorf("output holds the API key: %s%s", got.stdout, got.stderr)
	}
	for path, content := range tree(t, root) {
		if strings.Contains(content, secretKey) {
			t.Errorf("%s holds the API key", path)
		}
	}
}

func TestRunPrintsUsageForHelp(t *testing.T) {
	for name, args := range map[string][]string{
		"alone": {"--help"},
		"with unusable paths and an existing output": {
			"--data", "no-data", "--requests", "no-requests", "--calendar", "no-calendar", "--out", ".", "--help",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			before := tree(t, dir)
			got := invoke(args, func() (config.Settings, error) {
				t.Error("help must not read the settings")
				return nil, errors.New("unused")
			})
			if got.code != 0 || got.stderr != "" {
				t.Errorf("code = %d, stderr = %q", got.code, got.stderr)
			}
			for _, text := range []string{"usage: tripmind-eval", "--data", "--requests", "--calendar", "--out", "--help"} {
				if !strings.Contains(got.stdout, text) {
					t.Errorf("usage lacks %q: %s", text, got.stdout)
				}
			}
			requireUnchanged(t, dir, before)
		})
	}
}

func TestRunRejectsAnInvalidCommandLine(t *testing.T) {
	without := func(args []string, name string) []string {
		i := slices.Index(args, name)
		return slices.Delete(slices.Clone(args), i, i+2)
	}
	replaced := func(args []string, name, value string) []string {
		args = slices.Clone(args)
		args[slices.Index(args, name)+1] = value
		return args
	}
	for name, tc := range map[string]struct {
		fragment string
		change   func(args []string) []string
	}{
		"no --data":           {"--data is required", func(a []string) []string { return without(a, "--data") }},
		"no --requests":       {"--requests is required", func(a []string) []string { return without(a, "--requests") }},
		"no --calendar":       {"--calendar is required", func(a []string) []string { return without(a, "--calendar") }},
		"no --out":            {"--out is required", func(a []string) []string { return without(a, "--out") }},
		"empty --data":        {"-data: the value is empty", func(a []string) []string { return replaced(a, "--data", "") }},
		"empty --requests":    {"-requests: the value is empty", func(a []string) []string { return replaced(a, "--requests", "") }},
		"empty --calendar":    {"-calendar: the value is empty", func(a []string) []string { return replaced(a, "--calendar", "") }},
		"empty --out":         {"-out: the value is empty", func(a []string) []string { return replaced(a, "--out", "") }},
		"unknown flag":        {"not defined: -model", func(a []string) []string { return append(a, "--model", "x") }},
		"flag without value":  {"needs an argument: -calendar", func(a []string) []string { return append(a, "--calendar") }},
		"repeated --data":     {"-data: the flag is repeated", func(a []string) []string { return append(a, "--data", "other") }},
		"repeated --requests": {"-requests: the flag is repeated", func(a []string) []string { return append(a, "--requests", "other") }},
		"repeated --out":      {"-out: the flag is repeated", func(a []string) []string { return append(a, "--out", "other") }},
		"positional argument": {"positional", func(a []string) []string { return append(a, "extra") }},
		"no arguments":        {"--data is required", func([]string) []string { return nil }},
	} {
		t.Run(name, func(t *testing.T) {
			root := workspace(t)
			before := tree(t, root)
			got := invoke(tc.change(arguments(root, at(root, "out"))), settings(modelValues()))
			// The usage text names every flag, so only the error line proves the cause.
			reason, help, _ := strings.Cut(got.stderr, "\n")
			if got.code != 2 || !strings.Contains(help, "usage: tripmind-eval") || !strings.Contains(reason, tc.fragment) {
				t.Errorf("code = %d, stderr = %q, want %q", got.code, got.stderr, tc.fragment)
			}
			requireUnchanged(t, root, before)
		})
	}
}

func TestRunRejectsInvalidModelSettings(t *testing.T) {
	for name, tc := range map[string]struct{ variable, value string }{
		"no endpoint":         {"AGENT_MODEL_ENDPOINT", ""},
		"plain http endpoint": {"AGENT_MODEL_ENDPOINT", "http://model.invalid/v1/chat/completions"},
		"no model":            {"AGENT_MODEL_ID", ""},
		"no key":              {"AGENT_MODEL_API_KEY", ""},
		"key with a newline":  {"AGENT_MODEL_API_KEY", secretKey + "\nx"},
		"no profile version":  {"AGENT_MODEL_PROFILE_VERSION", "  "},
	} {
		t.Run(name, func(t *testing.T) {
			root := workspace(t)
			values := modelValues()
			values[tc.variable] = tc.value
			before := tree(t, root)
			got := invoke(arguments(root, at(root, "out")), settings(values))
			if got.code != 2 || !strings.Contains(got.stderr, tc.variable) {
				t.Errorf("code = %d, stderr = %q", got.code, got.stderr)
			}
			requireNoKey(t, got, root)
			requireUnchanged(t, root, before)
		})
	}
}

func TestRunRejectsUnreadableSettings(t *testing.T) {
	root := workspace(t)
	got := invoke(arguments(root, at(root, "out")), func() (config.Settings, error) {
		return nil, errors.New("cannot read .env")
	})
	if got.code != 2 || !strings.Contains(got.stderr, "cannot read .env") {
		t.Errorf("code = %d, stderr = %q", got.code, got.stderr)
	}
}

func TestRunRejectsInvalidInput(t *testing.T) {
	root := workspace(t)
	if err := os.WriteFile(at(root, "requests.jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := tree(t, root)
	got := invoke(arguments(root, at(root, "out")), settings(modelValues()))
	if got.code != 2 || !strings.Contains(got.stderr, `requests.jsonl line 1: "id"`) {
		t.Errorf("code = %d, stderr = %q", got.code, got.stderr)
	}
	requireNoKey(t, got, root)
	requireUnchanged(t, root, before)
}

func TestRunRejectsAnOccupiedOutput(t *testing.T) {
	root := workspace(t)
	out := at(root, "out")
	if err := os.WriteFile(out, []byte("earlier run"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := tree(t, root)
	got := invoke(arguments(root, out), settings(modelValues()))
	if got.code != 2 || !strings.Contains(got.stderr, "--out must not exist") {
		t.Errorf("code = %d, stderr = %q", got.code, got.stderr)
	}
	requireNoKey(t, got, root)
	requireUnchanged(t, root, before)
}

// fakeModel serves a loopback model that calls onRequest and proposes no
// place, and returns the settings that name it.
func fakeModel(t *testing.T, onRequest func()) func() (config.Settings, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if onRequest != nil {
			onRequest()
		}
		_, _ = w.Write([]byte(emptyProposal))
	}))
	t.Cleanup(server.Close)
	values := modelValues()
	values["AGENT_MODEL_ENDPOINT"] = server.URL + "/v1/chat/completions"
	return settings(values)
}

type exportedManifest struct {
	CodeRevision string
	Outputs      map[string]string
	Requests     []struct {
		RequestID, Outcome, Reason string
		PlanWritten                bool
	}
}

// requireExport checks the four output files and returns the manifest.
func requireExport(t *testing.T, out string) exportedManifest {
	t.Helper()
	var names []string
	for path := range tree(t, out) {
		if path != out {
			names = append(names, filepath.Base(path))
		}
	}
	slices.Sort(names)
	if want := []string{"manifest.json", "plans.jsonl", "run-evidence.jsonl", "tool-log.jsonl"}; !slices.Equal(names, want) {
		t.Fatalf("files = %v, want %v", names, want)
	}
	raw, err := os.ReadFile(at(out, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest exportedManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	for name, want := range manifest.Outputs {
		content, err := os.ReadFile(at(out, name))
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(content)) != want {
			t.Errorf("hash of %s does not match its bytes: %v", name, err)
		}
	}
	return manifest
}

// requireNoPath rejects a local path in any stream or output file.
func requireNoPath(t *testing.T, got result, out string) {
	t.Helper()
	if strings.Contains(strings.ToLower(got.stdout), privateWorkspaceName) {
		t.Error("stdout contains the private workspace directory name")
	}
	if strings.Contains(strings.ToLower(got.stderr), privateWorkspaceName) {
		t.Error("stderr contains the private workspace directory name")
	}
	for path, content := range tree(t, out) {
		if strings.Contains(strings.ToLower(content), privateWorkspaceName) {
			t.Errorf("%s contains the private workspace directory name", filepath.Base(path))
		}
	}
}

func TestRunCompletesABatchWithTwoCalendars(t *testing.T) {
	root := workspace(t)
	raw, err := os.ReadFile(at(root, calendarFile))
	if err != nil {
		t.Fatal(err)
	}
	second := at(root, "calendar/2027/holidays-VN-2027-r1.json")
	if err := os.MkdirAll(filepath.Dir(second), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, bytes.ReplaceAll(raw, []byte("2026"), []byte("2027")), 0o600); err != nil {
		t.Fatal(err)
	}
	out := at(root, "out")
	got := invoke(append(arguments(root, out), "--calendar", second), fakeModel(t, nil))
	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.stderr)
	}
	requireExport(t, out)
	requireNoKey(t, got, root)
	requireNoPath(t, got, out)
}

// modelFunc is a model that a test scripts directly.
type modelFunc func(context.Context, planning.AgentModelRequest) (planning.AgentModelTurn, error)

func (f modelFunc) Turn(ctx context.Context, request planning.AgentModelRequest) (planning.AgentModelTurn, error) {
	return f(ctx, request)
}

// The text of a planner error can hold provider material, so the diagnostic
// names the request the batch stopped at and leaves the text out.
func TestDiagnosticNamesTheRequestOfAPlanningErrorWithoutItsText(t *testing.T) {
	root := workspace(t)
	o, err := parse(arguments(root, at(root, "out")))
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := prepare(o, settings(modelValues()), build{revision: "test-revision"})
	if err != nil {
		t.Fatal(err)
	}
	const material = "provider-material"
	turns := 0
	// The first request ends in a shortfall, and the second one fails.
	prepared.planner.Model = modelFunc(func(context.Context, planning.AgentModelRequest) (planning.AgentModelTurn, error) {
		if turns++; turns > 1 {
			return planning.AgentModelTurn{}, errors.New(material)
		}
		return planning.AgentModelTurn{Output: json.RawMessage(`{"candidates":[],"dayFrame":[]}`)}, nil
	})

	got := diagnostic(prepared.execute(t.Context(), o.out))

	if !strings.Contains(got, `request "r02"`) || strings.Contains(got, material) {
		t.Errorf("diagnostic = %q, want request r02 without %q", got, material)
	}
}

// requireIncomplete checks exit 1 without a manifest, and that a retry into
// the same output is rejected.
func requireIncomplete(t *testing.T, got result, root string, environment func() (config.Settings, error)) {
	t.Helper()
	out := at(root, "out")
	if got.code != 1 {
		t.Errorf("code = %d, stderr = %q", got.code, got.stderr)
	}
	if _, err := os.Stat(at(out, "manifest.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("manifest.json: %v, want none", err)
	}
	requireNoKey(t, got, root)
	requireNoPath(t, got, out)
	if retry := invoke(arguments(root, out), environment); retry.code != 2 {
		t.Errorf("retry code = %d, stderr = %q", retry.code, retry.stderr)
	}
}

func TestRunLeavesNoManifestForACancelledBatch(t *testing.T) {
	root := workspace(t)
	ctx, cancel := context.WithCancel(t.Context())
	environment := fakeModel(t, cancel)
	var stdout, stderr bytes.Buffer
	code := run(ctx, arguments(root, at(root, "out")), &stdout, &stderr, environment, build{revision: "test-revision"})
	got := result{code, stdout.String(), stderr.String()}
	if !strings.Contains(got.stderr, "cancelled") {
		t.Errorf("stderr = %q, want the cancellation", got.stderr)
	}
	requireIncomplete(t, got, root, environment)
}

func TestRunLeavesNoManifestWhenAnOutputCannotBeWritten(t *testing.T) {
	root := workspace(t)
	// A directory takes the name of an output while the batch runs.
	environment := fakeModel(t, func() { _ = os.Mkdir(at(root, "out/tool-log.jsonl"), 0o750) })
	got := invoke(arguments(root, at(root, "out")), environment)
	if !strings.Contains(got.stderr, "tool-log.jsonl") {
		t.Errorf("stderr = %q, want the file that failed", got.stderr)
	}
	requireIncomplete(t, got, root, environment)
}

func TestRunRejectsBeforePlanning(t *testing.T) {
	for name, tc := range map[string]struct {
		diagnostic string
		revision   string
		damage     func(t *testing.T, root string)
	}{
		"no revision": {diagnostic: "revision", damage: func(*testing.T, string) {}},
		// The planner compares accounts without letter case.
		"member ids that differ in case": {diagnostic: "letter case", revision: "test-revision", damage: func(t *testing.T, root string) {
			edit(t, at(root, "requests.jsonl"), `"id":"m2"`, `"id":"M1"`)
			edit(t, at(root, "requests.jsonl"), `"m2":[]`, `"M1":[]`)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			root := workspace(t)
			tc.damage(t, root)
			before := tree(t, root)
			var hits atomic.Int32
			var stdout, stderr bytes.Buffer
			code := run(t.Context(), arguments(root, at(root, "out")), &stdout, &stderr,
				fakeModel(t, func() { hits.Add(1) }), build{revision: tc.revision})
			if code != 2 || !strings.Contains(stderr.String(), tc.diagnostic) || hits.Load() != 0 {
				t.Errorf("code = %d with %d model requests, stderr = %q", code, hits.Load(), stderr.String())
			}
			requireUnchanged(t, root, before)
		})
	}
}

func TestRunReservesOneOutputForConcurrentInvocations(t *testing.T) {
	root := workspace(t)
	args := arguments(root, at(root, "out"))
	environment := fakeModel(t, nil)
	codes := make([]int, 8)
	var group sync.WaitGroup
	for i := range codes {
		group.Go(func() { codes[i] = invoke(args, environment).code })
	}
	group.Wait()
	slices.Sort(codes)
	if want := []int{0, 2, 2, 2, 2, 2, 2, 2}; !slices.Equal(codes, want) {
		t.Errorf("codes = %v, want %v", codes, want)
	}
}
