package planning

import (
	"errors"
	"time"
)

var ErrAgentClaimStale = errors.New("agent work claim is stale")

var ErrAgentChecksIncomplete = errors.New("agent completion requires both mandatory checks for the current selection")

// AgentClaim binds a worker to the workspace revisions it observed at claim time.
type AgentClaim struct {
	RunID, SessionID, ActorID, Token string
	Stage, ProfileVersion            string
	StageRevision, InputRevision     int64
	DraftRevision                    int64
	SelectionRevision                *int64
	ExpiresAt                        time.Time
	// Queued reports a claim taken from the queue, as opposed to one that
	// takes over an expired lease. QueueWait is set only for it.
	Queued    bool
	QueueWait time.Duration
}

// AgentProgress records a milestone or ends the processing stage.
type AgentProgress struct {
	Milestone string
	State     string
	Outcome   string
}

// ValidateFor restricts durable progress to fields safe for the run snapshot.
func (p AgentProgress) ValidateFor(stage string) error {
	switch p.Milestone {
	case "findingCandidates", "buildingSchedule", "checkingSchedule", "repairingDraft", "finished":
	default:
		return errors.New("invalid Agent progress milestone")
	}
	switch p.State {
	case "", "processing":
		if p.Outcome == "" && p.Milestone != "finished" {
			return nil
		}
	case "awaiting_confirmation":
		if stage == "proposal" && p.Outcome == "" && p.Milestone == "findingCandidates" {
			return nil
		}
	case "completed":
		if p.Outcome == "" && p.Milestone == "finished" {
			return nil
		}
	case "limited":
		switch p.Outcome {
		case "candidateShortfall", "toolLimit", "processingLimit", "repairLimit", "providerLimit":
			if p.Milestone == "finished" {
				return nil
			}
		}
	case "failed":
		// Only the proposal stage decides that too few places qualify.
		if p.Outcome == "candidateShortfall" && stage == "proposal" && p.Milestone == "finished" {
			return nil
		}
		switch p.Outcome {
		case "providerUnavailable", "invalidModelOutput", "profileUnavailable", "checkpointUnavailable":
			if p.Milestone == "finished" {
				return nil
			}
		}
	}
	return errors.New("invalid Agent progress transition")
}
