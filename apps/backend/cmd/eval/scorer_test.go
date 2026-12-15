package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// scorerRevision is the revision that imported the published scorer.
const scorerRevision = "a937cdf1cb97bfac0237034c3d3798f847d28d10"

// requireNode is the path of a Node.js that can run the scorer. It fails the
// test rather than skip it.
func requireNode(t *testing.T) string {
	t.Helper()
	const need = "Node.js 22 or later is required to run tests/evaluation/travel-eval/eval.mjs"
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("%s: %v", need, err)
	}
	version, err := exec.CommandContext(t.Context(), node, "--version").Output()
	if err != nil {
		t.Fatalf("%s: %v", need, err)
	}
	major, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(string(version)), "v"), ".")
	if number, err := strconv.Atoi(major); err != nil || number < 22 {
		t.Fatalf("%s, found %s", need, strings.TrimSpace(string(version)))
	}
	return node
}

// completion is one answer of the model in the provider's format.
func completion(t *testing.T, finish string, message map[string]any) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"finish_reason": finish, "message": message}},
		"usage":   map[string]int{"prompt_tokens": 11, "completion_tokens": 7},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func asJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

// scriptedModel serves the answers in order and fails every request after them.
func scriptedModel(t *testing.T, answers ...string) (url string, hits *atomic.Int32) {
	t.Helper()
	hits = &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if asked := int(hits.Add(1)); asked <= len(answers) {
			_, _ = w.Write([]byte(answers[asked-1]))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	return server.URL, hits
}

// scorerPlaces writes a shared-format dataset of the given number of places
// into a copy of the fixture. Eight eligible places are the fewest of a complete
// proposal, and eligibility holds for every request of a batch alike.
func scorerPlaces(t *testing.T, count int) (root string, ids []string) {
	t.Helper()
	root = workspace(t)
	raw, err := os.ReadFile(at(root, "data/places.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture []map[string]any
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	var places, items []any
	var minutes [][]int
	for i := range count {
		id := fmt.Sprintf("p%03d", i+1)
		place := maps.Clone(fixture[0])
		place["id"], place["name"] = id, "Synthetic Museum "+id
		places, ids = append(places, place), append(ids, id)
		items = append(items, map[string]any{"item_id": id + "-ticket", "place_id": id, "name": "Admission",
			"kind": "ticket", "price_vnd": 40000})
		row := slices.Repeat([]int{10}, count)
		row[i] = 0
		minutes = append(minutes, row)
	}
	items = append(items, map[string]any{"item_id": "p001-tea", "place_id": "p001", "name": "Tea",
		"kind": "drink", "price_vnd": 15000})
	write(t, root, "data/places.json", asJSON(t, places))
	write(t, root, "data/menu_items.json", asJSON(t, items))
	write(t, root, "data/travel_time_matrix.json",
		asJSON(t, map[string]any{"mode": "motorbike", "place_ids": ids, "minutes": minutes}))
	return root, ids
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(at(root, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// groupLine is one request of a group of two on a Tuesday, when the places are
// open.
func groupLine(id string) string {
	return `{"id":"` + id + `","asOf":"2026-12-14","dates":["2026-12-15"],` +
		`"hours":{"from":"08:00","to":"18:00"},"startingPoint":"p001",` +
		`"budget":{"kind":"group","total":900000,"members":[{"id":"m1"},{"id":"m2"}]},` +
		`"interests":{"m1":["history"],"m2":[]}}` + "\n"
}

func content(t *testing.T, value any) string {
	t.Helper()
	return completion(t, "stop", map[string]any{"role": "assistant", "content": asJSON(t, value)})
}

// proposalAnswers call each proposal tool once and propose every place.
func proposalAnswers(t *testing.T, ids []string) []string {
	t.Helper()
	var calls, candidates []any
	for _, call := range [][2]string{
		{"get_profile", `{"members":["m1","m2"]}`},
		{"search_places", `{}`},
		{"get_menu", asJSON(t, map[string]any{"places": ids})},
	} {
		calls = append(calls, map[string]any{"id": "call-" + call[0], "type": "function",
			"function": map[string]string{"name": call[0], "arguments": call[1]}})
	}
	for _, id := range ids {
		var scores []any
		for _, member := range []string{"m1", "m2"} {
			scores = append(scores, map[string]any{"member": member, "score": 8, "rationale": "A quiet place to visit."})
		}
		candidates = append(candidates, map[string]any{"place": id, "scores": scores})
	}
	return []string{
		completion(t, "tool_calls", map[string]any{"role": "assistant", "tool_calls": calls}),
		content(t, map[string]any{"candidates": candidates,
			"dayFrame": []any{map[string]any{"date": "2026-12-15", "period": "morning", "placeIds": ids}}}),
	}
}

// draftAnswer schedules p001 with two teas for m1 only, so that the scorer
// prices a quantity and a member.
func draftAnswer(t *testing.T) string {
	t.Helper()
	return content(t, map[string]any{"stops": []any{map[string]any{"date": "2026-12-15", "place": "p001",
		"start": "09:00", "end": "10:00", "items": []any{
			map[string]any{"item": "p001-ticket"},
			map[string]any{"item": "p001-tea", "qty": 2, "for": []string{"m1"}},
		}}}})
}

// runBatch runs the built command on the workspace and returns its manifest.
func runBatch(t *testing.T, root string, answers []string) exportedManifest {
	t.Helper()
	out := at(root, "out")
	model, hits := scriptedModel(t, answers...)
	got, forecastHits := runAgainst(t, executable, arguments(root, out), model)
	if got.code != 0 || int(hits.Load()) != len(answers) || forecastHits != 0 {
		t.Fatalf("code = %d with %d model and %d forecast requests, stderr = %q", got.code, hits.Load(), forecastHits, got.stderr)
	}
	return requireExport(t, out)
}

// outputs are the files of a run that the scorer reads.
type outputs struct{ plans, tools string }

// copyOutputs copies the scored files, so that no case changes the runner's.
func copyOutputs(t *testing.T, out string) outputs {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"plans.jsonl", "tool-log.jsonl"} {
		content, err := os.ReadFile(at(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return outputs{plans: at(dir, "plans.jsonl"), tools: at(dir, "tool-log.jsonl")}
}

// score runs the unchanged scorer and returns its exit code and the rules each
// request broke. A scorer that cannot read its input writes no report.
func score(t *testing.T, node, scorer, root string, run outputs) (code int, broken map[string][]string, printed string) {
	t.Helper()
	report := filepath.Join(t.TempDir(), "report.json")
	command := exec.CommandContext(t.Context(), node, scorer, "--data", at(root, "data"),
		"--requests", at(root, "requests.jsonl"), "--plans", run.plans, "--tools", run.tools, "--json", report)
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	err := command.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	code, printed = command.ProcessState.ExitCode(), output.String()
	raw, err := os.ReadFile(report)
	if errors.Is(err, os.ErrNotExist) {
		return code, nil, printed
	}
	if err != nil {
		t.Fatal(err)
	}
	var read struct {
		Violations []struct{ Request, Rule string }
	}
	if err := json.Unmarshal(raw, &read); err != nil {
		t.Fatal(err)
	}
	broken = map[string][]string{}
	for _, violation := range read.Violations {
		broken[violation.Request] = append(broken[violation.Request], violation.Rule)
	}
	return code, broken, printed
}

// publishedScorer is the absolute path of the unchanged scorer.
func publishedScorer(t *testing.T) string {
	t.Helper()
	scorer, err := filepath.Abs("../../../../tests/evaluation/travel-eval/eval.mjs")
	if err != nil {
		t.Fatal(err)
	}
	return scorer
}

// FEAT-007-T02.6: the unchanged published scorer reads the outputs of a batch,
// and its verdict stays apart from how the runner ended.
func TestUnchangedScorerReadsTheOutputsOfABatch(t *testing.T) {
	node, scorer := requireNode(t), publishedScorer(t)
	scorerBytes, err := os.ReadFile(scorer)
	if err != nil {
		t.Fatal(err)
	}
	// The first request gets a plan. The model proposes no place for the second
	// although enough are eligible, so it ends without one.
	root, ids := scorerPlaces(t, 9)
	write(t, root, "requests.jsonl", groupLine("planned")+groupLine("unplanned"))
	manifest := runBatch(t, root, append(proposalAnswers(t, ids), draftAnswer(t), emptyProposal))
	if len(manifest.Requests) != 2 || !manifest.Requests[0].PlanWritten || manifest.Requests[1].PlanWritten {
		t.Fatalf("requests = %+v, want one plan", manifest.Requests)
	}
	out := at(root, "out")
	// The manifest names the scorer whose bytes score this batch.
	raw, err := os.ReadFile(at(out, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	type input struct{ Role, Version, SHA256 string }
	var recorded struct{ Inputs []input }
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}
	want := input{"scorer", scorerRevision, fmt.Sprintf("%x", sha256.Sum256(scorerBytes))}
	if !slices.Contains(recorded.Inputs, want) {
		t.Fatalf("manifest inputs = %+v, want %+v of %s", recorded.Inputs, want, scorer)
	}
	before := tree(t, root)

	t.Run("the outputs as written", func(t *testing.T) {
		code, broken, printed := score(t, node, scorer, root, copyOutputs(t, out))
		// The bar is missed for the missing plan. The other plan breaks no
		// rule, its cost and tool count included.
		want := map[string][]string{"unplanned": {"MISSING_PLAN"}}
		if code != 1 || !maps.EqualFunc(broken, want, slices.Equal) {
			t.Errorf("code = %d, violations = %v, want %v:\n%s", code, broken, want, printed)
		}
	})
	t.Run("a changed cost", func(t *testing.T) {
		run := copyOutputs(t, out)
		edit(t, run.plans, `"m1":70000`, `"m1":70001`)
		code, broken, printed := score(t, node, scorer, root, run)
		if code != 1 || !slices.Equal(broken["planned"], []string{"COST_MISMATCH"}) || !strings.Contains(printed, "FAIL (") {
			t.Errorf("code = %d, violations = %v:\n%s", code, broken, printed)
		}
	})
	t.Run("a missing input", func(t *testing.T) {
		run := copyOutputs(t, out)
		if err := os.Remove(run.tools); err != nil {
			t.Fatal(err)
		}
		if code, broken, printed := score(t, node, scorer, root, run); code != 2 || broken != nil {
			t.Errorf("code = %d, violations = %v:\n%s", code, broken, printed)
		}
	})

	// Scoring changes nothing that the runner wrote.
	requireUnchanged(t, root, before)
}

// FEAT-007-T02.6.AC1: a shortfall is a missing plan to the scorer. With seven
// places the dataset cannot make a complete proposal for any request.
func TestUnchangedScorerReportsAShortfallAsAMissingPlan(t *testing.T) {
	node, scorer := requireNode(t), publishedScorer(t)
	root, ids := scorerPlaces(t, 7)
	write(t, root, "requests.jsonl", groupLine("short"))
	manifest := runBatch(t, root, proposalAnswers(t, ids))
	if len(manifest.Requests) != 1 || manifest.Requests[0].Reason != "candidateShortfall" || manifest.Requests[0].PlanWritten {
		t.Fatalf("requests = %+v, want a shortfall", manifest.Requests)
	}

	code, broken, printed := score(t, node, scorer, root, copyOutputs(t, at(root, "out")))
	want := map[string][]string{"short": {"MISSING_PLAN"}}
	if code != 1 || !maps.EqualFunc(broken, want, slices.Equal) {
		t.Errorf("code = %d, violations = %v, want %v:\n%s", code, broken, want, printed)
	}
}
