package planningapi

import (
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentSnapshotProjectionFencesActions(t *testing.T) {
	selection := int64(2)
	run := planning.AgentAdmissionResult{
		State: "awaiting_confirmation", Stage: "proposal", CurrentWorkspace: true,
		SelectionRevision: &selection, ProgressRevision: 5,
	}
	current := agentSnapshotBody(run, planning.English)
	if current.State != "awaitingConfirmation" || !current.ProposalAvailable ||
		!current.Actions.EditSelection || !current.Actions.ConfirmSelection || current.Actions.AdoptResult {
		t.Fatalf("current proposal = %+v", current)
	}
	run.CurrentWorkspace = false
	historical := agentSnapshotBody(run, planning.English)
	if !historical.ProposalAvailable || historical.Actions != (agentRunActions{}) {
		t.Fatalf("historical proposal = %+v", historical)
	}
}

func TestAgentSnapshotProjectionUsesSafeOutcome(t *testing.T) {
	providerText := "raw provider error and private details"
	run := planning.AgentAdmissionResult{
		State: "failed", OutcomeCode: &providerText, ProgressCode: &providerText, ProgressRevision: 4,
	}
	english := agentSnapshotBody(run, planning.English)
	vietnamese := agentSnapshotBody(run, planning.Vietnamese)
	if english.Outcome.Code != "runEnded" || english.Outcome.Severity != "error" ||
		english.Outcome.Message == providerText || english.Milestone != "progress" ||
		english.Outcome.Message == vietnamese.Outcome.Message || english.ProgressRevision != vietnamese.ProgressRevision {
		t.Fatalf("unsafe or inconsistent projection: %+v and %+v", english, vietnamese)
	}
}

func TestAgentSnapshotProjectionReportsSafeStageFailures(t *testing.T) {
	for _, code := range []string{"profileUnavailable", "checkpointUnavailable"} {
		run := planning.AgentAdmissionResult{State: "failed", OutcomeCode: &code}
		en := agentSnapshotBody(run, planning.English)
		vi := agentSnapshotBody(run, planning.Vietnamese)
		if en.Outcome.Code != code || en.Outcome.Severity != "error" || en.Outcome.Message == vi.Outcome.Message {
			t.Errorf("stage failure projection: %+v and %+v", en.Outcome, vi.Outcome)
		}
	}
}

// FEAT-006-T06.6-AC-01 and AC-02: the snapshot offers the run's result and the
// adoption of a checked invalid one.
func TestAgentSnapshotProjectionOffersTheResult(t *testing.T) {
	for name, tc := range map[string]struct {
		run              planning.AgentAdmissionResult
		available, adopt bool
	}{
		"nothing offered": {planning.AgentAdmissionResult{State: "processing", CurrentWorkspace: true}, false, false},
		"invalid":         {planning.AgentAdmissionResult{State: "limited", CurrentWorkspace: true, ResultValidation: "invalid"}, true, true},
		"unchecked":       {planning.AgentAdmissionResult{State: "limited", CurrentWorkspace: true, ResultValidation: "unchecked"}, true, false},
		"applied":         {planning.AgentAdmissionResult{State: "completed", CurrentWorkspace: true, ResultValidation: "valid", ResultApplied: true}, true, false},
		"cancelled":       {planning.AgentAdmissionResult{State: "limited", ResultValidation: "invalid"}, true, false},
	} {
		body := agentSnapshotBody(tc.run, planning.English)
		if body.ResultAvailable != tc.available || body.Actions.AdoptResult != tc.adopt {
			t.Errorf("%s: available %t, adopt %t", name, body.ResultAvailable, body.Actions.AdoptResult)
		}
	}
}
