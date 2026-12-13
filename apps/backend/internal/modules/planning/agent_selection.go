package planning

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"
)

var (
	ErrAgentSelectionStale       = errors.New("the selection revision is no longer current")
	ErrAgentSelectionNotEditable = errors.New("the selection cannot be edited")
	ErrAgentInputRevisionStale   = errors.New("the trip inputs changed after the run was admitted")
	ErrAgentRunLimitReached      = errors.New("the run has no allowance left for a generation attempt")
)

// AgentSelectionRequest replaces the pinned and removed sets of the revision
// the creator reviewed.
type AgentSelectionRequest struct {
	Revision        int64
	Pinned, Removed []string
}

// AgentSelectionState is what a selection write reads under its locks.
type AgentSelectionState struct {
	Session                                string
	ScheduleID                             *string
	SessionInputRevision, RunInputRevision int64
	CurrentRun                             bool
	RunState                               string
	Usage                                  AgentUsage
	// SelectionRevision is set once the run has a complete proposal. The
	// fields after it are that revision's row.
	SelectionRevision *int64
	Proposal          []byte
	Pinned, Removed   []string
	Confirmed         bool
}

// AgentSelectionChange is the selection a write leaves behind.
type AgentSelectionChange struct {
	Selection AgentSelectionView
	// Revise stores the selection as a new revision.
	Revise bool
	// Reopen returns an ended run to awaiting confirmation.
	Reopen bool
}

// AgentSelectionCommand is one authorized selection write.
type AgentSelectionCommand struct {
	CreatorID, SessionID, RunID string
	Request                     AgentSelectionRequest
	At                          time.Time
}

// AgentSelectionStore applies one selection write atomically.
type AgentSelectionStore interface {
	ReplaceAgentSelection(context.Context, AgentSelectionCommand) (AgentSelectionView, error)
}

// AgentSelections saves the creator's pins and removals. It queues no work.
type AgentSelections struct {
	// Runs decides who may write the run.
	Runs  AgentSnapshots
	Store AgentSelectionStore
	Now   func() time.Time
}

// Replace saves the sets as the next unconfirmed revision.
func (s AgentSelections) Replace(ctx context.Context, actor Actor, sessionID, runID string, request AgentSelectionRequest) (AgentSelectionView, error) {
	var none AgentSelectionView
	run, err := s.Runs.Get(ctx, actor, sessionID, runID)
	if err != nil {
		return none, err
	}
	// The run lookup has accepted the identifier.
	sessionID, _ = canonicalSessionID(sessionID)
	return s.Store.ReplaceAgentSelection(ctx, AgentSelectionCommand{
		CreatorID: actor.AccountID, SessionID: sessionID, RunID: run.RunID, Request: request, At: s.Now(),
	})
}

// Replace decides what a request does to the locked state. The session is
// judged first, then its inputs, the run and the revision, and the sets last.
func (s AgentSelectionState) Replace(request AgentSelectionRequest) (AgentSelectionChange, error) {
	var none AgentSelectionChange
	if s.Session != StateOpen {
		return none, &SessionClosedError{State: s.Session, ScheduleID: s.ScheduleID}
	}
	if s.RunInputRevision != s.SessionInputRevision {
		return none, ErrAgentInputRevisionStale
	}
	ended := agentRunEnded(s.RunState)
	if !s.CurrentRun || s.SelectionRevision == nil || (!ended && s.RunState != "awaiting_confirmation") {
		return none, ErrAgentSelectionNotEditable
	}
	proposal, err := DecodeAgentSelectionProposal(s.Proposal)
	if err != nil {
		return none, ErrAgentSelectionNotEditable
	}
	if request.Revision != *s.SelectionRevision {
		return none, ErrAgentSelectionStale
	}
	if err := checkAgentSelectionSets(proposal, request); err != nil {
		return none, err
	}
	pinned, removed := sortedSet(request.Pinned), sortedSet(request.Removed)
	if slices.Equal(pinned, sortedSet(s.Pinned)) && slices.Equal(removed, sortedSet(s.Removed)) {
		return AgentSelectionChange{Selection: AgentSelectionView{
			Revision: *s.SelectionRevision, Pinned: s.Pinned, Removed: s.Removed, Confirmed: s.Confirmed,
		}}, nil
	}
	if ended {
		if err := fitsAnotherGeneration(s.Usage); err != nil {
			return none, err
		}
	}
	return AgentSelectionChange{
		Revise: true, Reopen: ended,
		Selection: AgentSelectionView{Revision: *s.SelectionRevision + 1, Pinned: pinned, Removed: removed},
	}, nil
}

// sortedSet orders a copy of a set by place ID. An empty set is not nil, so it
// is stored as an empty array.
func sortedSet(ids []string) []string {
	out := append([]string{}, ids...)
	slices.Sort(out)
	return out
}

// checkAgentSelectionSets requires disjoint sets of the proposed places that
// leave at least one of them.
func checkAgentSelectionSets(proposal AgentStoredProposal, request AgentSelectionRequest) error {
	proposed := make(map[string]bool, len(proposal.Candidates))
	for _, candidate := range proposal.Candidates {
		proposed[candidate.Place] = true
	}
	var issues []FieldIssue
	chosen := map[string]bool{}
	for _, set := range []struct {
		pointer string
		ids     []string
	}{{"/pinnedPlaceIds", request.Pinned}, {"/removedPlaceIds", request.Removed}} {
		for i, id := range set.ids {
			if !proposed[id] || chosen[id] {
				issues = append(issues, FieldIssue{Pointer: set.pointer + "/" + strconv.Itoa(i), Code: IssueInvalid})
				continue
			}
			chosen[id] = true
		}
	}
	remaining := len(proposed)
	for _, id := range sortedSet(request.Removed) {
		if proposed[id] {
			proposed[id] = false
			remaining--
		}
	}
	if remaining == 0 {
		issues = append(issues, FieldIssue{Pointer: "/removedPlaceIds", Code: IssueInvalid})
	}
	if len(issues) > 0 {
		return &InvalidInputError{Issues: issues}
	}
	return nil
}

// SelectionEditable reports whether the creator can save pins and removals:
// the run of the current workspace has a complete proposal and is awaiting
// confirmation, or ended with room to return to it.
func (r AgentAdmissionResult) SelectionEditable() bool {
	if !r.CurrentWorkspace || r.SelectionRevision == nil {
		return false
	}
	if agentRunEnded(r.State) {
		return fitsAnotherGeneration(r.Usage) == nil
	}
	return r.State == "awaiting_confirmation"
}

// agentRunEnded reports a state that a changed selection can leave again. A
// cancelled run cannot.
func agentRunEnded(state string) bool {
	return state == "completed" || state == "limited" || state == "failed"
}

// fitsAnotherGeneration allows a return to confirmation only while a
// generation attempt and its two mandatory checks still fit.
func fitsAnotherGeneration(usage AgentUsage) error {
	_, err := usage.Allow(AgentModelAttempt, 0)
	var limit AgentLimit
	if errors.As(err, &limit) {
		return ErrAgentRunLimitReached
	}
	return err
}
