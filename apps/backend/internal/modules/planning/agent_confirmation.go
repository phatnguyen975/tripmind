package planning

import (
	"context"
	"crypto/sha256"
	"errors"
	"strconv"
	"strings"
	"time"
)

// ErrAgentSelectionNotConfirmable rejects a confirmation of a run that has no
// complete current selection waiting for it.
var ErrAgentSelectionNotConfirmable = errors.New("the run has no selection that can be confirmed")

// AgentConfirmationCommand is one authorized confirmation.
type AgentConfirmationCommand struct {
	CreatorID, SessionID, RunID string
	Revision                    int64
	PendingLimit                int
	At                          time.Time
}

// AgentConfirmationStore seals a revision and queues its generation atomically.
// A replayed result queued nothing.
type AgentConfirmationStore interface {
	ConfirmAgentSelection(context.Context, AgentConfirmationCommand) (AgentAdmissionResult, error)
}

// AgentConfirmations is the only path that queues generation.
type AgentConfirmations struct {
	// Runs decides who may confirm the run.
	Runs         AgentSnapshots
	Store        AgentConfirmationStore
	Now          func() time.Time
	PendingLimit int
	Wake         func()
}

// Confirm queues one generation for the revision the creator reviewed.
func (c AgentConfirmations) Confirm(ctx context.Context, actor Actor, sessionID, runID string, revision int64) (AgentAdmissionResult, error) {
	var none AgentAdmissionResult
	run, err := c.Runs.Get(ctx, actor, sessionID, runID)
	if err != nil {
		return none, err
	}
	// The run lookup has accepted the identifier.
	sessionID, _ = canonicalSessionID(sessionID)
	result, err := c.Store.ConfirmAgentSelection(ctx, AgentConfirmationCommand{
		CreatorID: actor.AccountID, SessionID: sessionID, RunID: run.RunID,
		Revision: revision, PendingLimit: c.PendingLimit, At: c.Now(),
	})
	if err != nil {
		return none, err
	}
	if !result.Replayed && c.Wake != nil {
		c.Wake()
	}
	return result, nil
}

// Confirm decides what a confirmation of a revision does to the locked state.
// Sealed reports that the requested revision was confirmed before: such a
// repeat replays the run whatever has happened since.
func (s AgentSelectionState) Confirm(revision int64, sealed bool) (replay bool, err error) {
	if sealed {
		return true, nil
	}
	if s.Session != StateOpen {
		return false, &SessionClosedError{State: s.Session, ScheduleID: s.ScheduleID}
	}
	if s.RunInputRevision != s.SessionInputRevision {
		return false, ErrAgentInputRevisionStale
	}
	if !s.CurrentRun || s.SelectionRevision == nil {
		return false, ErrAgentSelectionNotConfirmable
	}
	if _, err := DecodeAgentSelectionProposal(s.Proposal); err != nil {
		return false, ErrAgentSelectionNotConfirmable
	}
	if revision != *s.SelectionRevision {
		return false, ErrAgentSelectionStale
	}
	if s.RunState != "awaiting_confirmation" {
		return false, ErrAgentSelectionNotConfirmable
	}
	return false, fitsAnotherGeneration(s.Usage)
}

// AgentConfirmationDigest identifies the sealed content of one revision.
func AgentConfirmationDigest(runID string, revision int64, pinned, removed []string) [32]byte {
	// Run and place IDs contain neither newlines nor commas.
	return sha256.Sum256([]byte(runID + "\n" + strconv.FormatInt(revision, 10) + "\n" +
		strings.Join(pinned, ",") + "\n" + strings.Join(removed, ",")))
}

// SelectionConfirmable reports whether the creator can submit the saved
// selection. Queue capacity is checked on submission.
func (r AgentAdmissionResult) SelectionConfirmable() bool {
	return r.CurrentWorkspace && r.SelectionRevision != nil && r.State == "awaiting_confirmation" &&
		fitsAnotherGeneration(r.Usage) == nil
}
