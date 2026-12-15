package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The inputs of a development run at their paths in a checkout.
const (
	retainedRequests = "tests/evaluation/travel-eval/dev-set/requests.jsonl"
	retainedData     = "tests/evaluation/dev-data"
	retainedCalendar = "data/vn-public-holidays/2026/holidays-VN-2026-r1.json"
	retainedScorer   = "tests/evaluation/travel-eval/eval.mjs"
)

// retainedInputs maps each input that a manifest names, by role and name, to
// its one path in a checkout. A retained set names all of them.
var retainedInputs = map[string]string{
	"requests requests.jsonl":             retainedRequests,
	"places places.json":                  retainedData + "/places.json",
	"menuItems menu_items.json":           retainedData + "/menu_items.json",
	"travelTimes travel_time_matrix.json": retainedData + "/travel_time_matrix.json",
	"weather weather.json":                retainedData + "/weather.json",
	"calendar holidays-VN-2026-r1.json":   retainedCalendar,
	"scorer eval.mjs":                     retainedScorer,
}

// scoreRetained runs the scorer of the checkout on the outputs in set, with no
// model setting, and returns its exit code and what it printed.
func scoreRetained(t *testing.T, node, root, set, report string) (code int, printed string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), node, at(root, retainedScorer),
		"--data", at(root, retainedData), "--requests", at(root, retainedRequests),
		"--plans", at(set, "plans.jsonl"), "--tools", at(set, "tool-log.jsonl"), "--json", report)
	command.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(strings.ToUpper(entry), "AGENT_")
	})
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	err := command.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return command.ProcessState.ExitCode(), output.String()
}

// replayRetained reports how the retained set differs from what the checkout
// reproduces offline. It reads only the set and the fixed paths, so a missing
// file stays missing.
func replayRetained(t *testing.T, node, root, set string) error {
	t.Helper()
	var manifest struct {
		Inputs  []struct{ Role, Name, SHA256 string }
		Outputs map[string]string
	}
	if err := readJSON(at(set, "manifest.json"), &manifest); err != nil {
		return err
	}
	var differs []error
	named := map[string]bool{}
	for _, input := range manifest.Inputs {
		key := input.Role + " " + input.Name
		path, ok := retainedInputs[key]
		if !ok {
			differs = append(differs, fmt.Errorf("manifest.json: input %q has no repository path", key))
			continue
		}
		named[key] = true
		differs = append(differs, requireHash(at(root, path), path, input.SHA256))
	}
	for key := range retainedInputs {
		if !named[key] {
			differs = append(differs, fmt.Errorf("manifest.json: no input %q", key))
		}
	}
	for _, name := range []string{"plans.jsonl", "tool-log.jsonl"} {
		differs = append(differs, requireHash(at(set, name), name, manifest.Outputs[name]))
	}
	// The scorer runs only on the files the manifest names.
	if err := errors.Join(differs...); err != nil {
		return err
	}

	var retained, rescored map[string]any
	if err := readJSON(at(set, "report.json"), &retained); err != nil {
		return err
	}
	report := filepath.Join(t.TempDir(), "report.json")
	code, printed := scoreRetained(t, node, root, set, report)
	if err := readJSON(report, &rescored); err != nil {
		return fmt.Errorf("the scorer exited %d without a report: %w\n%s", code, err, printed)
	}
	if pass, ok := retained["pass"].(bool); !ok || pass != (code == 0) || code > 1 {
		differs = append(differs, fmt.Errorf("scorer exit %d does not match the retained verdict", code))
	}
	fields := maps.Clone(rescored)
	maps.Copy(fields, retained)
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		if !reflect.DeepEqual(retained[field], rescored[field]) {
			differs = append(differs, fmt.Errorf("report.json: %s differs from the rescore", field))
		}
	}
	return errors.Join(differs...)
}

// readJSON decodes a file of a retained set, and names only the file in its
// error.
func readJSON(path string, into any) error {
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, into)
	}
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", filepath.Base(path), err)
	}
	return nil
}

// requireHash compares the bytes of a file with the SHA-256 that the manifest
// states for it.
func requireHash(path, name, want string) error {
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("%s is missing", name)
	case err != nil:
		return fmt.Errorf("cannot read %s: %w", name, err)
	case fmt.Sprintf("%x", sha256.Sum256(raw)) != want:
		return fmt.Errorf("%s differs from the manifest", name)
	}
	return nil
}

// retainBatch runs the built command on the inputs of the checkout and returns
// the set that a reviewer retains: both outputs, the manifest and the scorer's
// unmodified report.
func retainBatch(t *testing.T, node, root, model string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out")
	got, forecastHits := runAgainst(t, executable, []string{
		"--data", at(root, retainedData), "--requests", at(root, retainedRequests),
		"--calendar", at(root, retainedCalendar), "--out", out,
	}, model)
	if got.code != 0 || forecastHits != 0 {
		t.Fatalf("code = %d with %d forecast requests, stderr = %q", got.code, forecastHits, got.stderr)
	}
	set := t.TempDir()
	for _, name := range []string{"plans.jsonl", "tool-log.jsonl", "manifest.json"} {
		copyFile(t, at(out, name), at(set, name))
	}
	if code, printed := scoreRetained(t, node, root, set, at(set, "report.json")); code != 1 {
		t.Fatalf("scorer code = %d, want a completed FAIL:\n%s", code, printed)
	}
	return set
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	raw, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// syntheticCheckout lays a synthetic batch out like a checkout and retains a
// run of it that has a plan, tool calls and a missing plan.
func syntheticCheckout(t *testing.T, node string) (root, set string) {
	t.Helper()
	batch, ids := scorerPlaces(t, 9)
	write(t, batch, "requests.jsonl", groupLine("planned")+groupLine("unplanned"))
	root = t.TempDir()
	for _, path := range retainedInputs {
		from := at(batch, "data/"+filepath.Base(path))
		switch path {
		case retainedRequests:
			from = at(batch, "requests.jsonl")
		case retainedCalendar:
			from = at(batch, calendarFile)
		case retainedScorer:
			from = publishedScorer(t)
		}
		copyFile(t, from, at(root, path))
	}
	model, _ := scriptedModel(t, append(proposalAnswers(t, ids), draftAnswer(t), emptyProposal)...)
	return root, retainBatch(t, node, root, model)
}

// FEAT-007-T03.2.AC1: a retained set replays from the paths of a checkout.
func TestReplayAcceptsARetainedSet(t *testing.T) {
	node := requireNode(t)
	t.Run("on the committed development inputs", func(t *testing.T) {
		root, err := filepath.Abs("../../../..")
		if err != nil {
			t.Fatal(err)
		}
		model, _ := recorder(t, http.StatusOK, emptyProposal)
		set := retainBatch(t, node, root, model)
		before := tree(t, set)
		if err := replayRetained(t, node, root, set); err != nil {
			t.Error(err)
		}
		requireUnchanged(t, set, before)
	})
	t.Run("with a plan and tool calls", func(t *testing.T) {
		root, set := syntheticCheckout(t, node)
		for _, name := range []string{"plans.jsonl", "tool-log.jsonl"} {
			if raw, err := os.ReadFile(at(set, name)); err != nil || len(raw) == 0 {
				t.Fatalf("%s holds nothing to replay: %v", name, err)
			}
		}
		if err := replayRetained(t, node, root, set); err != nil {
			t.Error(err)
		}
	})
}

// FEAT-007-T03.3.AC2: the reviewed real-model run replays offline.
func TestReplayAcceptsTheRetainedDevelopmentRun(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if err := replayRetained(t, requireNode(t), root, at(root, "tests/evaluation/dev-run")); err != nil {
		t.Error(err)
	}
}

// FEAT-007-T03.2.AC2: the replay names the file or field that differs.
func TestReplayNamesWhatDiffers(t *testing.T) {
	node := requireNode(t)
	checkout, retained := syntheticCheckout(t, node)

	// changeByte flips one bit of the last byte.
	changeByte := func(t *testing.T, path string) {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		raw[len(raw)-1] ^= 1
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	type damage = func(t *testing.T, root, set string)
	replace := func(name, old, replacement string) damage {
		return func(t *testing.T, _, set string) { edit(t, at(set, name), old, replacement) }
	}
	cases := map[string]struct {
		damage damage
		want   []string
	}{
		"a missing input": {func(t *testing.T, root, _ string) {
			if err := os.Remove(at(root, retainedData+"/weather.json")); err != nil {
				t.Fatal(err)
			}
		}, []string{"tests/evaluation/dev-data/weather.json is missing"}},
		"an input with no path": {
			replace("manifest.json", `"name":"weather.json"`, `"name":"other.json"`),
			[]string{`input "weather other.json" has no repository path`, `no input "weather weather.json"`},
		},
		"another verdict": {
			replace("report.json", `"pass": false`, `"pass": true`),
			[]string{"report.json: pass differs", "scorer exit 1 does not match the retained verdict"},
		},
		"another violation": {
			replace("report.json", `"rule": "MISSING_PLAN"`, `"rule": "OVER_CAP"`),
			[]string{"report.json: violations differs"},
		},
		"another metric": {
			replace("report.json", `"plansWithViolations": 1`, `"plansWithViolations": 2`),
			[]string{"report.json: metrics differs"},
		},
		"no retained report": {func(t *testing.T, _, set string) {
			if err := os.Remove(at(set, "report.json")); err != nil {
				t.Fatal(err)
			}
		}, []string{"report.json"}},
	}
	for _, path := range retainedInputs {
		cases["a byte of "+path] = struct {
			damage damage
			want   []string
		}{func(t *testing.T, root, _ string) { changeByte(t, at(root, path)) },
			[]string{path + " differs from the manifest"}}
	}
	for _, name := range []string{"plans.jsonl", "tool-log.jsonl"} {
		cases["a byte of "+name] = struct {
			damage damage
			want   []string
		}{func(t *testing.T, _, set string) { changeByte(t, at(set, name)) },
			[]string{name + " differs from the manifest"}}
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root, set := t.TempDir(), t.TempDir()
			for from, to := range map[string]string{checkout: root, retained: set} {
				if err := os.CopyFS(to, os.DirFS(from)); err != nil {
					t.Fatal(err)
				}
			}
			tc.damage(t, root, set)
			before := tree(t, root)
			got := replayRetained(t, node, root, set)
			if got == nil {
				t.Fatalf("the replay passed, want %q", tc.want)
			}
			for _, want := range tc.want {
				if !strings.Contains(got.Error(), want) {
					t.Errorf("replay = %q, want %q", got, want)
				}
			}
			// The replay neither restores nor fetches a file.
			requireUnchanged(t, root, before)
		})
	}
}
