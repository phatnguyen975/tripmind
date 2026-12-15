package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

const (
	fixtures     = "../../internal/evaluation/testdata/valid"
	calendarFile = "calendar/2026/holidays-VN-2026-r1.json"
	secretKey    = "sentinel-api-key-value"
)

// workspace is a writable copy of the valid synthetic batch.
func workspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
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
	code := run(args, &stdout, &stderr, environment)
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

// Batch execution is not implemented yet, so an accepted batch is incomplete.
func TestRunEndsAnAcceptedBatchAsIncomplete(t *testing.T) {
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
	got := invoke(append(arguments(root, out), "--calendar", second), settings(modelValues()))
	if got.code != 1 || !strings.Contains(got.stderr, "not available") {
		t.Errorf("code = %d, stderr = %q", got.code, got.stderr)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 0 {
		t.Errorf("entries = %v, err = %v", entries, err)
	}
	requireNoKey(t, got, root)
}

func TestRunReservesOneOutputForConcurrentInvocations(t *testing.T) {
	root := workspace(t)
	args := arguments(root, at(root, "out"))
	codes := make([]int, 8)
	var group sync.WaitGroup
	for i := range codes {
		group.Go(func() { codes[i] = invoke(args, settings(modelValues())).code })
	}
	group.Wait()
	slices.Sort(codes)
	if want := []int{1, 2, 2, 2, 2, 2, 2, 2}; !slices.Equal(codes, want) {
		t.Errorf("codes = %v, want %v", codes, want)
	}
}
