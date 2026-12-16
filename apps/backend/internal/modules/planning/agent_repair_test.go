package planning

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func drafted(t *testing.T, stops ...string) scriptedTurn {
	t.Helper()
	return answers(t, json.RawMessage(draftJSON(stops...)))
}

func pinStop(items string) string { return stopJSON("2026-12-20", "p1", "09:00", "10:00", items) }

func cafeStop(start, end, items string) string {
	return stopJSON("2026-12-20", "p3", start, end, items)
}

const (
	bothAtPin  = `{"item":"p1-t"}`
	oneAtPin   = `{"item":"p1-t","for":["traveler-1"]}`
	bothAtCafe = `{"item":"p3-f"}`
)

// rainy visits the outdoor place in heavy rain: one violation.
func rainy(t *testing.T) scriptedTurn {
	t.Helper()
	return drafted(t, pinStop(bothAtPin), cafeStop("18:00", "19:00", bothAtCafe))
}

// closed visits the cafe before it opens: one violation.
func closed(t *testing.T) scriptedTurn {
	t.Helper()
	return drafted(t, pinStop(bothAtPin), cafeStop("12:00", "13:00", bothAtCafe))
}

// triple adds to the rain a traveler without a selection at the pin, whose
// visit charge is then unresolved too: three violations.
func triple(t *testing.T) scriptedTurn {
	t.Helper()
	return drafted(t, pinStop(oneAtPin), cafeStop("18:00", "19:00", bothAtCafe))
}

type repairPrompt struct {
	PinnedPlaces  []string `json:"pinnedPlaces"`
	RemovedPlaces []string `json:"removedPlaces"`
	Repair        *struct {
		OutputErrors []AgentSchemaViolation `json:"outputErrors"`
		DraftErrors  []AgentDraftProblem    `json:"draftErrors"`
		Draft        json.RawMessage        `json:"draft"`
		Violations   []AgentResultViolation `json:"violations"`
	} `json:"repair"`
	ToolResults []struct {
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
		Result    json.RawMessage `json:"result"`
	} `json:"toolResults"`
}

// repairAsked decodes a request that must be a fresh repair prompt.
func repairAsked(t *testing.T, request AgentModelRequest) repairPrompt {
	t.Helper()
	var prompt repairPrompt
	if err := json.Unmarshal([]byte(request.Input), &prompt); err != nil {
		t.Fatal(err)
	}
	if prompt.Repair == nil || len(request.Rounds) != 0 {
		t.Fatalf("request is no fresh repair prompt: %d rounds, %s", len(request.Rounds), request.Input)
	}
	if !slices.Equal(prompt.PinnedPlaces, []string{"p1"}) || !slices.Equal(prompt.RemovedPlaces, []string{"p7"}) {
		t.Errorf("the repair lost the selection: %s", request.Input)
	}
	return prompt
}

func milestones(commits []recordedCommit) []string {
	var seen []string
	for _, commit := range commits {
		seen = append(seen, commit.progress.Milestone)
	}
	return seen
}

// FEAT-006-T06.4-AC-01
func TestAgentGenerationStageRepairsARejectedOutput(t *testing.T) {
	for name, tc := range map[string]struct {
		first scriptedTurn
		want  []AgentSchemaViolation
	}{
		"a malformed stop time": {
			drafted(t, stopJSON("2026-12-20", "p1", "9:00", "10:00", bothAtPin)),
			[]AgentSchemaViolation{{Path: "/stops/0/start", Rule: "pattern"}}},
		"a response without a draft": {
			scriptedTurn{turn: AgentModelTurn{InvalidOutput: true}}, []AgentSchemaViolation{{Rule: "json"}}},
	} {
		t.Run(name, func(t *testing.T) {
			run := newGenerationRun(AgentUsage{}, tc.first, bothPlaces(t))

			result := completedResult(t, run.run(t))

			wantLog := []string{"reserve", "settle backend:get_travel_time backend:get_weather",
				"reserve", "model", "settle", "reserve repair", "settle", "reserve", "model", "settle",
				"reserve", "settle backend:compute_cost", "reserve", "settle backend:validate_plan"}
			if !slices.Equal(run.log, wantLog) || run.store.input.Usage.RepairRounds != 1 {
				t.Errorf("%d rounds as %q, want %q", run.store.input.Usage.RepairRounds, run.log, wantLog)
			}
			if result.Validation != "valid" || !slices.Equal(result.PlaceIDs, []string{"p1", "p3"}) {
				t.Errorf("result = %+v, want the pin without the removal", result)
			}
			if got := repairAsked(t, run.model.requests[1]).Repair.OutputErrors; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("output errors = %+v, want %+v", got, tc.want)
			}
			want := []string{"buildingSchedule", "repairingDraft", "checkingSchedule", "finished"}
			if got := milestones(run.store.commits); !slices.Equal(got, want) {
				t.Errorf("milestones = %q, want %q", got, want)
			}
		})
	}
}

// FEAT-006-T06.4-AC-01: the backend checks decide, and a repair works from the
// checked draft, its violations and the facts already read.
func TestAgentGenerationStageRepairsACheckedInvalidDraft(t *testing.T) {
	run := newGenerationRun(AgentUsage{},
		asks(call("m", "get_menu", `{"place":"p1"}`)), rainy(t), bothPlaces(t))

	outcome := run.run(t)

	if result := completedResult(t, outcome); result.Validation != "valid" || len(outcome.data.Results) != 2 {
		t.Fatalf("result = %+v of %d kept, want the second draft", result, len(outcome.data.Results))
	}
	prompt := repairAsked(t, run.model.requests[2])
	if len(prompt.Repair.Violations) != 1 || prompt.Repair.Violations[0].Code != "rain" {
		t.Errorf("violations = %+v, want the rain", prompt.Repair.Violations)
	}
	// The draft to correct reads back as the one that was checked.
	restated, err := CheckAgentDraft(prompt.Repair.Draft, AgentDraftEvidence{Selection: *run.store.input.Selection,
		ParticipantRefs: run.store.input.ParticipantRefs, Release: evidencePlaces()})
	if first := outcome.data.Results[0].Value.Projection.Stops; err != nil || !reflect.DeepEqual(restated.Stops, first) {
		t.Errorf("repair draft = %s, %v; want the stops %+v", prompt.Repair.Draft, err, first)
	}
	var read []string
	for _, result := range prompt.ToolResults {
		read = append(read, result.Tool)
	}
	if !slices.Equal(read, []string{"get_travel_time", "get_weather", "get_menu"}) ||
		!strings.Contains(string(prompt.ToolResults[2].Result), "p1-t") {
		t.Errorf("tool results = %+v, want the facts already read", prompt.ToolResults)
	}
	// Each check is saved before the next round starts.
	invalid := slices.IndexFunc(run.store.commits, func(c recordedCommit) bool {
		return c.data.Result != nil && c.data.Result.Value.Validation == "invalid"
	})
	repairing := slices.IndexFunc(run.store.commits, func(c recordedCommit) bool { return c.progress.Milestone == "repairingDraft" })
	if invalid < 0 || repairing < 0 || invalid >= repairing {
		t.Errorf("milestones = %q, want the invalid draft saved before its repair", milestones(run.store.commits))
	}
}

// FEAT-006-T06.4-AC-02
func TestAgentGenerationStageNeverKeepsARejectedDraft(t *testing.T) {
	run := newGenerationRun(AgentUsage{},
		drafted(t, cafeStop("20:00", "21:00", `{"item":"INJECTED","for":["INJECTED"]}`)),
		drafted(t, pinStop(bothAtPin), stopJSON("2026-12-21", "p7", "09:00", "10:00", `{"item":"INJECTED"}`)),
		drafted(t, pinStop(`{"item":"INJECTED"}`), stopJSON("2026-12-21", "p2", "09:00", "10:00", bothAtCafe)))

	outcome := run.run(t)

	if outcome.progress.State != "limited" || outcome.progress.Outcome != "repairLimit" {
		t.Fatalf("outcome = %+v, want the repair limit", outcome.progress)
	}
	if outcome.data.Result != nil || len(outcome.data.Results) != 0 {
		t.Errorf("a rejected draft became a result: %+v", outcome.data)
	}
	if slices.ContainsFunc(run.log, func(e string) bool {
		return strings.Contains(e, "compute_cost") || strings.Contains(e, "validate_plan")
	}) {
		t.Errorf("a rejected draft was checked: %q", run.log)
	}
	for i, want := range [][]AgentDraftReason{
		{AgentDraftUncheckedOption, AgentDraftUnknownParticipant, AgentDraftMissingPinnedPlace},
		{AgentDraftRemovedPlace},
	} {
		var got []AgentDraftReason
		for _, problem := range repairAsked(t, run.model.requests[i+1]).Repair.DraftErrors {
			got = append(got, problem.Reason)
		}
		if !slices.Equal(got, want) {
			t.Errorf("repair %d errors = %q, want %q", i+1, got, want)
		}
	}
	for _, request := range run.model.requests {
		if strings.Contains(request.Input, "INJECTED") {
			t.Errorf("a prompt quotes rejected model text: %s", request.Input)
		}
	}
}

// FEAT-006-T06.4-AC-02: repairs that answer with no stops never replace a
// draft with violations, so what is offered can still be adopted.
func TestAgentGenerationStageOffersTheDraftOverEmptyRepairs(t *testing.T) {
	run := newGenerationRun(AgentUsage{}, triple(t), drafted(t), drafted(t))
	run.store.input.Selection.PinnedPlaceIDs = nil

	outcome := run.run(t)

	if outcome.progress.State != "limited" || outcome.progress.Outcome != "repairLimit" || len(outcome.data.Results) != 1 {
		t.Fatalf("outcome = %+v with %d results, want the repair limit and only the drafted one",
			outcome.progress, len(outcome.data.Results))
	}
	if stops := outcome.data.Result.Value.Projection.Stops; len(stops) != 2 {
		t.Errorf("offered %d stops, want the 2 drafted", len(stops))
	}
	revision, data := int64(1), *outcome.data
	data.Published = &AgentResultPublication{SelectionRevision: revision, ResultRevision: 9}
	if _, _, err := data.Adopt(&revision, true, 9); err != nil {
		t.Errorf("the offered result cannot be adopted: %v", err)
	}
}

// FEAT-006-T06.4-AC-03
func TestAgentGenerationStageHoldsTheChecksBeforeOptionalCalls(t *testing.T) {
	menu := call("a", "get_menu", `{"place":"p1"}`)
	other := call("b", "get_menu", `{"place":"p3"}`)
	run := newGenerationRun(AgentUsage{ToolAttempts: 5}, rainy(t), asks(menu, other), bothPlaces(t))

	outcome := run.run(t)

	if outcome.progress.State != "limited" || outcome.progress.Outcome != "toolLimit" {
		t.Fatalf("outcome = %+v, want the tool limit", outcome.progress)
	}
	if run.store.input.Usage.ToolAttempts != 9 || !slices.Equal(run.log[len(run.log)-2:], []string{"model", "settle"}) {
		t.Errorf("%d attempts as %q, want nothing dispatched after the request", run.store.input.Usage.ToolAttempts, run.log)
	}
	if order, state, violations := offered(t, *outcome.data); order != 1 || state != "invalid" || violations != 1 {
		t.Errorf("offered = %d %s with %d violations, want the checked draft", order, state, violations)
	}
}

// FEAT-006-T06.4-AC-04
func TestAgentGenerationStageStopsAtEachLimit(t *testing.T) {
	quota := fails(&AgentModelError{Failure: AgentProviderQuotaExhausted})
	spendCap := fails(&AgentModelError{Failure: AgentProviderSpendCapReached})
	for name, tc := range map[string]struct {
		used            int
		script          []scriptedTurn
		spendAfter      string
		outcome, state  string
		order, requests int
		violations      []int
	}{
		"twelve counted calls": {6, []scriptedTurn{closed(t), triple(t)}, "", "toolLimit", "invalid", 1, 2, []int{1, 3}},
		"ninety active seconds": {0, []scriptedTurn{bothPlaces(t)}, "settle backend:compute_cost",
			"processingLimit", "unchecked", 1, 1, []int{0}},
		"both repair rounds":  {0, []scriptedTurn{rainy(t), closed(t), rainy(t)}, "", "repairLimit", "invalid", 3, 3, []int{1, 1, 1}},
		"one, one and three":  {0, []scriptedTurn{rainy(t), closed(t), triple(t)}, "", "repairLimit", "invalid", 2, 3, []int{1, 1, 3}},
		"an exhausted quota":  {0, []scriptedTurn{rainy(t), quota}, "", "providerLimit", "invalid", 1, 2, []int{1}},
		"a reached spend cap": {0, []scriptedTurn{rainy(t), spendCap}, "", "providerLimit", "invalid", 1, 2, []int{1}},
	} {
		t.Run(name, func(t *testing.T) {
			// A further draft is on offer, so a further dispatch would show.
			run := newGenerationRun(AgentUsage{ToolAttempts: tc.used}, append(tc.script, bothPlaces(t))...)
			run.store.settled = func(entry string) {
				if entry == tc.spendAfter {
					run.store.input.Usage.Processing = AgentProcessingLimit
				}
			}

			outcome := run.run(t)

			if outcome.progress.State != "limited" || outcome.progress.Outcome != tc.outcome {
				t.Fatalf("outcome = %+v, want limited %s", outcome.progress, tc.outcome)
			}
			var violations []int
			for _, result := range outcome.data.Results {
				violations = append(violations, len(result.Value.Projection.Violations))
			}
			if !slices.Equal(violations, tc.violations) {
				t.Errorf("checked drafts have %v violations, want %v", violations, tc.violations)
			}
			order, state, _ := offered(t, *outcome.data)
			if order != tc.order || state != tc.state {
				t.Errorf("offered = %d %s, want %d %s", order, state, tc.order, tc.state)
			}
			if state == "unchecked" && outcome.data.Result.Value.Projection.Spending != nil {
				t.Errorf("a preview has spending: %+v", outcome.data.Result.Value.Projection)
			}
			if len(run.model.requests) != tc.requests {
				t.Errorf("model requests = %d, want %d", len(run.model.requests), tc.requests)
			}
		})
	}
}

// FEAT-006-T06.4-AC-04: the wait is judged against the time the whole stage has
// used, not only the current round.
func TestAgentGenerationStageRetriesThrottlingWithinTheRemainingTime(t *testing.T) {
	throttled := func(wait time.Duration) scriptedTurn {
		return fails(&AgentModelError{Failure: AgentProviderThrottled, RetryAfter: wait})
	}
	for name, tc := range map[string]struct {
		wait, firstDraftTook time.Duration
		state, outcome       string
		waits                []time.Duration
	}{
		"a wait that fits":      {5 * time.Second, 0, "completed", "", []time.Duration{5 * time.Second}},
		"a wait past the limit": {40 * time.Second, 60 * time.Second, "limited", "processingLimit", nil},
	} {
		t.Run(name, func(t *testing.T) {
			run := newGenerationRun(AgentUsage{}, rainy(t), throttled(tc.wait), bothPlaces(t))
			now := proposalStageNow
			run.stage.Now = func() time.Time { return now }
			run.store.now = run.stage.Now
			run.store.settled = func(entry string) {
				if entry == "settle backend:validate_plan" && len(run.model.requests) == 1 {
					now = now.Add(tc.firstDraftTook)
				}
			}
			var waits []time.Duration
			run.stage.Pause = func(_ context.Context, wait time.Duration) error {
				waits = append(waits, wait)
				return nil
			}

			outcome := run.run(t)

			if outcome.progress.State != tc.state || outcome.progress.Outcome != tc.outcome || !slices.Equal(waits, tc.waits) {
				t.Errorf("outcome = %+v after waiting %v, want %s %s after %v",
					outcome.progress, waits, tc.state, tc.outcome, tc.waits)
			}
		})
	}
}

// FEAT-006-T06.4: a reclaimed claim goes on from the latest check, as a repair
// that is counted.
func TestAgentGenerationStageResumesFromTheLatestCheck(t *testing.T) {
	interrupted := func(t *testing.T, script ...scriptedTurn) AgentStageData {
		t.Helper()
		// The script ends early, which stops the first claim without an outcome.
		run := newGenerationRun(AgentUsage{}, script...)
		_, err := AgentStageRunner{Store: run.store, Now: run.stage.Now, Execute: run.stage.Execute,
			ResolveProfile: func(_ context.Context, version string) (AgentExecutionProfile, error) {
				return AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
					PromptRevision: AgentGenerationPromptRevision, ToolSchemaRevision: "tools"}, nil
			},
		}.RunOne(t.Context(), 1, time.Minute)
		if err == nil || len(run.store.commits) == 0 {
			t.Fatalf("first claim = %v with %d commits, want it interrupted", err, len(run.store.commits))
		}
		claim, _, _ := run.store.Claim(t.Context(), 1, time.Minute)
		return reloaded(t, claim, *run.store.commits[len(run.store.commits)-1].data)
	}
	for name, tc := range map[string]struct {
		first scriptedTurn
		check func(*testing.T, repairPrompt)
		kept  int
	}{
		"a checked invalid draft": {rainy(t), func(t *testing.T, p repairPrompt) {
			if len(p.Repair.Violations) != 1 || len(p.Repair.Draft) == 0 {
				t.Errorf("repair = %+v, want the draft and its violation", p.Repair)
			}
		}, 2},
		"a rejected output": {drafted(t, cafeStop("20:00", "21:00", bothAtCafe)), func(t *testing.T, p repairPrompt) {
			if len(p.Repair.DraftErrors) != 1 || p.Repair.DraftErrors[0].Reason != AgentDraftMissingPinnedPlace {
				t.Errorf("repair = %+v, want the missing pin", p.Repair)
			}
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			run := newGenerationRun(AgentUsage{RepairRounds: 1}, bothPlaces(t))
			run.store.input.Checkpoint = interrupted(t, tc.first)

			outcome := run.run(t)

			completedResult(t, outcome)
			if run.log[0] != "reserve repair" || run.store.input.Usage.RepairRounds != 2 || len(outcome.data.Results) != tc.kept {
				t.Errorf("%d rounds, %d kept, %q; want the second repair first", run.store.input.Usage.RepairRounds,
					len(outcome.data.Results), run.log)
			}
			tc.check(t, repairAsked(t, run.model.requests[0]))
		})
	}

	t.Run("a checked valid draft", func(t *testing.T) {
		run := newGenerationRun(AgentUsage{}, bothPlaces(t))
		first := run.run(t)
		resumed := newGenerationRun(AgentUsage{ToolAttempts: 2})
		claim, _, _ := resumed.store.Claim(t.Context(), 1, time.Minute)
		resumed.store.input.Checkpoint = reloaded(t, claim, *first.data)

		outcome := resumed.run(t)

		completedResult(t, outcome)
		if len(resumed.model.requests) != 0 || len(resumed.log) != 0 {
			t.Errorf("a checked draft was drafted again: %q", resumed.log)
		}
	})
}

// FEAT-006-T06.4: the errors of a rejected output belong to its selection.
func TestAgentCheckpointScopesRejectedOutput(t *testing.T) {
	claim := generationClaim(proposalStageNow)
	refused := func(errors ...AgentDraftProblem) AgentStageCheckpoint {
		return AgentStageCheckpoint{Version: 1, Stage: claim.Stage, StageRevision: claim.StageRevision,
			Data: AgentStageData{Rejected: &AgentRejectedOutput{SelectionRevision: 1, DraftErrors: errors}}}
	}
	kept := refused(AgentDraftProblem{Reason: AgentDraftUnproposedPlace})

	revised := int64(2)
	later := claim
	later.StageRevision, later.SelectionRevision = 3, &revised
	if data, err := kept.Resume(later); err != nil || data.Rejected != nil {
		t.Errorf("a revised selection resumed %+v, %v", data.Rejected, err)
	}
	if data, err := kept.Resume(claim); err != nil || data.Rejected == nil {
		t.Errorf("the same selection resumed %+v, %v", data.Rejected, err)
	}
	empty := refused()
	if _, err := empty.Resume(claim); !errors.Is(err, ErrAgentCheckpointInvalid) {
		t.Errorf("a rejection without errors resumed: %v", err)
	}
}
