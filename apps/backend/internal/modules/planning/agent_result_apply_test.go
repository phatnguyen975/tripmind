package planning_test

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// FEAT-006-T06.5-AC-01: a checked result becomes a draft with its stops and
// quantities, dates in order, travelers by account and its provenance.
func TestAgentResultDraft(t *testing.T) {
	stop := func(date, place string, start int, selections ...planning.AgentDraftSelection) planning.AgentCheckedStop {
		return planning.AgentCheckedStop{Date: date, Place: place, StartMinute: start, EndMinute: start + 60, Selections: selections}
	}
	chosen := func(ref, option string, quantity int64) planning.AgentDraftSelection {
		return planning.AgentDraftSelection{Ref: ref, Options: []planning.DraftOption{{OptionID: option, Quantity: quantity}}}
	}
	stops := []planning.AgentCheckedStop{
		stop("2026-12-13", "p003", 600, chosen("traveler-1", "p003-m1", 1)),
		stop("2026-12-12", "p002", 900, chosen("traveler-1", "p002-m1", 2), chosen("traveler-2", "p002-m2", 3)),
		stop("2026-12-12", "p001", 540),
	}
	provenance := planning.DraftProvenance{RunID: "run-1", SelectionRevision: 2, ResultRevision: 9}
	next := 0
	newStopID := func() string { next++; return "stop-" + strconv.Itoa(next) }

	got, err := planning.AgentResultDraft(stops, map[string]string{"traveler-1": "account-a", "traveler-2": "account-b"}, provenance, newStopID)
	if err != nil {
		t.Fatal(err)
	}
	selection := func(account, option string, quantity int64) planning.DraftSelection {
		return planning.DraftSelection{ParticipantID: account, Options: []planning.DraftOption{{OptionID: option, Quantity: quantity}}}
	}
	draftStop := func(id, place string, start int, selections ...planning.DraftSelection) planning.DraftStop {
		return planning.DraftStop{StopID: id, PlaceID: place, StartMinute: start, EndMinute: start + 60,
			Selections: append([]planning.DraftSelection{}, selections...)}
	}
	want := planning.DraftDocument{V: 2, Provenance: &provenance, Itinerary: []planning.DraftDate{
		{Date: "2026-12-12", Stops: []planning.DraftStop{
			draftStop("stop-1", "p002", 900, selection("account-a", "p002-m1", 2), selection("account-b", "p002-m2", 3)),
			draftStop("stop-2", "p001", 540),
		}},
		{Date: "2026-12-13", Stops: []planning.DraftStop{draftStop("stop-3", "p003", 600, selection("account-a", "p003-m1", 1))}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("draft = %+v\nwant %+v", got, want)
	}

	if _, err := planning.AgentResultDraft(stops, map[string]string{"traveler-1": "account-a"}, provenance, newStopID); err == nil {
		t.Error("a traveler outside the run got a draft")
	}
	if _, err := planning.AgentResultDraft(nil, nil, provenance, newStopID); err == nil {
		t.Error("a result without stops got a draft")
	}
}

// FEAT-006-T06.5-AC-01 and AC-04: the target and the publication belong to one
// selection revision, and a checkpoint that contradicts them is refused.
func TestAgentCheckpointScopesDraftTargetAndPublication(t *testing.T) {
	first, second, applied := int64(1), int64(2), int64(4)
	data := planning.AgentStageData{
		DraftTarget: &planning.AgentDraftTarget{SelectionRevision: 1, DraftRevision: 3},
		Result: &planning.AgentAvailableResult[planning.AgentStageResult]{SelectionRevision: &first,
			Value: planning.AgentStageResult{Validation: "valid", PlaceIDs: []string{"p001"}}},
		Published: &planning.AgentResultPublication{SelectionRevision: 1, ResultRevision: 7, AppliedDraftRevision: &applied},
	}
	if err := data.Validate(); err != nil {
		t.Fatal(err)
	}
	same := data.ForSelection(&first)
	if !reflect.DeepEqual(same.DraftTarget, data.DraftTarget) || !reflect.DeepEqual(same.Published, data.Published) {
		t.Errorf("own revision = %+v, %+v", same.DraftTarget, same.Published)
	}
	same.DraftTarget.DraftRevision, *same.Published.AppliedDraftRevision = 9, 9
	if data.DraftTarget.DraftRevision != 3 || applied != 4 {
		t.Error("the scoped copy shares state with its source")
	}
	for _, revision := range []*int64{&second, nil} {
		if other := data.ForSelection(revision); other.DraftTarget != nil || other.Published != nil {
			t.Errorf("another revision kept %+v, %+v", other.DraftTarget, other.Published)
		}
	}
	zero := int64(0)
	for name, broken := range map[string]planning.AgentStageData{
		"target revision":  {DraftTarget: &planning.AgentDraftTarget{SelectionRevision: 1}},
		"target selection": {DraftTarget: &planning.AgentDraftTarget{DraftRevision: 3}},
		"no result":        {Published: &planning.AgentResultPublication{SelectionRevision: 1, ResultRevision: 7}},
		"result revision":  {Result: data.Result, Published: &planning.AgentResultPublication{SelectionRevision: 1}},
		"other selection":  {Result: data.Result, Published: &planning.AgentResultPublication{SelectionRevision: 2, ResultRevision: 7}},
		"applied revision": {Result: data.Result, Published: &planning.AgentResultPublication{SelectionRevision: 1, ResultRevision: 7, AppliedDraftRevision: &zero}},
	} {
		if broken.Validate() == nil {
			t.Errorf("%s: a contradicting checkpoint was accepted", name)
		}
	}
}

// FEAT-006-T06.5-AC-01 and AC-02, T06.6-AC-03: what a stage outcome keeps,
// publishes and writes as the draft is decided without a database.
func TestPublishAgentStage(t *testing.T) {
	selection := int64(1)
	claim := planning.AgentClaim{RunID: proposalRunID, Stage: "generation", SelectionRevision: &selection}
	target := &planning.AgentDraftTarget{SelectionRevision: 1, DraftRevision: 3}
	checked := func(validation string) planning.AgentStageData {
		data := offeredData()
		data.Result.Value.Validation, data.Published = validation, nil
		return data
	}
	publish := func(t *testing.T, stored planning.AgentStageData, data *planning.AgentStageData, state string) (*planning.AgentStageData, *planning.AgentDraftWrite) {
		t.Helper()
		next, write, err := planning.PublishAgentStage(claim, stored, data, state, 9, proposalSnapshot(t))
		if err != nil {
			t.Fatal(err)
		}
		return next, write
	}
	published := &planning.AgentResultPublication{SelectionRevision: 1, ResultRevision: 9}

	for name, tc := range map[string]struct {
		validation, state string
		target            *planning.AgentDraftTarget
		writes            bool
	}{
		"a valid completed result":        {"valid", "completed", target, true},
		"a result with violations":        {"invalid", "completed", target, false},
		"a valid result of a limited run": {"valid", "limited", target, false},
		"a valid result of a failed run":  {"valid", "failed", target, false},
		"a valid result without a target": {"valid", "completed", nil, false},
	} {
		data := checked(tc.validation)
		next, write := publish(t, planning.AgentStageData{DraftTarget: tc.target}, &data, tc.state)
		if next == nil || !reflect.DeepEqual(next.Published, published) || !reflect.DeepEqual(next.DraftTarget, tc.target) {
			t.Errorf("%s: kept %+v", name, next)
			continue
		}
		if (write != nil) != tc.writes {
			t.Errorf("%s: write = %+v", name, write)
			continue
		}
		if write == nil {
			continue
		}
		provenance := planning.DraftProvenance{RunID: proposalRunID, SelectionRevision: 1, ResultRevision: 9}
		if write.ExpectedRevision != 3 || !reflect.DeepEqual(write.Draft.Provenance, &provenance) || len(write.Draft.Itinerary) != 2 {
			t.Errorf("%s: write = %+v", name, write)
		}
	}

	// Work in progress keeps its data and the stored target, and offers nothing.
	saving := offeredData()
	next, write := publish(t, planning.AgentStageData{DraftTarget: target}, &saving, "running")
	if next == nil || next.Published != nil || !reflect.DeepEqual(next.DraftTarget, target) || write != nil {
		t.Errorf("a save while working kept %+v, write %+v", next, write)
	}

	// An end without new data publishes what was saved.
	saved := checked("invalid")
	if next, _ := publish(t, saved, nil, "limited"); next == nil || !reflect.DeepEqual(next.Published, published) {
		t.Errorf("an end without data kept %+v", next)
	}
	for name, tc := range map[string]struct {
		stored planning.AgentStageData
		state  string
	}{
		"nothing new while working": {saved, "running"},
		"an end without any result": {planning.AgentStageData{DraftTarget: target}, "failed"},
	} {
		if next, write := publish(t, tc.stored, nil, tc.state); next != nil || write != nil {
			t.Errorf("%s: kept %+v, write %+v, want the stored checkpoint", name, next, write)
		}
	}

	stranger := checked("valid")
	stranger.Result.Value.Projection.Stops[0].Selections[0].Ref = "traveler-9"
	if _, _, err := planning.PublishAgentStage(claim, planning.AgentStageData{DraftTarget: target}, &stranger,
		"completed", 9, proposalSnapshot(t)); err == nil {
		t.Error("a traveler outside the run was written")
	}
}
