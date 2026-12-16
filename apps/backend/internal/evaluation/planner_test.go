package evaluation_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	turnTime     = 5 * time.Second
	proposalTool = 3 // get_profile, search_places and get_menu
	backendTool  = 2 // compute_cost and validate_plan
)

// scriptedModel proposes every place of the dataset and schedules the first
// one. Each turn takes its scripted time on the clock.
type scriptedModel struct {
	places int
	now    time.Time
	// turns is the duration of each proposal turn that differs from turnTime.
	turns []time.Duration
	// stages lists the stage of every turn.
	stages []string
	asked  int
	// refused is how many drafts schedule a stop outside the daily window.
	refused int
	// draft replaces the draft of a generation turn.
	draft string
	// outage makes the provider unavailable once the refused drafts are used.
	outage bool
	// failures are the provider failures of the turns, by turn index.
	failures map[int]planning.AgentProviderFailure
	// tokens is what each turn states that it read; it wrote a tenth of it.
	tokens int64
	// rounds are the tool rounds of a proposal, in place of the default one.
	rounds [][]planning.AgentToolCall
	// members are the participants each candidate is scored for.
	members []string
	// proposal replaces the output of a proposal turn.
	proposal string
	// generation holds the answers of the first generation turns, in order.
	generation []planning.AgentModelTurn
	// requests are what every turn was asked.
	requests []planning.AgentModelRequest
}

func (m *scriptedModel) clock() time.Time { return m.now }

func (m *scriptedModel) Turn(_ context.Context, request planning.AgentModelRequest) (planning.AgentModelTurn, error) {
	m.stages = append(m.stages, request.Stage)
	m.requests = append(m.requests, request)
	took := turnTime
	if m.asked < len(m.turns) {
		took = m.turns[m.asked]
	}
	m.asked++
	m.now = m.now.Add(took)
	if failure, failed := m.failures[m.asked-1]; failed {
		return planning.AgentModelTurn{}, &planning.AgentModelError{Failure: failure}
	}
	turn, err := m.answer(request)
	if m.tokens > 0 {
		read, wrote := m.tokens, m.tokens/10
		turn.Usage = planning.AgentAttemptEvidence{InputTokens: &read, OutputTokens: &wrote}
	}
	return turn, err
}

func (m *scriptedModel) answer(request planning.AgentModelRequest) (planning.AgentModelTurn, error) {
	if request.Stage == "generation" {
		if len(m.generation) > 0 {
			turn := m.generation[0]
			m.generation = m.generation[1:]
			return turn, nil
		}
		if m.outage && m.refused == 0 {
			return planning.AgentModelTurn{}, &planning.AgentModelError{Failure: planning.AgentProviderUnavailable}
		}
		if m.draft != "" {
			return planning.AgentModelTurn{Output: json.RawMessage(m.draft)}, nil
		}
		start, end := "09:00", "10:00"
		if m.refused > 0 {
			m.refused, start, end = m.refused-1, "06:00", "07:00"
		}
		return planning.AgentModelTurn{Output: json.RawMessage(`{"stops":[{"date":"2026-12-15","place":"p001",` +
			`"start":"` + start + `","end":"` + end + `","items":[{"item":"p001-ticket"}]}]}`)}, nil
	}
	var ids []string
	var candidates []any
	for i := range m.places {
		ids = append(ids, placeNo(i))
		var scores []any
		for _, member := range strings.Fields(cmp.Or(strings.Join(m.members, " "), "me")) {
			scores = append(scores, map[string]any{"member": member, "score": 8, "rationale": "A quiet place to visit."})
		}
		candidates = append(candidates, map[string]any{"place": placeNo(i), "scores": scores})
	}
	if len(request.Rounds) < len(m.rounds) {
		return planning.AgentModelTurn{Calls: m.rounds[len(request.Rounds)]}, nil
	}
	if len(request.Rounds) == 0 && m.rounds == nil {
		menu, _ := json.Marshal(map[string]any{"place": placeNo(1)})
		member, _ := json.Marshal(map[string]any{"member": strings.Fields(cmp.Or(strings.Join(m.members, " "), "me"))[0]})
		return planning.AgentModelTurn{Calls: []planning.AgentToolCall{
			{Ref: "1", Name: "get_profile", Arguments: member},
			{Ref: "2", Name: "search_places", Arguments: json.RawMessage(`{}`)},
			{Ref: "3", Name: "get_menu", Arguments: menu},
		}}, nil
	}
	if m.proposal != "" {
		return planning.AgentModelTurn{Output: json.RawMessage(m.proposal)}, nil
	}
	output, _ := json.Marshal(map[string]any{"candidates": candidates,
		"dayFrame": []any{map[string]any{"date": "2026-12-15", "period": "morning", "placeIds": ids}}})
	return planning.AgentModelTurn{Output: output}, nil
}

func (m *scriptedModel) planner() evaluation.Planner {
	return evaluation.Planner{Model: m, Clock: m.clock, Profile: planning.AgentExecutionProfile{
		Version: "eval", Provider: "fake", Model: "fake",
		PromptRevision: planning.AgentPromptRevision, ToolSchemaRevision: "1",
	}}
}

func placeNo(i int) string { return fmt.Sprintf("p%03d", i+1) }

// plannerBatch holds the given number of eligible places and two individual
// requests.
func plannerBatch(t *testing.T, places int) (evaluation.Batch, *scriptedModel) {
	t.Helper()
	w := newWorkspace(t)
	var list []map[string]any
	if err := json.Unmarshal(w.read("data/places.json"), &list); err != nil {
		t.Fatal(err)
	}
	out := make([]map[string]any, places)
	for i := range out {
		out[i] = maps.Clone(list[0])
		out[i]["id"], out[i]["name"] = placeNo(i), "Synthetic Museum "+placeNo(i)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	w.write("data/places.json", string(raw))
	var items []string
	var ids []string
	minutes := make([][]int, places)
	for i := range places {
		ids = append(ids, placeNo(i))
		items = append(items, fmt.Sprintf(`{"item_id":"%s-ticket","place_id":"%[1]s","name":"Admission","kind":"ticket","price_vnd":40000}`, placeNo(i)))
		minutes[i] = slices.Repeat([]int{10}, places)
		minutes[i][i] = 0
	}
	w.write("data/menu_items.json", "["+strings.Join(items, ",")+"]")
	matrix, err := json.Marshal(map[string]any{"mode": "motorbike", "place_ids": ids, "minutes": minutes})
	if err != nil {
		t.Fatal(err)
	}
	w.write("data/travel_time_matrix.json", string(matrix))
	var requests []string
	for _, id := range []string{"first", "second"} {
		requests = append(requests, `{"id":"`+id+`","asOf":"2026-12-14","dates":["2026-12-15"],`+
			`"hours":{"from":"08:00","to":"18:00"},"startingPoint":"p001",`+
			`"budget":{"kind":"individual","amount":300000},"interests":{"me":["history"]}}`)
	}
	w.write("requests.jsonl", strings.Join(requests, "\n")+"\n")
	return w.accepted(), &scriptedModel{places: places, now: time.Date(2026, time.December, 14, 9, 0, 0, 0, time.UTC)}
}

func runPlanner(t *testing.T, planner evaluation.Planner, batch evaluation.Batch) []evaluation.RequestRun {
	t.Helper()
	runs, err := planner.Run(t.Context(), batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %d, want one for each of the 2 requests", len(runs))
	}
	return runs
}

var (
	proposed  = []string{"proposal", "proposal"}
	generated = []string{"proposal", "proposal", "generation"}
)

func TestPlannerConfirmsACompleteProposalWithEveryCandidate(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	runs := runPlanner(t, model.planner(), batch)

	got := runs[0]
	if got.RequestID != "first" || got.State != "completed" || got.Outcome != "" {
		t.Fatalf("run = %+v, want first completed", got)
	}
	selection := got.Selection
	if selection == nil || selection.Revision != 1 || len(selection.AllowedPlaceIDs) != 9 ||
		len(selection.PinnedPlaceIDs) != 0 || len(selection.RemovedPlaceIDs) != 0 {
		t.Errorf("selection = %+v, want revision 1 of all nine candidates", selection)
	}
	if got.Result == nil || got.Result.Value.Validation != "valid" {
		t.Errorf("result = %+v, want a valid draft", got.Result)
	}
	if want := slices.Concat(generated, generated); !slices.Equal(model.stages, want) {
		t.Errorf("model turns = %v, want %v", model.stages, want)
	}
}

func TestPlannerEndsAShortfallWithoutConfirmationAndRunsTheNextRequest(t *testing.T) {
	batch, model := plannerBatch(t, 7)
	runs := runPlanner(t, model.planner(), batch)

	for i, got := range runs {
		if got.State != "failed" || got.Outcome != "candidateShortfall" || got.Selection != nil || got.Result != nil ||
			got.Usage.ToolAttempts != proposalTool {
			t.Errorf("run %d = %+v, want a candidateShortfall with %d attempts", i, got, proposalTool)
		}
	}
	if want := slices.Concat(proposed, proposed); !slices.Equal(model.stages, want) {
		t.Errorf("model turns = %v, want %v", model.stages, want)
	}
}

func TestPlannerDispatchesNoGenerationForARejectedConfirmation(t *testing.T) {
	tests := map[string]struct {
		change func(m *scriptedModel, p evaluation.Planner) evaluation.Planner
		want   string
	}{
		"stale revision": {
			change: func(_ *scriptedModel, p evaluation.Planner) evaluation.Planner {
				return evaluation.Reviewing(p, func(current int64) int64 { return current + 1 })
			},
			want: "agent-selection-stale",
		},
		// The proposal spends the whole processing allowance.
		"no allowance for another generation": {
			change: func(m *scriptedModel, p evaluation.Planner) evaluation.Planner {
				m.turns = []time.Duration{60 * time.Second, 30 * time.Second, 60 * time.Second, 30 * time.Second}
				return p
			},
			want: "agent-run-limit-reached",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			batch, model := plannerBatch(t, 9)
			runs := runPlanner(t, tc.change(model, model.planner()), batch)

			if got := runs[0]; got.State != "awaiting_confirmation" || got.Outcome != tc.want ||
				got.Selection != nil || got.Result != nil {
				t.Errorf("run = %+v, want the confirmation rejected with %s", got, tc.want)
			}
			if want := slices.Concat(proposed, proposed); !slices.Equal(model.stages, want) {
				t.Errorf("model turns = %v, want %v", model.stages, want)
			}
		})
	}
}

func TestPlannerCarriesUsageIntoGenerationAndStartsEachRequestFromZero(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	// The wait for confirmation is ten minutes of the clock.
	planner := evaluation.Reviewing(model.planner(), func(current int64) int64 {
		model.now = model.now.Add(10 * time.Minute)
		return current
	})

	want := planning.AgentUsage{ToolAttempts: proposalTool + backendTool, Processing: 3 * turnTime}
	for i, got := range runPlanner(t, planner, batch) {
		if got.State != "completed" || got.Usage != want {
			t.Errorf("run %d = %s with %+v, want completed with %+v", i, got.State, got.Usage, want)
		}
	}
}

func TestPlannerCountsARepairRoundAgainstItsRequestOnly(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	model.refused = 1
	runs := runPlanner(t, model.planner(), batch)

	for i, want := range []int{1, 0} {
		if got := runs[i]; got.State != "completed" || got.Usage.RepairRounds != want {
			t.Errorf("run %d = %s with %+v, want completed after %d repair rounds", i, got.State, got.Usage, want)
		}
	}
}
