//go:build integration

package planningintegration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	parityVersion = "parity-v1"
	parityDate    = "2026-12-15"
)

var parityStart = time.Date(2026, time.December, 14, 9, 0, 0, 0, time.UTC)

// parityStep is one model turn of a script and the time it takes.
type parityStep struct {
	took time.Duration
	turn planning.AgentModelTurn
}

// parityModel answers the turns of its script in order on a controlled clock.
type parityModel struct {
	steps []parityStep
	now   time.Time
	asked int
}

func (m *parityModel) clock() time.Time { return m.now }

func (m *parityModel) Turn(context.Context, planning.AgentModelRequest) (planning.AgentModelTurn, error) {
	if m.asked >= len(m.steps) {
		return planning.AgentModelTurn{}, fmt.Errorf("turn %d is not scripted", m.asked+1)
	}
	step := m.steps[m.asked]
	m.asked++
	m.now = m.now.Add(step.took)
	return step.turn, nil
}

// parityEnd is what a run of a script shows through either store.
type parityEnd struct {
	State, Outcome    string
	Attempts, Repairs int
	ProcessingMS      int64
	Turns             int
	// Rows are the counted tool attempts in order.
	Rows []string
	// Result is the draft the run offers, as JSON.
	Result string
}

func parityRow(tool, origin string, valid bool, outcome string, arguments []byte) string {
	return fmt.Sprintf("%s|%s|%t|%s|%s", tool, origin, valid, outcome, arguments)
}

func parityResult(t *testing.T, result *planning.AgentAvailableResult[planning.AgentStageResult]) string {
	t.Helper()
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

// parityBatch holds the given number of places and one request of the group that the
// PostgreSQL run is admitted for.
func parityBatch(t *testing.T, eligible int) evaluation.Batch {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../../internal/evaluation/testdata/valid")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "data", "places.json"))
	if err != nil {
		t.Fatal(err)
	}
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	var ids, items []string
	var places []map[string]any
	var minutes [][]int
	for i := range eligible {
		id := fmt.Sprintf("p%03d", i+1)
		place := maps.Clone(list[0])
		place["id"], place["name"] = id, "Synthetic Museum "+id
		places, ids = append(places, place), append(ids, id)
		items = append(items, fmt.Sprintf(`{"item_id":"%s-ticket","place_id":"%[1]s","name":"Admission","kind":"ticket","price_vnd":40000}`, id))
		row := slices.Repeat([]int{10}, eligible)
		row[i] = 0
		minutes = append(minutes, row)
	}
	write := func(name string, content any) {
		text, ok := content.(string)
		if !ok {
			encoded, err := json.Marshal(content)
			if err != nil {
				t.Fatal(err)
			}
			text = string(encoded)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("data/places.json", places)
	write("data/menu_items.json", "["+strings.Join(items, ",")+"]")
	write("data/travel_time_matrix.json", map[string]any{"mode": "motorbike", "place_ids": ids, "minutes": minutes})
	write("requests.jsonl", `{"id":"parity","asOf":"2026-12-14","dates":["`+parityDate+`"],`+
		`"hours":{"from":"08:00","to":"18:00"},"startingPoint":"p001",`+
		`"budget":{"kind":"group","total":900000,"members":[{"id":"traveler-1"},{"id":"traveler-2"}]},`+
		`"interests":{"traveler-1":["history"],"traveler-2":[]}}`+"\n")
	batch, err := evaluation.LoadBatch(evaluation.Inputs{
		DataDir: filepath.Join(root, "data"), RequestsFile: filepath.Join(root, "requests.jsonl"),
		CalendarFiles: []string{filepath.Join(root, "calendar", "2026", "holidays-VN-2026-r1.json")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return batch
}

// throughCLI runs the script on the CLI's planner and its isolated store.
func throughCLI(t *testing.T, batch evaluation.Batch, steps []parityStep) parityEnd {
	t.Helper()
	model := &parityModel{steps: steps, now: parityStart}
	runs, err := evaluation.Planner{Model: model, Clock: model.clock, Profile: parityProfile()}.Run(t.Context(), batch)
	if err != nil {
		t.Fatal(err)
	}
	run := runs[0]
	end := parityEnd{
		State: run.State, Outcome: run.Outcome, Attempts: run.Usage.ToolAttempts, Repairs: run.Usage.RepairRounds,
		ProcessingMS: run.Usage.Processing.Milliseconds(), Turns: model.asked, Result: parityResult(t, run.Result),
	}
	for _, attempt := range run.Attempts {
		end.Rows = append(end.Rows, parityRow(attempt.Tool, attempt.Origin, attempt.ArgumentsValid, attempt.Outcome, attempt.Arguments))
	}
	return end
}

func parityProfile() planning.AgentExecutionProfile {
	return planning.AgentExecutionProfile{Version: parityVersion, Provider: "fake", Model: "fake",
		PromptRevision: planning.AgentPromptRevision, ToolSchemaRevision: "1"}
}

// parityStore is the PostgreSQL store reading the CLI's dataset instead of the
// published release and calendars that its run is pinned to.
type parityStore struct {
	postgres.PlanningAgentWork
	scope planning.AgentToolScope
}

func (s parityStore) LoadAgentStage(ctx context.Context, claim planning.AgentClaim) (planning.AgentStageInput, error) {
	input, err := s.PlanningAgentWork.LoadAgentStage(ctx, claim)
	if err != nil {
		return input, err
	}
	if !slices.Equal(input.ParticipantRefs, s.scope.ParticipantRefs) || !slices.Equal(input.Days, s.scope.Days) ||
		input.StartingPlaceID != s.scope.StartingPlaceID {
		return input, errors.New("the admitted run is not the request of the batch")
	}
	input.CheckedReleaseID, input.CalendarPins = s.scope.CheckedReleaseID, s.scope.CalendarPins
	return input, nil
}

// throughPostgres runs the script on the same stages with the application's
// store and confirmation transition.
func throughPostgres(t *testing.T, batch evaluation.Batch, steps []parityStep) parityEnd {
	t.Helper()
	model := &parityModel{steps: steps, now: parityStart}
	s := newConfiguredServer(t, serverConfig{published: true, now: model.clock, agentMode: true})
	insertAgentWorkspace(s, sessionRow{id: readOne, group: groupID, request: `{"v":1,"days":[{"date":"` + parityDate +
		`","opensAtMinute":480,"closesAtMinute":1080}],"startingPlaceId":"p001","individualBudgetVnd":null,` +
		`"participantIds":["` + linhID + `","` + minhID + `"]}`})
	runID, err := planning.AgentAdmissions{Store: postgres.PlanningAgentAdmissions{Pool: s.pool}, Now: model.clock,
		ProfileVersion: parityVersion, PendingLimit: 5,
	}.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{SessionID: readOne, InputRevision: 1, IdempotencyKey: "cli-parity-000001"})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := evaluation.NewScope(batch, batch.Requests[0], model.clock)
	if err != nil {
		t.Fatal(err)
	}
	stages := planning.NewAgentPlanningStages(planning.AgentStagePorts{
		Model: model, Catalog: scope.Places().Catalog, Profile: scope.Profiles().Handle,
		Places: scope.Places(), Weather: scope.Weather(nil), Checks: scope.Checks(), Now: model.clock,
	})
	var end parityEnd
	var attempted []string
	runner := planning.AgentStageRunner{
		Store: parityStore{postgres.PlanningAgentWork{Pool: s.pool, Now: model.clock}, scope.ToolScope(runID)},
		Now:   model.clock, Execute: stages.Execute,
		ResolveProfile: func(context.Context, string) (planning.AgentExecutionProfile, error) { return parityProfile(), nil },
		IsolatedAttempts: func(event planning.AgentRunEvidence, arguments json.RawMessage) {
			origin := event.Attempt.Origin
			if origin == "" {
				return
			}
			if origin == "backend" {
				origin = "backendCheck"
			}
			valid := event.Attempt.ArgumentsValid != nil && *event.Attempt.ArgumentsValid
			end.Rows = append(end.Rows, parityRow(event.Attempt.Tool, origin, valid, event.Outcome, arguments))
			attempted = append(attempted, fmt.Sprintf("%s|%t|%s", event.Attempt.Origin, valid, event.Outcome))
		},
	}
	stage := func() {
		if claimed, err := runner.RunOne(s.ctx, 1, 5*time.Minute); err != nil || !claimed {
			t.Fatalf("stage = %t, %v", claimed, err)
		}
	}
	stage()
	read := func() (state, outcome string) {
		var checkpoint []byte
		var processing int64
		if err := s.conn.QueryRow(s.ctx, `SELECT state, COALESCE(outcome_code, ''), tool_attempt_count, repair_rounds_used,
			processing_ms, checkpoint FROM agent_runs WHERE id = $1`, runID).
			Scan(&state, &outcome, &end.Attempts, &end.Repairs, &processing, &checkpoint); err != nil {
			t.Fatal(err)
		}
		kept, err := planning.DecodeAgentCheckpoint(checkpoint)
		if err != nil {
			t.Fatal(err)
		}
		end.ProcessingMS, end.Result = processing, parityResult(t, kept.Data.Result)
		return state, outcome
	}
	var rejected string
	if state, _ := read(); state == "awaiting_confirmation" {
		_, err := postgres.PlanningAgentConfirmations{Pool: s.pool}.ConfirmAgentSelection(s.ctx, planning.AgentConfirmationCommand{
			CreatorID: linhID, SessionID: readOne, RunID: runID, Revision: 1, PendingLimit: 5, At: model.now,
		})
		switch {
		case errors.Is(err, planning.ErrAgentRunLimitReached):
			rejected = "agent-run-limit-reached"
		case err != nil:
			t.Fatal(err)
		default:
			stage()
		}
	}
	state, outcome := read()
	end.State, end.Outcome, end.Turns = state, outcome, model.asked
	if rejected != "" {
		end.Outcome = rejected
	}
	rows, err := s.conn.Query(s.ctx, `SELECT concat_ws('|', details->>'origin', details->>'argumentsValid', outcome)
		FROM agent_run_events WHERE run_id = $1 AND details ? 'origin' ORDER BY event_no`, runID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var recorded []string
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		recorded = append(recorded, row)
	}
	if err := rows.Err(); err != nil || !slices.Equal(recorded, attempted) {
		t.Errorf("recorded attempts = %v, %v, want %v", recorded, err, attempted)
	}
	return end
}

// FEAT-007-T02.5.AC4: the same scripts end alike through the CLI's isolated
// store and the application's PostgreSQL store.
func TestAgentCLIAndApplicationStoresBoundARunAlike(t *testing.T) {
	// Seven eligible places are one too few for a complete proposal.
	batch, scarce := parityBatch(t, 9), parityBatch(t, 7)
	var places []string
	for i := range 9 {
		places = append(places, fmt.Sprintf("p%03d", i+1))
	}
	asJSON := func(value any) string {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(encoded)
	}
	call := func(ref, name, arguments string) planning.AgentToolCall {
		return planning.AgentToolCall{Ref: ref, Name: name, Arguments: json.RawMessage(arguments)}
	}
	calls := func(list ...planning.AgentToolCall) planning.AgentModelTurn {
		return planning.AgentModelTurn{Calls: list}
	}
	read := calls(call("1", "get_profile", `{"members":["traveler-1","traveler-2"]}`),
		call("2", "search_places", `{}`), call("3", "get_menu", asJSON(map[string]any{"places": places})))
	added := calls(call("4", "get_profile", `{"members":["traveler-1"],"accountId":"other"}`),
		call("5", "search_places", `{"runId":"other"}`), call("6", "get_weather", `{}`))
	proposal := func(count int) planning.AgentModelTurn {
		var candidates []any
		for _, id := range places[:count] {
			var scores []any
			for _, member := range []string{"traveler-1", "traveler-2"} {
				scores = append(scores, map[string]any{"member": member, "score": 8, "rationale": "A quiet place to visit."})
			}
			candidates = append(candidates, map[string]any{"place": id, "scores": scores})
		}
		return planning.AgentModelTurn{Output: json.RawMessage(asJSON(map[string]any{"candidates": candidates,
			"dayFrame": []any{map[string]any{"date": parityDate, "period": "morning", "placeIds": places[:count]}}}))}
	}
	draft := func(start string) planning.AgentModelTurn {
		return planning.AgentModelTurn{Output: json.RawMessage(`{"stops":[{"date":"` + parityDate + `","place":"p001","start":"` +
			start + `","end":"10:00","items":[{"item":"p001-ticket"}]}]}`)}
	}
	// A stop before the daily window is checked and found invalid.
	refused, valid := draft("06:00"), draft("09:00")
	var menus []planning.AgentToolCall
	for i := range 6 {
		menus = append(menus, call(fmt.Sprintf("m%d", i), "get_menu", `{"places":["p001"]}`))
	}
	quick := func(turns ...planning.AgentModelTurn) []parityStep {
		steps := make([]parityStep, len(turns))
		for i, turn := range turns {
			steps[i] = parityStep{took: time.Second, turn: turn}
		}
		return steps
	}
	// timed takes the given durations for the first turns of a quick script.
	timed := func(steps []parityStep, took ...time.Duration) []parityStep {
		for i, duration := range took {
			steps[i].took = duration
		}
		return steps
	}

	tests := []struct {
		name           string
		steps          []parityStep
		state, outcome string
		// scarce runs the script on the batch of seven places.
		scarce bool
	}{
		{name: "completed", steps: quick(read, proposal(9), valid), state: "completed"},
		{name: "rejected calls and a repair", steps: quick(added, read, proposal(9), refused, valid), state: "completed"},
		{name: "fewer candidates than eligible places", steps: quick(read, proposal(7)),
			state: "failed", outcome: "invalidModelOutput"},
		{name: "candidate shortfall", steps: quick(calls(
			call("1", "get_profile", `{"members":["traveler-1","traveler-2"]}`), call("2", "search_places", `{}`),
			call("3", "get_menu", asJSON(map[string]any{"places": places[:7]}))), proposal(7)),
			state: "failed", outcome: "candidateShortfall", scarce: true},
		{name: "no allowance to confirm", steps: timed(quick(read, proposal(9)), 60*time.Second, 30*time.Second),
			state: "awaiting_confirmation", outcome: "agent-run-limit-reached"},
		{name: "repair limit", steps: quick(read, proposal(9), refused, refused, refused),
			state: "limited", outcome: "repairLimit"},
		{name: "tool limit", steps: quick(read, proposal(9), refused, calls(menus...)),
			state: "limited", outcome: "toolLimit"},
		{name: "processing limit", steps: timed(quick(read, proposal(9), refused, valid),
			30*time.Second, 30*time.Second, 10*time.Second, 21*time.Second), state: "limited", outcome: "processingLimit"},
		{name: "below a millisecond of processing left", steps: timed(quick(read, proposal(9), valid),
			30*time.Second, 30*time.Second, 30*time.Second-100*time.Microsecond), state: "limited", outcome: "processingLimit"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			batch := batch
			if tc.scarce {
				batch = scarce
			}
			application := throughPostgres(t, batch, tc.steps)
			if application.State != tc.state || application.Outcome != tc.outcome {
				t.Errorf("application = %s/%s, want %s/%s", application.State, application.Outcome, tc.state, tc.outcome)
			}
			if cli := throughCLI(t, batch, tc.steps); !reflect.DeepEqual(cli, application) {
				t.Errorf("cli         = %+v\napplication = %+v", cli, application)
			}
		})
	}
}
