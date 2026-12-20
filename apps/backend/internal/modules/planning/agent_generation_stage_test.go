package planning

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// generationStore accounts with the real allowance rules and logs what was
// reserved, sent and settled, in order.
type generationStore struct {
	input   AgentStageInput
	log     *[]string
	commits []recordedCommit
	events  int64
	// now is the clock that dispatch deadlines follow; nil is the fixed one.
	now func() time.Time
	// settled runs after each settlement with its log entry.
	settled func(string)
}

func (s *generationStore) Claim(context.Context, int, time.Duration) (AgentClaim, bool, error) {
	revision := int64(1)
	return AgentClaim{RunID: "run-1", SessionID: "session-1", ActorID: "account-1", Stage: "generation",
		StageRevision: 2, SelectionRevision: &revision, ProfileVersion: "fixture",
		ExpiresAt: proposalStageNow.Add(time.Hour)}, true, nil
}

func (s *generationStore) BeginAgentStage(context.Context, AgentClaim) error { return nil }

func (s *generationStore) LoadAgentStage(context.Context, AgentClaim) (AgentStageInput, error) {
	return s.input, nil
}

func (s *generationStore) CommitAgentStage(_ context.Context, _ AgentClaim, data *AgentStageData, progress AgentProgress) (AgentUsage, error) {
	s.commits = append(s.commits, recordedCommit{data, progress})
	return s.input.Usage, nil
}

func (s *generationStore) ReserveDispatch(_ context.Context, _ AgentClaim, request AgentDispatchRequest) (AgentDispatchReservation, error) {
	allowance, err := s.input.Usage.Allow(request.Operation, request.BatchSize)
	if err != nil {
		return AgentDispatchReservation{}, err
	}
	s.input.Usage.ToolAttempts += allowance.ToolAttempts
	s.input.Usage.RepairRounds += allowance.RepairRounds
	s.events++
	entry := "reserve"
	if request.Operation == AgentRepairRound {
		entry += " repair"
	}
	*s.log = append(*s.log, entry)
	now := proposalStageNow
	if s.now != nil {
		now = s.now()
	}
	return AgentDispatchReservation{RunID: "run-1", FirstEventNo: s.events, AttemptCount: max(1, allowance.ToolAttempts),
		Deadline: now.Add(min(request.Window, allowance.ProcessingLeft))}, nil
}

func (s *generationStore) SettleDispatch(_ context.Context, _ AgentClaim, _ AgentDispatchReservation, settlement AgentDispatchSettlement) error {
	entry := "settle"
	for _, evidence := range settlement.Evidence {
		if evidence.Tool != "" {
			entry += " " + evidence.Origin + ":" + evidence.Tool
		}
	}
	*s.log = append(*s.log, entry)
	if s.settled != nil {
		s.settled(entry)
	}
	return nil
}

// loggedModel is a scripted model that logs each attempt it was sent and how
// long it was given.
type loggedModel struct {
	scriptedModel
	log     *[]string
	windows []time.Duration
}

func (m *loggedModel) Turn(ctx context.Context, request AgentModelRequest) (AgentModelTurn, error) {
	*m.log = append(*m.log, "model")
	if deadline, ok := ctx.Deadline(); ok {
		m.windows = append(m.windows, time.Until(deadline))
	}
	return m.scriptedModel.Turn(ctx, request)
}

type generationRun struct {
	stage AgentGenerationStage
	model *loggedModel
	store *generationStore
	log   []string
}

// newGenerationRun confirms a proposal of p1, p3 and p7 that pins p1 and
// removes p7, for two travelers on the two trip dates of evidenceScope.
func newGenerationRun(used AgentUsage, script ...scriptedTurn) *generationRun {
	run := &generationRun{}
	scope := checkScope()
	stored := AgentStoredProposal{Version: agentStoredProposalVersion, Kind: AgentProposalComplete,
		DayFrame: []AgentDayFrameEntry{
			{Date: "2026-12-20", Period: "morning", PlaceIDs: []string{"p1", "p7"}},
			{Date: "2026-12-21", Period: "evening", PlaceIDs: []string{"p7"}},
		}}
	for _, place := range []string{"p1", "p3", "p7"} {
		stored.Candidates = append(stored.Candidates, AgentProposalCandidate{Place: place,
			Scores: []AgentProposalScore{{Member: "traveler-1", Score: 8, Rationale: "A good fit."}}})
	}
	selection := stored.Confirmed(1, []string{"p1"}, []string{"p7"})
	run.store = &generationStore{log: &run.log, input: AgentStageInput{
		Usage: used, Checkpoint: AgentStageData{CheckedPlaceIDs: []string{"p1", "p3"}},
		CheckedReleaseID: scope.CheckedReleaseID, CalendarPins: scope.CalendarPins, Language: English,
		Days: scope.Days, StartingPlaceID: scope.StartingPlaceID, ParticipantRefs: scope.ParticipantRefs,
		Proposal: &stored, Selection: &selection,
	}}
	run.model = &loggedModel{scriptedModel: scriptedModel{script: script}, log: &run.log}
	checks, forecasts, catalog := checkTools()
	budget, cap := Vnd(500000), capForTest
	checks.Limits = func(context.Context, AgentToolScope) (AgentSpendingLimits, error) {
		return AgentSpendingLimits{Mode: GroupTrip, BudgetVnd: &budget, Members: []AgentMemberLimit{
			{Ref: "traveler-1", Eligible: true, CapVnd: &cap}, {Ref: "traveler-2", Eligible: true},
		}}, nil
	}
	run.stage = AgentGenerationStage{
		Model: run.model, Places: AgentPlaces{Catalog: catalog, Calendars: checks.Calendars},
		Weather: AgentWeather{Catalog: catalog, Calendars: checks.Calendars, Forecasts: forecasts, Now: checks.Now},
		Checks:  checks, ModelWindow: 200 * time.Second, ToolWindow: 10 * time.Second,
		Now: func() time.Time { return proposalStageNow },
	}
	return run
}

func (r *generationRun) run(t *testing.T) recordedCommit {
	t.Helper()
	_, err := AgentStageRunner{
		Store: r.store, Now: r.stage.Now, Execute: r.stage.Execute,
		ResolveProfile: func(_ context.Context, version string) (AgentExecutionProfile, error) {
			return AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
				PromptRevision: AgentGenerationPromptRevision, ToolSchemaRevision: "tools"}, nil
		},
	}.RunOne(t.Context(), 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.store.commits) == 0 {
		t.Fatal("the stage committed nothing")
	}
	return r.store.commits[len(r.store.commits)-1]
}

// bothPlaces visits the pin and the other remaining place with a checked
// selection for everyone: 80,000 VND for the two travelers.
func bothPlaces(t *testing.T) scriptedTurn {
	t.Helper()
	return answers(t, json.RawMessage(draftJSON(
		stopJSON("2026-12-20", "p1", "09:00", "10:00", `{"item":"p1-t"}`),
		stopJSON("2026-12-20", "p3", "20:00", "21:00", `{"item":"p3-f"}`),
	)))
}

func completedResult(t *testing.T, outcome recordedCommit) AgentStageResult {
	t.Helper()
	if outcome.progress.State != "completed" || outcome.data == nil || outcome.data.Result == nil {
		t.Fatalf("outcome = %+v, data %+v, want a completed run with a result", outcome.progress, outcome.data)
	}
	return outcome.data.Result.Value
}

// FEAT-006-T06.3-AC-01
func TestAgentGenerationStageChecksAConformingDraft(t *testing.T) {
	run := newGenerationRun(AgentUsage{}, bothPlaces(t))

	outcome := run.run(t)

	result := completedResult(t, outcome)
	wantLog := []string{"reserve", "settle backend:get_travel_time backend:get_weather", "reserve", "model", "settle",
		"reserve", "settle backend:compute_cost", "reserve", "settle backend:validate_plan"}
	if !slices.Equal(run.log, wantLog) || run.store.input.Usage.ToolAttempts != 4 {
		t.Errorf("accounted %d attempts as %q, want %q", run.store.input.Usage.ToolAttempts, run.log, wantLog)
	}
	projection := result.Projection
	if result.Validation != "valid" || projection == nil || projection.Spending == nil {
		t.Fatalf("result = %+v", result)
	}
	if want := []string{"p1", "p3"}; !slices.Equal(result.PlaceIDs, want) || projection.ReleaseID != "release-1" {
		t.Errorf("places = %v of release %q, want the pin and a remaining place", result.PlaceIDs, projection.ReleaseID)
	}
	spending := projection.Spending
	wantParticipants := []AgentResultEstimate{
		{Ref: "traveler-1", EstimateVnd: 40000, Complete: true}, {Ref: "traveler-2", EstimateVnd: 40000, Complete: true}}
	if spending.TotalVnd != 80000 || !reflect.DeepEqual(spending.Participants, wantParticipants) {
		t.Errorf("spending = %d, %+v", spending.TotalVnd, spending.Participants)
	}
	if len(spending.Stops) != 2 || spending.Stops[0].StopIndex != 0 || len(spending.Stops[0].Costs) != 2 ||
		spending.Stops[0].Costs[0].TotalVnd == nil || *spending.Stops[0].Costs[0].TotalVnd != 40000 {
		t.Errorf("stop costs = %+v", spending.Stops)
	}
	// The outdoor place has no forecast at 20:00, which warns and stays valid.
	wantWarnings := []AgentResultWarning{{Code: "forecastUnavailable", StopIndex: at(1), Date: "2026-12-20"}}
	if !reflect.DeepEqual(projection.Warnings, wantWarnings) {
		t.Errorf("warnings = %+v, want %+v", projection.Warnings, wantWarnings)
	}
	if want := []string{"p1", "p3"}; !slices.Equal(outcome.data.CheckedPlaceIDs, want) {
		t.Errorf("checked places = %v, want the saved %v kept", outcome.data.CheckedPlaceIDs, want)
	}
}

// FEAT-006-T06.3-AC-02
func TestAgentGenerationReusesOnlyConfirmedMenus(t *testing.T) {
	run := newGenerationRun(AgentUsage{})
	run.store.input.Proposal.Menus = []agentMenu{
		{Place: "p1", Options: []agentMenuOption{{Item: "p1-t"}}},
		{Place: "p7", Options: []agentMenuOption{{Item: "p7-f"}}},
	}
	scope := checkScope()
	release, err := run.stage.Checks.Catalog.Places(t.Context(), scope.CheckedReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	input, err := run.stage.input(t.Context(), scope, run.store.input, release)
	if err != nil {
		t.Fatal(err)
	}
	if len(input.ToolResults) != 1 || input.ToolResults[0].Tool != "get_menu" ||
		!strings.Contains(string(input.ToolResults[0].Result), "p1-t") ||
		strings.Contains(string(input.ToolResults[0].Result), "p7-f") {
		t.Fatalf("confirmed menu evidence = %+v", input.ToolResults)
	}
}

func TestCompactAgentTravelResultPreservesDirectionAndUnknownMinutes(t *testing.T) {
	raw := json.RawMessage(`{"legs":[{"from":"p1","to":"p2","minutes":0},{"from":"p2","to":"p1","minutes":9},{"from":"p2","to":"p3","minutes":null}]}`)
	got, err := compactAgentTravelResult(raw)
	const want = `{"minutesByOrigin":{"p1":{"p2":0},"p2":{"p1":9,"p3":null}}}`
	if err != nil || string(got) != want {
		t.Fatalf("compact travel result = %s, %v, want %s", got, err, want)
	}
}

func TestAgentGenerationStagePromptsWithScopedInputsOnly(t *testing.T) {
	run := newGenerationRun(AgentUsage{},
		asks(call("m", "get_menu", `{"place":"p1"}`), call("t", "get_travel_time", `{"from":"p9","to":"p1"}`),
			call("w", "get_weather", `{"date":"2026-12-20"}`)),
		bothPlaces(t))

	completedResult(t, run.run(t))

	if len(run.model.requests) != 2 {
		t.Fatalf("model requests = %d, want 2", len(run.model.requests))
	}
	first, second := run.model.requests[0], run.model.requests[1]
	var input map[string]json.RawMessage
	if err := json.Unmarshal([]byte(first.Input), &input); err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{"budgetVnd", "candidates", "dayFrame", "days", "language", "perTravelerCapVnd", "pinnedPlaces", "removedPlaces",
		"startingPlace", "toolResults", "travelers"}
	if got := slices.Sorted(maps.Keys(input)); !slices.Equal(got, wantKeys) {
		t.Errorf("input fields = %q, want %q", got, wantKeys)
	}
	for field, want := range map[string]string{
		"budgetVnd": `500000`, "perTravelerCapVnd": fmt.Sprint(capForTest), "pinnedPlaces": `["p1"]`, "removedPlaces": `["p7"]`, "travelers": `["traveler-1","traveler-2"]`,
		"dayFrame": `[{"date":"2026-12-20","period":"morning","placeIds":["p1"]}]`,
	} {
		if got := string(input[field]); got != want {
			t.Errorf("%s = %s, want %s", field, got, want)
		}
	}
	var candidates []struct {
		Place, Description string
		Opening            []json.RawMessage
	}
	if err := json.Unmarshal(input["candidates"], &candidates); err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 || candidates[0].Place != "p1" || candidates[1].Place != "p3" || len(candidates[0].Opening) == 0 {
		t.Errorf("candidates = %+v, want the remaining p1 and p3 with their opening", candidates)
	}
	// The description asking for another budget arrives as data, and neither
	// the budget nor the tools change with it.
	if len(candidates) == 2 && candidates[1].Description != "" {
		t.Errorf("description = %q, want it omitted", candidates[1].Description)
	}
	if strings.Contains(first.Instructions, injected) || first.AdvertisesChecks || second.AdvertisesChecks {
		t.Errorf("checked text changed the instructions or tools: %+v", first)
	}
	// Account, session and promotional data stay outside the prompt.
	for _, private := range []string{"account-1", "session-1", "promot"} {
		if strings.Contains(first.Input, private) {
			t.Errorf("input holds %q: %s", private, first.Input)
		}
	}
	if len(second.Rounds) != 1 || len(second.Rounds[0].Replies) != 3 ||
		slices.ContainsFunc(second.Rounds[0].Replies, func(r AgentToolReply) bool { return r.Rejection != "" }) {
		t.Errorf("tool results = %+v, want three answered calls", second.Rounds)
	}
	var milestones []string
	for _, commit := range run.store.commits {
		milestones = append(milestones, commit.progress.Milestone)
	}
	if want := []string{"buildingSchedule", "checkingSchedule", "finished"}; !slices.Equal(milestones, want) {
		t.Errorf("milestones = %q, want %q", milestones, want)
	}
}

// The backend reads the routes and the forecast before the first model turn.
func TestAgentGenerationStageReadsTravelAndWeatherFirst(t *testing.T) {
	run := newGenerationRun(AgentUsage{}, bothPlaces(t))

	completedResult(t, run.run(t))

	if want := []string{"reserve", "settle backend:get_travel_time backend:get_weather", "reserve", "model"}; len(run.log) < 4 || !slices.Equal(run.log[:4], want) {
		t.Errorf("started with %q, want %q", run.log, want)
	}
	var input struct{ ToolResults []agentEarlierResult }
	if err := json.Unmarshal([]byte(run.model.requests[0].Input), &input); err != nil {
		t.Fatal(err)
	}
	if len(input.ToolResults) != 2 || input.ToolResults[0].Tool != "get_travel_time" || input.ToolResults[1].Tool != "get_weather" {
		t.Fatalf("tool results = %+v", input.ToolResults)
	}
	var travel struct{ MinutesByOrigin map[string]map[string]*int }
	if err := json.Unmarshal(input.ToolResults[0].Result, &travel); err != nil {
		t.Fatal(err)
	}
	for _, leg := range [][2]string{{"p9", "p1"}, {"p1", "p3"}, {"p3", "p1"}} {
		if _, ok := travel.MinutesByOrigin[leg[0]][leg[1]]; !ok {
			t.Errorf("no leg %v in %+v", leg, travel.MinutesByOrigin)
		}
	}
	for _, date := range []string{"2026-12-20", "2026-12-21"} {
		if !strings.Contains(string(input.ToolResults[1].Result), date) {
			t.Errorf("no forecast for %s", date)
		}
	}
}

// A draft with a reversed stop is repaired without spending a check on it.
func TestAgentGenerationStageRepairsAReversedStopBeforeTheChecks(t *testing.T) {
	reversed := answers(t, json.RawMessage(draftJSON(
		stopJSON("2026-12-20", "p1", "15:10", "15:00", `{"item":"p1-t"}`))))
	run := newGenerationRun(AgentUsage{}, reversed, bothPlaces(t))

	completedResult(t, run.run(t))

	checks := 0
	for _, entry := range run.log {
		if strings.Contains(entry, "compute_cost") || strings.Contains(entry, "validate_plan") {
			checks++
		}
	}
	if checks != 2 || run.store.input.Usage.RepairRounds != 1 {
		t.Errorf("%d checks and %d repairs, want 2 and 1", checks, run.store.input.Usage.RepairRounds)
	}
	if repair := run.model.requests[1].Input; !strings.Contains(repair, `"endNotAfterStart"`) ||
		!strings.Contains(repair, `"get_travel_time"`) || !strings.Contains(repair, `"get_weather"`) {
		t.Errorf("repair prompt lacks the reason or the evidence: %s", repair)
	}
}

// FEAT-006-T06.3-AC-03
func TestAgentGenerationStageCompletesOnTheLastTwoAttempts(t *testing.T) {
	run := newGenerationRun(AgentUsage{ToolAttempts: 10}, bothPlaces(t))

	result := completedResult(t, run.run(t))

	if result.Validation != "valid" || run.store.input.Usage.ToolAttempts != 12 {
		t.Errorf("%s result after %d attempts, want valid after 12", result.Validation, run.store.input.Usage.ToolAttempts)
	}
}

// FEAT-006-T06.3-AC-04
func TestAgentGenerationStageStaysInTheRemainingAllowance(t *testing.T) {
	menus := func(count int) scriptedTurn {
		calls := make([]AgentToolCall, count)
		for i := range calls {
			calls[i] = call(fmt.Sprint("m", i), "get_menu", `{"place":"p1"}`)
		}
		return asks(calls...)
	}
	// The two reads of the backend make it four before the first lookup.
	carried := AgentUsage{ToolAttempts: 2, Processing: 10 * time.Second}
	for name, tc := range map[string]struct {
		calls              int
		wantState          string
		wantAttempts, sent int
	}{
		"six lookups and both checks fill the eight": {6, "completed", 12, 2},
		"seven lookups would take a held check":      {7, "limited", 4, 1},
	} {
		t.Run(name, func(t *testing.T) {
			run := newGenerationRun(carried, menus(tc.calls), bothPlaces(t))

			outcome := run.run(t)

			if outcome.progress.State != tc.wantState || run.store.input.Usage.ToolAttempts != tc.wantAttempts {
				t.Errorf("outcome = %+v after %d attempts, want %s after %d",
					outcome.progress, run.store.input.Usage.ToolAttempts, tc.wantState, tc.wantAttempts)
			}
			if len(run.model.windows) != tc.sent {
				t.Fatalf("model attempts = %d, want %d", len(run.model.windows), tc.sent)
			}
			for _, window := range run.model.windows {
				if window > 80*time.Second || window < 70*time.Second {
					t.Errorf("an attempt had %v, want the 80s left of the run", window)
				}
			}
			for i, entry := range run.log {
				if entry == "model" && (i == 0 || run.log[i-1] != "reserve") {
					t.Errorf("an attempt was sent before it was reserved: %q", run.log)
				}
			}
		})
	}
}
