package evaluation_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var provenance = evaluation.Provenance{
	CodeRevision: "abc123", ModifiedTree: true,
	Model: planning.AgentExecutionProfile{Version: "eval+1", Provider: "fake", Model: "fake-model",
		Endpoint: "https://model.invalid/v1/chat/completions", PromptRevision: "p1", ToolSchemaRevision: "s1"},
	Inputs: []evaluation.InputRecord{{Role: "requests", Name: "requests.jsonl", SHA256: "aa"}},
}

func hashOf(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func exported(t *testing.T, runs []evaluation.RequestRun) string {
	t.Helper()
	dir := t.TempDir()
	if err := evaluation.Export(dir, runs, provenance); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestExportWritesTheManifestOverTheWrittenOutputs(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	model.tokens = 100
	// The first request takes three turns, so the second fails at its first.
	model.failures = map[int]planning.AgentProviderFailure{3: planning.AgentProviderUnavailable}
	dir := exported(t, runPlanner(t, model.planner(), batch))

	at := func(name string) string { return filepath.Join(dir, name) }
	want := `{"schemaVersion":1,"codeRevision":"abc123","modifiedTree":true,` +
		`"model":{"provider":"fake","model":"fake-model","profileVersion":"eval+1","promptRevision":"p1","toolSchemaRevision":"s1"},` +
		`"inputs":[{"role":"requests","name":"requests.jsonl","sha256":"aa"}],` +
		`"outputs":{"plans.jsonl":"` + hashOf(t, at("plans.jsonl")) + `","tool-log.jsonl":"` + hashOf(t, at("tool-log.jsonl")) + `"},` +
		`"requests":[` +
		`{"requestId":"first","runId":"evaluation-first","outcome":"completed","reason":null,"planWritten":true,` +
		`"toolCalls":7,"seconds":10,"usage":{"inputTokens":200,"outputTokens":20,"costMicros":null}},` +
		`{"requestId":"second","runId":"evaluation-second","outcome":"failed","reason":"providerUnavailable","planWritten":false,` +
		`"toolCalls":5,"seconds":10,"usage":{"inputTokens":100,"outputTokens":10,"costMicros":null}}]}` + "\n"
	if got := read(t, at("manifest.json")); got != want {
		t.Errorf("manifest:\n%s\nwant:\n%s", got, want)
	}
	if plans := read(t, at("plans.jsonl")); strings.Count(plans, "\n") != 1 {
		t.Errorf("plans = %q, want one line", plans)
	}
	evidence := strings.Split(strings.TrimSpace(read(t, at("run-evidence.jsonl"))), "\n")
	if want := []string{
		`{"requestId":"first","runId":"evaluation-first","repairRounds":0,"finalValidation":"valid","usage":{"inputTokens":200,"outputTokens":20,"costMicros":null}}`,
		`{"requestId":"second","runId":"evaluation-second","repairRounds":0,"finalValidation":null,"usage":{"inputTokens":100,"outputTokens":10,"costMicros":null}}`,
	}; len(evidence) != 14 || !slices.Equal(evidence[12:], want) {
		t.Errorf("evidence = %d lines:\n%s", len(evidence), strings.Join(evidence, "\n"))
	}
}

func TestManifestOutcomesStayDistinct(t *testing.T) {
	tests := map[string]struct {
		places int
		change func(*scriptedModel, evaluation.Planner) evaluation.Planner
		record string
	}{
		"a shortfall": {
			places: 7, change: func(_ *scriptedModel, p evaluation.Planner) evaluation.Planner { return p },
			record: `"outcome":"shortfall","reason":"candidateShortfall","planWritten":false,"toolCalls":3`,
		},
		"a limited result": {
			places: 9, change: func(m *scriptedModel, p evaluation.Planner) evaluation.Planner { m.refused = 3; return p },
			record: `"outcome":"limited","reason":"repairLimit","planWritten":true,"toolCalls":11`,
		},
		"a rejected confirmation": {
			places: 9, change: func(_ *scriptedModel, p evaluation.Planner) evaluation.Planner {
				return evaluation.Reviewing(p, func(current int64) int64 { return current + 1 })
			},
			record: `"outcome":"failed","reason":"agent-selection-stale","planWritten":false,"toolCalls":3`,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			batch, model := plannerBatch(t, tc.places)
			batch.Requests = batch.Requests[:1]
			runs, err := tc.change(model, model.planner()).Run(t.Context(), batch)
			if err != nil {
				t.Fatal(err)
			}
			if got := read(t, filepath.Join(exported(t, runs), "manifest.json")); !strings.Contains(got, tc.record) {
				t.Errorf("manifest = %s, want %s", got, tc.record)
			}
		})
	}
}

func TestExportFailuresLeaveNoManifest(t *testing.T) {
	for name, tc := range map[string]struct {
		runs  []evaluation.RequestRun
		block string
		want  error
		named string
	}{
		"rows that do not match the counted attempts": {
			runs: []evaluation.RequestRun{{RequestID: "r", State: "failed", Usage: planning.AgentUsage{ToolAttempts: 1}}},
			want: evaluation.ErrEvidenceIntegrity,
		},
		"an output that cannot be written":  {block: "plans.jsonl", named: "plans.jsonl"},
		"a manifest that cannot be written": {block: "manifest.json", named: "manifest.json"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.block != "" {
				// A directory takes the name of the file.
				if err := os.MkdirAll(filepath.Join(dir, tc.block, "taken"), 0o750); err != nil {
					t.Fatal(err)
				}
			}
			err := evaluation.Export(dir, tc.runs, provenance)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) ||
				!strings.Contains(err.Error(), tc.named) || strings.Contains(err.Error(), dir) {
				t.Errorf("error = %v, want one that names %q and no local path", err, tc.named)
			}
			if info, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil && !info.IsDir() {
				t.Error("a manifest was written")
			}
		})
	}
}

func TestAProviderStopEndsTheBatchOnlyWhenRequestsAreLeft(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	model.failures = map[int]planning.AgentProviderFailure{0: planning.AgentProviderQuotaExhausted}
	if _, err := model.planner().Run(t.Context(), batch); !errors.Is(err, evaluation.ErrProviderStopped) || len(model.stages) != 1 {
		t.Errorf("error = %v after %d turns, want a stop after the first", err, len(model.stages))
	}

	batch, model = plannerBatch(t, 9)
	model.failures = map[int]planning.AgentProviderFailure{3: planning.AgentProviderSpendCapReached}
	runs := runPlanner(t, model.planner(), batch)
	if runs[1].Outcome != "providerLimit" {
		t.Errorf("last run = %+v, want providerLimit", runs[1])
	}
}

// The last request can still end normally after the cancellation, and its
// batch is incomplete all the same.
func TestABatchCancelledDuringItsLastRequestIsIncomplete(t *testing.T) {
	batch, model := plannerBatch(t, 7)
	batch.Requests = batch.Requests[:1]
	ctx, cancel := context.WithCancel(t.Context())
	planner := evaluation.Intercepting(model.planner(),
		func(_ planning.AgentDispatchRequest, reports []planning.AgentAttemptReport) []planning.AgentAttemptReport {
			if len(model.stages) == 1 {
				cancel()
			}
			return reports
		})
	if _, err := planner.Run(ctx, batch); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want the cancellation", err)
	}
}

// The folder of a calendar can be named after a user, so its record holds the
// file name alone.
func TestACalendarRecordNamesNoFolder(t *testing.T) {
	w := newWorkspace(t)
	w.write("alice-private/holidays.json", string(w.read(calendarFile)))
	in := evaluation.Inputs{DataDir: w.path("data"), RequestsFile: w.path("requests.jsonl"),
		CalendarFiles: []string{w.path("alice-private/holidays.json")}}

	records, err := evaluation.HashInputs(in, w.accepted())
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, record := range records {
		if record.Role == "calendar" {
			names = append(names, record.Name)
		}
	}
	if want := []string{"holidays.json"}; !slices.Equal(names, want) {
		t.Errorf("calendar names = %q, want %q", names, want)
	}
}

func TestInputRecordsNameAndHashTheLoadedFiles(t *testing.T) {
	w := newWorkspace(t)
	in := evaluation.Inputs{DataDir: w.path("data"), RequestsFile: w.path("requests.jsonl"),
		CalendarFiles: []string{w.path(calendarFile)}}
	batch := w.accepted()
	records, err := evaluation.HashInputs(in, batch)
	if err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"requests requests.jsonl":                 w.path("requests.jsonl"),
		"places places.json":                      w.path("data/places.json"),
		"menuItems menu_items.json":               w.path("data/menu_items.json"),
		"travelTimes travel_time_matrix.json":     w.path("data/travel_time_matrix.json"),
		"weather weather.json":                    w.path("data/weather.json"),
		"calendar " + filepath.Base(calendarFile): w.path(calendarFile),
		// The pinned scorer of the contract, as imported into the repository.
		"scorer eval.mjs": filepath.Join("..", "..", "..", "..", "tests", "evaluation", "travel-eval", "eval.mjs"),
	}
	var got, want []string
	for _, record := range records {
		got = append(got, record.Role+" "+record.Name+" "+record.SHA256)
	}
	for name, path := range files {
		want = append(want, name+" "+hashOf(t, path))
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("inputs:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
