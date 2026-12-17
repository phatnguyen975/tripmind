package evaluation_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const draft = `{"stops":[{"date":"2026-12-15","place":"p001","start":"09:00","end":"10:00","items":[{"item":"p001-ticket"}]}]}`

func toolCall(ref, name, arguments string) planning.AgentToolCall {
	return planning.AgentToolCall{Ref: ref, Name: name, Arguments: json.RawMessage(arguments)}
}

func written(t *testing.T, write func(io.Writer, []evaluation.RequestRun) error, runs []evaluation.RequestRun) []string {
	t.Helper()
	var out bytes.Buffer
	if err := write(&out, runs); err != nil {
		t.Fatal(err)
	}
	return strings.FieldsFunc(out.String(), func(r rune) bool { return r == '\n' })
}

func wantLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// mixedRound is a batch with a member list, a search and a broken menu call.
var mixedRound = [][]planning.AgentToolCall{{
	toolCall("1", "get_profile", `{"member":"me"}`),
	toolCall("2", "search_places", `{}`),
	toolCall("3", "get_menu", `{"places":["p001" <&>`),
}}

func TestToolLogHasOneRowPerCountedAttemptInOrder(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	model.generationRounds = mixedRound
	got := written(t, evaluation.WriteToolLog, runPlanner(t, model.planner(), batch))

	var want []string
	for _, id := range []string{"first", "second"} {
		row := `{"requestId":"` + id + `","seq":`
		want = append(want,
			row+`1,"tool":"get_profile","args":{"member":"me"}}`,
			row+`2,"tool":"search_places","args":{}}`,
			row+`3,"tool":"get_menu","args":{"place":"p001"}}`,
			row+`4,"tool":"get_travel_time","args":{"from":"p001","to":"p002"}}`,
			row+`5,"tool":"get_weather","args":{"date":"2026-12-15"}}`,
			row+`6,"tool":"get_profile","args":{"member":"me"}}`,
			row+`7,"tool":"search_places","args":{}}`,
			row+`8,"tool":"get_menu","args":"{\"places\":[\"p001\" <&>"}`,
			row+`9,"tool":"compute_cost","args":`+draft+`}`,
			row+`10,"tool":"validate_plan","args":`+draft+`}`,
		)
	}
	wantLines(t, got, want)
}

func TestToolLogKeepsEveryCallAsItWasMade(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	batch.Requests = batch.Requests[:1]
	batch.Requests[0].Budget = evaluation.Budget{Kind: evaluation.GroupBudget, LimitVnd: 900000,
		Members: []evaluation.Member{{ID: "Anh"}, {ID: "BINH"}}}
	model.members = []string{"Anh", "BINH"}
	model.generationRounds = [][]planning.AgentToolCall{{
		toolCall("1", "get_profile", `{"member":"Anh"}`),
		toolCall("2", "search_places", `{}`),
		toolCall("3", "get_menu", `{"places":"p001"}`),
		toolCall("4", "drop_tables", `{"z":1,"a":2}`),
		toolCall("5", "get_menu", ``),
	}}
	runs, err := model.planner().Run(t.Context(), batch)
	if err != nil {
		t.Fatal(err)
	}

	row := `{"requestId":"first","seq":`
	wantLines(t, written(t, evaluation.WriteToolLog, runs), []string{
		row + `1,"tool":"get_profile","args":{"member":"Anh"}}`,
		row + `2,"tool":"search_places","args":{}}`,
		row + `3,"tool":"get_menu","args":{"place":"p001"}}`,
		row + `4,"tool":"get_travel_time","args":{"from":"p001","to":"p002"}}`,
		row + `5,"tool":"get_weather","args":{"date":"2026-12-15"}}`,
		row + `6,"tool":"get_profile","args":{"member":"Anh"}}`,
		row + `7,"tool":"search_places","args":{}}`,
		row + `8,"tool":"get_menu","args":{"places":"p001"}}`,
		row + `9,"tool":"drop_tables","args":{"z":1,"a":2}}`,
		row + `10,"tool":"get_menu","args":""}`,
		row + `11,"tool":"compute_cost","args":` + draft + `}`,
		row + `12,"tool":"validate_plan","args":` + draft + `}`,
	})
}

func TestModelTurnsRepairsAndRefusedRoundsMakeNoRow(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	batch.Requests = batch.Requests[:1]
	over := make([]planning.AgentToolCall, 11)
	for i := range over {
		over[i] = toolCall(placeNo(i), "get_menu", `{"place":"p001"}`)
	}

	tests := map[string]struct {
		change  func()
		outcome string
		rows    []string
	}{
		"a repaired draft": {
			change: func() { model.generationRounds, model.refused = nil, 1 },
			// Both drafts are priced and validated; the repair itself is not a tool.
			rows: []string{"get_profile", "search_places", "get_menu", "get_travel_time", "get_weather", "compute_cost", "validate_plan", "compute_cost", "validate_plan"},
		},
		"a round over the tool limit": {
			change: func() {
				model.generation = []planning.AgentModelTurn{refusedVisit(), {Calls: over}}
			},
			outcome: "toolLimit",
			rows:    []string{"get_profile", "search_places", "get_menu", "get_travel_time", "get_weather", "compute_cost", "validate_plan"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			model.asked = 0
			tc.change()
			runs, err := model.planner().Run(t.Context(), batch)
			if err != nil {
				t.Fatal(err)
			}
			var tools []string
			for _, attempt := range runs[0].Attempts {
				tools = append(tools, attempt.Tool)
			}
			if runs[0].Outcome != tc.outcome || !slices.Equal(tools, tc.rows) || runs[0].Usage.ToolAttempts != len(tc.rows) {
				t.Errorf("run = %+v with tools %v, want %q and %v", runs[0], tools, tc.outcome, tc.rows)
			}
		})
	}
}

func TestAnUnknownOutcomeFailsIntegrityAndMakesNoRow(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	planner := evaluation.Intercepting(model.planner(),
		func(request planning.AgentDispatchRequest, reports []planning.AgentAttemptReport) []planning.AgentAttemptReport {
			if request.Operation == planning.AgentCostCheck {
				return nil
			}
			return reports
		})

	runs, err := planner.Run(t.Context(), batch)

	if !errors.Is(err, evaluation.ErrEvidenceIntegrity) {
		t.Fatalf("error = %v, want an evidence integrity failure", err)
	}
	if len(runs) != 1 || len(runs[0].Attempts) != proposalTool+evidenceTool || runs[0].Usage.ToolAttempts != proposalTool+evidenceTool+1 {
		t.Errorf("runs = %+v, want the failed request with %d rows of %d counted attempts", runs, proposalTool+evidenceTool, proposalTool+evidenceTool+1)
	}
}

func TestRunEvidenceDescribesEachRowWithoutItsContent(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	batch.Requests = batch.Requests[:1]
	model.generationRounds = mixedRound
	planner := evaluation.Intercepting(model.planner(),
		func(request planning.AgentDispatchRequest, reports []planning.AgentAttemptReport) []planning.AgentAttemptReport {
			if request.Operation != planning.AgentModelAttempt {
				model.now = model.now.Add(7 * time.Millisecond)
			}
			return reports
		})
	runs, err := planner.Run(t.Context(), batch)
	if err != nil {
		t.Fatal(err)
	}

	row := `{"requestId":"first","runId":"evaluation-first","seq":`
	wantLines(t, written(t, evaluation.WriteRunEvidence, runs), []string{
		row + `1,"stage":"proposal","origin":"backendCheck","argumentsValid":true,"outcome":"succeeded","durationMs":7}`,
		row + `2,"stage":"proposal","origin":"backendCheck","argumentsValid":true,"outcome":"succeeded","durationMs":7}`,
		row + `3,"stage":"proposal","origin":"backendCheck","argumentsValid":true,"outcome":"succeeded","durationMs":7}`,
		row + `4,"stage":"generation","origin":"backendCheck","argumentsValid":true,"outcome":"succeeded","durationMs":7}`,
		row + `5,"stage":"generation","origin":"backendCheck","argumentsValid":true,"outcome":"succeeded","durationMs":7}`,
		row + `6,"stage":"generation","origin":"model","argumentsValid":true,"outcome":"rejected","durationMs":7}`,
		row + `7,"stage":"generation","origin":"model","argumentsValid":true,"outcome":"rejected","durationMs":7}`,
		row + `8,"stage":"generation","origin":"model","argumentsValid":false,"outcome":"rejected","durationMs":7}`,
		row + `9,"stage":"generation","origin":"backendCheck","argumentsValid":true,"outcome":"succeeded","durationMs":7}`,
		row + `10,"stage":"generation","origin":"backendCheck","argumentsValid":true,"outcome":"succeeded","durationMs":7}`,
	})
}
