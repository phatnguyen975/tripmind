//go:build integration

package planningintegration

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// newGenerationRun is a confirmed run at draft revision 3 whose draft still
// holds the material of an earlier result of the run.
func newGenerationRun(t *testing.T) (proposalRead, postgres.PlanningSessions) {
	t.Helper()
	p, sessions := newConfirmedRun(t)
	persistAgentDraft(p, earlierDraft(p))
	return p, sessions
}

func earlierDraft(p proposalRead) string { return draftOfStop(agentHead(p.runID), `[]`) }

// checkedProjection is a checked draft of two stops for both travelers.
func checkedProjection(p proposalRead, validation string) planning.AgentResultProjection {
	chosen := func(ref, option string, quantity int64) planning.AgentDraftSelection {
		return planning.AgentDraftSelection{Ref: ref, Options: []planning.DraftOption{{OptionID: option, Quantity: quantity}}}
	}
	projection := planning.AgentResultProjection{ReleaseID: p.releaseID("hcm-r1"), Stops: []planning.AgentCheckedStop{
		{Date: "2026-12-12", Place: "p001", StartMinute: 540, EndMinute: 630,
			Selections: []planning.AgentDraftSelection{chosen("traveler-1", "p001-m1", 2), chosen("traveler-2", "p002-m2", 1)}},
		{Date: "2026-12-12", Place: "p002", StartMinute: 660, EndMinute: 720,
			Selections: []planning.AgentDraftSelection{chosen("traveler-2", "p002-m2", 3)}},
	}}
	if validation != "unchecked" {
		projection.Spending = &planning.AgentResultSpending{}
	}
	if validation == "invalid" {
		projection.Violations = []planning.AgentResultViolation{{Code: "stopInterval"}}
	}
	return projection
}

// appliedDraft is the draft checkedProjection becomes, without its stop IDs.
func appliedDraft(p proposalRead, selectionRevision, resultRevision int64) planning.DraftDocument {
	selection := func(account, option string, quantity int64) planning.DraftSelection {
		return planning.DraftSelection{ParticipantID: account, Options: []planning.DraftOption{{OptionID: option, Quantity: quantity}}}
	}
	return planning.DraftDocument{V: 2,
		Provenance: &planning.DraftProvenance{RunID: p.runID, SelectionRevision: selectionRevision, ResultRevision: resultRevision},
		Itinerary: []planning.DraftDate{{Date: "2026-12-12", Stops: []planning.DraftStop{
			{PlaceID: "p001", StartMinute: 540, EndMinute: 630, Selections: []planning.DraftSelection{
				selection(linhID, "p001-m1", 2), selection(minhID, "p002-m2", 1)}},
			{PlaceID: "p002", StartMinute: 660, EndMinute: 720, Selections: []planning.DraftSelection{
				selection(minhID, "p002-m2", 3)}},
		}}},
	}
}

// requireAppliedDraft checks the stored draft, whose stop IDs are new, with its
// revision and run pointer.
func requireAppliedDraft(t *testing.T, p proposalRead, revision int64, want planning.DraftDocument) {
	t.Helper()
	var raw []byte
	var stored int64
	var runID *string
	if err := p.conn.QueryRow(p.ctx, `SELECT draft, draft_revision, draft_run_id::text FROM planning_sessions WHERE id = $1`,
		readOne).Scan(&raw, &stored, &runID); err != nil {
		t.Fatal(err)
	}
	var got planning.DraftDocument
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{"": true, stopP001: true}
	for _, date := range got.Itinerary {
		for i := range date.Stops {
			if seen[date.Stops[i].StopID] {
				t.Errorf("stop ID %q is not new", date.Stops[i].StopID)
			}
			seen[date.Stops[i].StopID] = true
			date.Stops[i].StopID = ""
		}
	}
	if stored != revision || runID == nil || *runID != p.runID || !reflect.DeepEqual(got, want) {
		t.Errorf("draft = %s at revision %d", raw, stored)
	}
}

type storedOutcome struct {
	State            string
	ProgressRevision int64
	// Published is nil while no stage outcome offered a result.
	Published  *planning.AgentResultPublication
	Validation string
}

func outcomeOf(t *testing.T, p proposalRead) (stored storedOutcome) {
	t.Helper()
	var published []byte
	if err := p.conn.QueryRow(p.ctx, `SELECT state, progress_revision, checkpoint->'data'->'published',
		coalesce(checkpoint->'data'->'result'->'value'->>'validation', '') FROM agent_runs WHERE id = $1`,
		p.runID).Scan(&stored.State, &stored.ProgressRevision, &published, &stored.Validation); err != nil {
		t.Fatal(err)
	}
	if published != nil {
		if err := json.Unmarshal(published, &stored.Published); err != nil {
			t.Fatal(err)
		}
	}
	return stored
}

func requireResultPublication(t *testing.T, got storedOutcome, selectionRevision int64, applied *int64) {
	t.Helper()
	want := &planning.AgentResultPublication{SelectionRevision: selectionRevision,
		ResultRevision: got.ProgressRevision, AppliedDraftRevision: applied}
	if !reflect.DeepEqual(got.Published, want) {
		encoded, _ := json.Marshal(got.Published)
		t.Errorf("published = %s, want result revision %d, applied %v", encoded, got.ProgressRevision, applied)
	}
}

func revisionOf(value int64) *int64 { return &value }

func passedChecks() []planning.AgentOperation {
	return []planning.AgentOperation{planning.AgentCostCheck, planning.AgentValidationCheck}
}

// generate runs the claimed generation stage to completion: both mandatory
// checks, the checkpoint of the valid draft and the completed outcome. during
// runs after the claim has loaded its inputs, and may interrupt the stage
// before or after the checkpoint.
func generate(t *testing.T, p proposalRead, during func() error, afterSave ...func() error) error {
	t.Helper()
	runner := proposalRunner(p.work, func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
		var none planning.AgentStageOutput
		if during != nil {
			if err := during(); err != nil {
				return none, err
			}
		}
		for _, operation := range passedChecks() {
			if err := stage.Dispatch(ctx, planning.AgentDispatchRequest{Operation: operation, Window: time.Second},
				func(context.Context) ([]planning.AgentAttemptOutcome, error) {
					return []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded}, nil
				}); err != nil {
				return none, err
			}
		}
		data := stage.Input.Checkpoint
		data.Keep(*stage.Claim.SelectionRevision, "valid", checkedProjection(p, "valid"))
		if err := stage.Save(ctx, data, planning.AgentProgress{Milestone: "checkingSchedule"}); err != nil {
			return none, err
		}
		for _, step := range afterSave {
			if err := step(); err != nil {
				return none, err
			}
		}
		return planning.AgentStageOutput{Data: &data,
			Progress: planning.AgentProgress{State: "completed", Milestone: "finished"}}, nil
	})
	found, err := runner.RunOne(p.ctx, 1, time.Minute)
	if !found {
		t.Fatalf("no generation work was claimed: %v", err)
	}
	return err
}

// editWhileWorking saves a newer draft edit of the creator and returns it.
func editWhileWorking(t *testing.T, p proposalRead, sessions postgres.PlanningSessions) string {
	t.Helper()
	draft := planning.DraftDocument{V: 2, Itinerary: []planning.DraftDate{{Date: "2026-12-12", Stops: []planning.DraftStop{{
		StopID: stopP001, PlaceID: "p001", StartMinute: 600, EndMinute: 690, Selections: []planning.DraftSelection{},
	}}}}}
	if _, err := sessions.EditSession(p.ctx, planning.SessionEdit{
		SessionID: readOne, CreatorID: linhID, Basis: planning.DraftBasis, ExpectedRevision: 3,
		Draft: &draft, AdvanceDraft: true, Event: planning.EventDraftEdited, At: at(2026, time.December, 7, 10, 2)(),
	}); err != nil {
		t.Fatal(err)
	}
	return p.scan(t, `SELECT s.draft::text FROM planning_sessions s JOIN agent_runs r ON r.session_id = s.id WHERE r.id = $1`)
}

// FEAT-006-T06.5-AC-01: a completed commit stores the result, replaces the
// draft and records its provenance and revisions in one step.
func TestAgentResultReplacesTheDraft(t *testing.T) {
	p, _ := newGenerationRun(t)
	if err := generate(t, p, nil); err != nil {
		t.Fatal(err)
	}
	got := outcomeOf(t, p)
	if got.State != "completed" || got.Validation != "valid" {
		t.Errorf("run = %s with a %s result", got.State, got.Validation)
	}
	requireResultPublication(t, got, 1, revisionOf(4))
	requireAppliedDraft(t, p, 4, appliedDraft(p, 1, got.ProgressRevision))

	// Reopening the selection drops the run's current result. The preceding
	// draft and its provenance, which holds that result revision, stay while the
	// revised selection is pending.
	applied := p.workspace(t)
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, nil))
	p.confirm(t, "202", 2)
	later := outcomeOf(t, p)
	if later.ProgressRevision <= got.ProgressRevision || later.Published != nil {
		t.Errorf("after later progress = %+v, published %+v", later, later.Published)
	}
	if now := p.workspace(t); now != applied {
		t.Errorf("a pending selection changed the workspace:\n%s\nwas %s", now, applied)
	}

	// The new selection revision targets the draft it starts from.
	if err := generate(t, p, nil); err != nil {
		t.Fatal(err)
	}
	regenerated := outcomeOf(t, p)
	requireResultPublication(t, regenerated, 2, revisionOf(5))
	requireAppliedDraft(t, p, 5, appliedDraft(p, 2, regenerated.ProgressRevision))
}

// FEAT-006-T06.5-AC-02: an edit saved after generation began stays current,
// also when the work is taken over after an interruption.
func TestAgentResultKeepsANewerDraftEdit(t *testing.T) {
	interrupted := errors.New("interrupted")
	stop := func() error { return interrupted }
	for name, interrupt := range map[string]func(t *testing.T, p proposalRead) error{
		"during the work": nil,
		"after an interruption before the checkpoint": func(t *testing.T, p proposalRead) error { return generate(t, p, stop) },
		"after an interruption with a checkpoint":     func(t *testing.T, p proposalRead) error { return generate(t, p, nil, stop) },
	} {
		t.Run(name, func(t *testing.T) {
			p, sessions := newGenerationRun(t)
			var edited string
			edit := func() error { edited = editWhileWorking(t, p, sessions); return nil }
			if interrupt == nil {
				if err := generate(t, p, edit); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := interrupt(t, p); !errors.Is(err, interrupted) {
					t.Fatalf("interrupted work = %v", err)
				}
				_ = edit()
				resumed := p
				resumed.work.Now = at(2026, time.December, 7, 10, 3)
				if err := generate(t, resumed, nil); err != nil {
					t.Fatal(err)
				}
			}
			got := outcomeOf(t, p)
			if got.State != "completed" || got.Validation != "valid" {
				t.Errorf("run = %s with a %s result", got.State, got.Validation)
			}
			requireResultPublication(t, got, 1, nil)
			requireStoredDraft(p.startServer, readOne, edited, 4, "")
			var published int
			if err := p.conn.QueryRow(p.ctx, `SELECT count(*) FROM schedules`).Scan(&published); err != nil || published != 0 {
				t.Errorf("published schedules = %d, %v", published, err)
			}
		})
	}
}

// claimedRun claims the generation work and loads it as the runner does.
func claimedRun(t *testing.T, p proposalRead) (planning.AgentClaim, planning.AgentStageData) {
	t.Helper()
	claim, found, err := p.work.Claim(p.ctx, 1, time.Minute)
	if err != nil || !found {
		t.Fatalf("claim = %t, %v", found, err)
	}
	input, err := p.work.LoadAgentStage(p.ctx, claim)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.work.BeginAgentStage(p.ctx, claim); err != nil {
		t.Fatal(err)
	}
	return claim, input.Checkpoint
}

// saveChecked passes both mandatory checks and checkpoints a result.
func saveChecked(t *testing.T, p proposalRead, claim planning.AgentClaim, data *planning.AgentStageData, validation string) {
	t.Helper()
	saveResult(t, p, claim, data, validation, checkedProjection(p, validation))
}

// saveResult passes both mandatory checks and checkpoints the projection.
func saveResult(t *testing.T, p proposalRead, claim planning.AgentClaim, data *planning.AgentStageData, validation string, projection planning.AgentResultProjection) {
	t.Helper()
	for _, operation := range passedChecks() {
		reservation, err := p.work.ReserveDispatch(p.ctx, claim, planning.AgentDispatchRequest{Operation: operation, Window: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.work.SettleDispatch(p.ctx, claim, reservation, planning.AgentDispatchSettlement{
			CompletedAt: p.work.Now(), Outcomes: []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded},
		}); err != nil {
			t.Fatal(err)
		}
	}
	data.Keep(*claim.SelectionRevision, validation, projection)
	if _, err := p.work.CommitAgentStage(p.ctx, claim, data, planning.AgentProgress{Milestone: "checkingSchedule"}); err != nil {
		t.Fatal(err)
	}
}

// FEAT-006-T06.5-AC-03: a late commit for cancelled or obsolete work changes
// neither the draft nor the run. The same commit applies once the guard holds
// again, so the guard alone refused it.
func TestAgentLateResultChangesNothing(t *testing.T) {
	for name, guard := range map[string]struct{ change, restore string }{
		"cancelled session":  {"state = 'cancelled'", "state = 'open'"},
		"changed trip dates": {"input_revision = 2", "input_revision = 1"},
		"newer run":          {"current_run_id = NULL", "current_run_id = draft_run_id"},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := newGenerationRun(t)
			claim, data := claimedRun(t, p)
			saveChecked(t, p, claim, &data, "valid")
			p.exec(`UPDATE planning_sessions SET `+guard.change+` WHERE id = $1`, readOne)
			run, workspace := p.kept(t), p.workspace(t)

			completed := planning.AgentProgress{State: "completed", Milestone: "finished"}
			if _, err := p.work.CommitAgentStage(p.ctx, claim, &data, completed); !errors.Is(err, planning.ErrAgentClaimStale) {
				t.Errorf("late commit = %v", err)
			}
			if now := p.kept(t); now != run {
				t.Errorf("run changed:\n%s\nwas %s", now, run)
			}
			if now := p.workspace(t); now != workspace {
				t.Errorf("workspace changed:\n%s\nwas %s", now, workspace)
			}

			p.exec(`UPDATE planning_sessions SET `+guard.restore+` WHERE id = $1`, readOne)
			if _, err := p.work.CommitAgentStage(p.ctx, claim, &data, completed); err != nil {
				t.Fatal(err)
			}
			requireAppliedDraft(t, p, 4, appliedDraft(p, 1, outcomeOf(t, p).ProgressRevision))
		})
	}
}

// FEAT-006-T06.5-AC-04: an invalid or unchecked result is offered by the run
// and leaves the preceding draft and its provenance as they were.
func TestAgentResultThatIsNotValidKeepsTheDraft(t *testing.T) {
	limited := planning.AgentRepairLimitReached.Progress()
	for name, tc := range map[string]struct {
		validation string
		outcome    planning.AgentProgress
		noData     bool
	}{
		"invalid at a limit":   {validation: "invalid", outcome: limited},
		"unchecked at a limit": {validation: "unchecked", outcome: limited},
		// The runner ends such a run without new stage data.
		"invalid on a failure": {validation: "invalid", noData: true,
			outcome: planning.AgentProgress{State: "failed", Milestone: "finished", Outcome: "profileUnavailable"}},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := newGenerationRun(t)
			claim, data := claimedRun(t, p)
			saveChecked(t, p, claim, &data, tc.validation)
			last := &data
			if tc.noData {
				last = nil
			}
			if _, err := p.work.CommitAgentStage(p.ctx, claim, last, tc.outcome); err != nil {
				t.Fatal(err)
			}
			got := outcomeOf(t, p)
			if got.State != tc.outcome.State || got.Validation != tc.validation {
				t.Errorf("run = %s with a %s result", got.State, got.Validation)
			}
			requireResultPublication(t, got, 1, nil)
			requireStoredDraft(p.startServer, readOne, earlierDraft(p), 3, p.runID)
		})
	}
}
