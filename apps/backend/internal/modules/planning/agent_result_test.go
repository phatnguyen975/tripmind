package planning

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

// projected is a checked draft with that many violations.
func projected(violations int) AgentResultProjection {
	projection := preview()
	projection.Spending = &AgentResultSpending{Participants: []AgentResultEstimate{{Ref: "traveler-1", EstimateVnd: 1000, Complete: true}},
		Stops: []AgentResultStopCost{}, TotalVnd: 1000}
	for range violations {
		projection.Violations = append(projection.Violations, AgentResultViolation{Code: "outsideDayWindow"})
	}
	return projection
}

// preview is a draft whose mandatory checks did not finish.
func preview() AgentResultProjection {
	return AgentResultProjection{ReleaseID: "release-1", Stops: []AgentCheckedStop{{Date: "2026-12-20", Place: "p001",
		StartMinute: 540, EndMinute: 600, Selections: []AgentDraftSelection{
			{Ref: "traveler-1", Options: []DraftOption{{OptionID: "o1", Quantity: 1}}},
		}}}}
}

// offered is the check order, state and violation count of the available result.
func offered(t *testing.T, data AgentStageData) (int, string, int) {
	t.Helper()
	if data.Result == nil || data.Result.Value.Projection == nil {
		t.Fatalf("no projected result is available: %+v", data.Result)
	}
	projection := data.Result.Value.Projection
	return projection.CheckOrder, data.Result.Value.Validation, len(projection.Violations)
}

func checkOrders(data AgentStageData) []int {
	var orders []int
	for _, result := range data.Results {
		orders = append(orders, result.Value.Projection.CheckOrder)
	}
	return orders
}

type keptResult struct {
	validation string
	projection AgentResultProjection
}

// FEAT-006-T06.2-AC-01
func TestKeepOffersTheLatestOfTheFewestViolations(t *testing.T) {
	var data AgentStageData
	for _, violations := range []int{1, 1, 3} {
		data.Keep(1, "invalid", projected(violations))
	}

	order, state, violations := offered(t, data)
	if order != 2 || state != "invalid" || violations != 1 {
		t.Errorf("offered = %d %s with %d violations, want the second draft with one", order, state, violations)
	}
	if got := checkOrders(data); !reflect.DeepEqual(got, []int{1, 2, 3}) {
		t.Errorf("kept orders = %v, want every checked draft", got)
	}
	if want := []string{"p001"}; !reflect.DeepEqual(data.Result.Value.PlaceIDs, want) {
		t.Errorf("places = %v, want %v", data.Result.Value.PlaceIDs, want)
	}
}

// FEAT-006-T06.2-AC-02
func TestKeepRanksValidThenCheckedThenPreview(t *testing.T) {
	valid, invalid, unchecked := keptResult{"valid", projected(0)}, keptResult{"invalid", projected(2)}, keptResult{"unchecked", preview()}
	for name, tc := range map[string]struct {
		kept      []keptResult
		wantOrder int
		wantState string
	}{
		"the latest valid draft over any invalid": {[]keptResult{valid, invalid, valid, invalid}, 3, "valid"},
		"a checked draft over a later preview":    {[]keptResult{unchecked, invalid, unchecked}, 2, "invalid"},
		"the latest preview without a draft":      {[]keptResult{unchecked, unchecked}, 2, "unchecked"},
	} {
		t.Run(name, func(t *testing.T) {
			var data AgentStageData
			if data.Result != nil {
				t.Fatalf("a result is offered before any was kept: %+v", data.Result)
			}
			for _, kept := range tc.kept {
				data.Keep(1, kept.validation, kept.projection)
			}
			order, state, _ := offered(t, data)
			if order != tc.wantOrder || state != tc.wantState {
				t.Errorf("offered = %d %s, want %d %s", order, state, tc.wantOrder, tc.wantState)
			}
			if state == "unchecked" && data.Result.Value.Projection.Spending != nil {
				t.Errorf("a preview has spending %+v", data.Result.Value.Projection.Spending)
			}
		})
	}
}

// FEAT-006-T06.2-AC-03
func TestKeepSeparatesSelectionRevisions(t *testing.T) {
	var data AgentStageData
	data.Keep(1, "valid", projected(0))
	data.Keep(2, "invalid", projected(3))

	order, state, violations := offered(t, data)
	if order != 1 || state != "invalid" || violations != 3 || *data.Result.SelectionRevision != 2 {
		t.Errorf("offered = %d %s with %d violations of %v, want the draft of revision 2", order, state, violations, data.Result.SelectionRevision)
	}
	if len(data.Results) != 1 || *data.Results[0].SelectionRevision != 2 {
		t.Errorf("kept = %+v, want only revision 2", data.Results)
	}
}

// FEAT-006-T06.2-AC-03: a copy for a stage shares no list with the saved
// data.
func TestForSelectionCopiesKeptResults(t *testing.T) {
	revision := int64(1)
	result := AgentAvailableResult[AgentStageResult]{SelectionRevision: &revision,
		Value: AgentStageResult{Validation: "invalid", PlaceIDs: []string{"p001"}}}
	projection := projected(1)
	projection.CheckOrder, result.Value.Projection = 1, &projection
	data := AgentStageData{Result: &result, Results: []AgentAvailableResult[AgentStageResult]{result}}
	before, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}

	copied := data.ForSelection(&revision)
	for _, result := range []AgentStageResult{copied.Result.Value, copied.Results[0].Value} {
		result.PlaceIDs[0] = "p002"
		result.Projection.Stops[0].Selections[0].Options[0].Quantity = 9
		result.Projection.Violations[0].Code = "changed"
		result.Projection.Spending.Participants[0].EstimateVnd = 9
	}

	if after, _ := json.Marshal(data); !bytes.Equal(before, after) {
		t.Errorf("the copy changed the saved data:\n%s\n%s", before, after)
	}
}

// reloaded is a checkpoint as the store reads it after a restart.
func reloaded(t *testing.T, claim AgentClaim, data AgentStageData) AgentStageData {
	t.Helper()
	encoded, err := json.Marshal(AgentStageCheckpoint{Version: 1, Stage: claim.Stage, StageRevision: claim.StageRevision, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	var checkpoint AgentStageCheckpoint
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&checkpoint); err != nil {
		t.Fatal(err)
	}
	resumed, err := checkpoint.Resume(claim)
	if err != nil {
		t.Fatal(err)
	}
	return resumed
}

func generationClaim(now time.Time) AgentClaim {
	revision := int64(1)
	return AgentClaim{RunID: "run", Stage: "generation", StageRevision: 2, SelectionRevision: &revision,
		ProfileVersion: "fixture", ExpiresAt: now.Add(time.Minute)}
}

func runStage(t *testing.T, store AgentStageStore, now time.Time, execute func(context.Context, AgentStage) (AgentStageOutput, error)) error {
	t.Helper()
	_, err := AgentStageRunner{Store: store, Now: func() time.Time { return now },
		ResolveProfile: func(_ context.Context, version string) (AgentExecutionProfile, error) {
			return AgentExecutionProfile{Version: version, Provider: "fake", Model: "fake",
				PromptRevision: "p1", ToolSchemaRevision: "t1"}, nil
		},
		Execute: execute,
	}.RunOne(t.Context(), 1, time.Minute)
	return err
}

// FEAT-006-T06.2-AC-01: the choice holds for a run that resumes before its
// limit.
func TestAgentStageRunnerOffersTheSameDraftAfterAResume(t *testing.T) {
	now := time.Now()
	store := &isolatedAgentStageStore{claim: generationClaim(now)}
	interrupted := errors.New("interrupted")

	err := runStage(t, store, now, func(ctx context.Context, stage AgentStage) (AgentStageOutput, error) {
		data := stage.Input.Checkpoint
		for _, violations := range []int{1, 1, 3} {
			data.Keep(1, "invalid", projected(violations))
			if err := stage.Save(ctx, data, AgentProgress{Milestone: "checkingSchedule"}); err != nil {
				return AgentStageOutput{}, err
			}
		}
		return AgentStageOutput{}, interrupted
	})
	if !errors.Is(err, interrupted) || store.result == nil {
		t.Fatalf("first run = %v, saved %+v", err, store.result)
	}
	store.input.Checkpoint = reloaded(t, store.claim, *store.result)

	if err := runStage(t, store, now, func(context.Context, AgentStage) (AgentStageOutput, error) {
		return AgentStageOutput{}, AgentRepairLimitReached
	}); err != nil {
		t.Fatal(err)
	}
	order, _, violations := offered(t, *store.result)
	if order != 2 || violations != 1 || len(store.result.Results) != 3 || store.progress.State != "limited" {
		t.Errorf("offered = %d with %d violations of %d kept, %s", order, violations, len(store.result.Results), store.progress.State)
	}
}

// FEAT-006-T06.2-AC-01, AC-02: data that a stage hands back without the saved
// results, or with a worse one, loses neither.
func TestAgentStageRunnerKeepsSavedResults(t *testing.T) {
	now := time.Now()
	revision := int64(1)
	draft := func(order, violations int) AgentAvailableResult[AgentStageResult] {
		projection := projected(violations)
		projection.CheckOrder = order
		return AgentAvailableResult[AgentStageResult]{SelectionRevision: &revision,
			Value: AgentStageResult{Validation: "invalid", PlaceIDs: []string{"p001"}, Projection: &projection}}
	}
	first, worse := draft(1, 1), draft(2, 3)
	saved := AgentStageData{Result: &first, Results: []AgentAvailableResult[AgentStageResult]{first}}
	for name, tc := range map[string]struct {
		saves    []AgentStageData
		returned *AgentStageData
		want     []int
	}{
		"a checkpoint without results": {[]AgentStageData{{CheckedPlaceIDs: []string{"p001"}}}, nil, []int{1}},
		"an outcome with a worse result": {nil,
			&AgentStageData{Result: &worse, Results: []AgentAvailableResult[AgentStageResult]{worse}}, []int{1, 2}},
	} {
		t.Run(name, func(t *testing.T) {
			store := &isolatedAgentStageStore{claim: generationClaim(now), input: AgentStageInput{Checkpoint: saved}}
			if err := runStage(t, store, now, func(ctx context.Context, stage AgentStage) (AgentStageOutput, error) {
				for _, data := range tc.saves {
					if err := stage.Save(ctx, data, AgentProgress{Milestone: "checkingSchedule"}); err != nil {
						return AgentStageOutput{}, err
					}
				}
				return AgentStageOutput{Data: tc.returned}, AgentToolLimitReached
			}); err != nil {
				t.Fatal(err)
			}
			order, _, violations := offered(t, *store.result)
			if order != 1 || violations != 1 || !reflect.DeepEqual(checkOrders(*store.result), tc.want) {
				t.Errorf("offered = %d with %d violations, kept %v, want the first of %v", order, violations, checkOrders(*store.result), tc.want)
			}
		})
	}
}

// FEAT-006-T06.2-AC-04: an earlier checkpoint holds only a state and places,
// and new results are kept over it.
func TestAgentCheckpointResumesAnEarlierResult(t *testing.T) {
	claim := generationClaim(time.Now())
	for state, wantNew := range map[string]bool{"valid": false, "invalid": true, "unchecked": true} {
		t.Run(state, func(t *testing.T) {
			stored := `{"v":1,"stage":"generation","stageRevision":2,"data":{"checkedPlaceIds":["p001"],` +
				`"result":{"selectionRevision":1,"value":{"validation":"` + state + `","placeIds":["p001"]}}}}`
			var checkpoint AgentStageCheckpoint
			if err := json.Unmarshal([]byte(stored), &checkpoint); err != nil {
				t.Fatal(err)
			}
			data, err := checkpoint.Resume(claim)
			if err != nil || data.Result == nil || data.Result.Value.Validation != state {
				t.Fatalf("resume = %+v, %v", data.Result, err)
			}

			data.Keep(1, "invalid", projected(1))

			if len(data.Results) != 1 || (data.Result.Value.Projection != nil) != wantNew {
				t.Errorf("kept %d, offered %+v, want the new draft offered: %t", len(data.Results), data.Result.Value, wantNew)
			}
		})
	}
}

// FEAT-006-T06.2-AC-04
func TestAgentCheckpointRefusesContradictingResults(t *testing.T) {
	claim := generationClaim(time.Now())
	ordered := func(order int, projection AgentResultProjection) *AgentResultProjection {
		projection.CheckOrder = order
		return &projection
	}
	result := func(state string, projection *AgentResultProjection) AgentAvailableResult[AgentStageResult] {
		return AgentAvailableResult[AgentStageResult]{SelectionRevision: claim.SelectionRevision,
			Value: AgentStageResult{Validation: state, PlaceIDs: []string{"p001"}, Projection: projection}}
	}
	only := func(r AgentAvailableResult[AgentStageResult]) AgentStageData { return AgentStageData{Result: &r} }
	withoutSpending := func(violations int) AgentResultProjection {
		projection := projected(violations)
		projection.Spending = nil
		return projection
	}
	withoutRelease := projected(0)
	withoutRelease.ReleaseID = ""
	for name, data := range map[string]AgentStageData{
		"valid with violations":      only(result("valid", ordered(1, projected(1)))),
		"valid without spending":     only(result("valid", ordered(1, withoutSpending(0)))),
		"invalid without violations": only(result("invalid", ordered(1, projected(0)))),
		"invalid without spending":   only(result("invalid", ordered(1, withoutSpending(1)))),
		"unchecked with spending":    only(result("unchecked", ordered(1, projected(0)))),
		"no check order":             only(result("valid", ordered(0, projected(0)))),
		"no release":                 only(result("valid", ordered(1, withoutRelease))),
		"a kept result that contradicts itself": {Results: []AgentAvailableResult[AgentStageResult]{
			result("valid", ordered(1, projected(1)))}},
		"a kept result without a projection": {Results: []AgentAvailableResult[AgentStageResult]{result("valid", nil)}},
		"a repeated check order": {Results: []AgentAvailableResult[AgentStageResult]{
			result("valid", ordered(1, projected(0))), result("valid", ordered(1, projected(0)))}},
	} {
		t.Run(name, func(t *testing.T) {
			checkpoint := AgentStageCheckpoint{Version: 1, Stage: claim.Stage, StageRevision: claim.StageRevision, Data: data}
			if _, err := checkpoint.Resume(claim); !errors.Is(err, ErrAgentCheckpointInvalid) {
				t.Errorf("resume = %v, want an invalid checkpoint", err)
			}
		})
	}
}
