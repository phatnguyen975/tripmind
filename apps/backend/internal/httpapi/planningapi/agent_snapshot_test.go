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
