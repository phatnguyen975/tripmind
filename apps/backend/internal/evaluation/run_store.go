package evaluation

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var _ planning.AgentStageStore = (*runStore)(nil)

// runStore keeps the one run of a request in memory, with no database, product
// session, daily allowance or Save. It follows the steps of the PostgreSQL
// store and leaves every limit to the shared rules that both call. One
// goroutine uses it.
type runStore struct {
	clock func() time.Time
	// claim is the claim of the latest queued stage, and queued is set until
	// it is taken.
	claim  planning.AgentClaim
	queued bool
	input  planning.AgentStageInput

	state, outcome string
	usage          planning.AgentUsage
	// accountedAt is zero while the run waits and processing is not counted.
	accountedAt time.Time
	// elapsed is the measured processing time of the stages that ended. The
	// shared usage stops at the allowance, so it cannot show an overrun.
	claimedAt time.Time
	elapsed   time.Duration
	events    int64
	// pending is the dispatch that is reserved and not yet settled.
	pending *pendingDispatch

	checkpoint planning.AgentStageCheckpoint
	proposal   *planning.AgentStoredProposal
	selection  *planning.AgentConfirmedSelection
}

type pendingDispatch struct {
	reservation planning.AgentDispatchReservation
	startedAt   time.Time
	reserved    time.Duration
}

// newRunStore queues the proposal stage of a new run of the scope's request,
// with an allowance of its own.
func newRunStore(scope *Scope, profileVersion string) *runStore {
	run := "evaluation-" + scope.data.request.ID
	tools := scope.ToolScope(run)
	return &runStore{
		clock: scope.Clock, queued: true, state: "queued",
		claim: planning.AgentClaim{
			RunID: run, SessionID: tools.SessionID, ActorID: tools.ActorID, Token: run,
			Stage: "proposal", StageRevision: 1, ProfileVersion: profileVersion,
		},
		input: planning.AgentStageInput{
			CheckedReleaseID: tools.CheckedReleaseID, CalendarPins: tools.CalendarPins, Language: planning.English,
			Days: tools.Days, StartingPlaceID: tools.StartingPlaceID, ParticipantRefs: tools.ParticipantRefs,
		},
		checkpoint: planning.AgentStageCheckpoint{Version: 1},
	}
}

func (s *runStore) Claim(_ context.Context, _ int, lease time.Duration) (planning.AgentClaim, bool, error) {
	if !s.queued {
		return planning.AgentClaim{}, false, nil
	}
	now := s.clock()
	s.queued, s.state = false, "processing"
	s.accountedAt, s.claimedAt = now, now
	s.claim.ExpiresAt = now.Add(lease)
	return s.claim, true, nil
}

func (s *runStore) LoadAgentStage(_ context.Context, claim planning.AgentClaim) (planning.AgentStageInput, error) {
	input := s.input
	data, err := s.checkpoint.Resume(claim)
	if err != nil {
		return planning.AgentStageInput{}, err
	}
	input.Checkpoint = data
	if claim.SelectionRevision != nil {
		input.Proposal, input.Selection = s.proposal, s.selection
	}
	input.Usage, err = s.usage.WithProcessingSince(s.accountedAt, s.clock())
	return input, err
}

// BeginAgentStage records nothing: an evaluation run has no draft to guard.
func (s *runStore) BeginAgentStage(context.Context, planning.AgentClaim) error { return nil }

func (s *runStore) CommitAgentStage(ctx context.Context, claim planning.AgentClaim, data *planning.AgentStageData, progress planning.AgentProgress) (planning.AgentUsage, error) {
	if err := s.commitAgentStage(ctx, claim, data, progress); err != nil {
		return planning.AgentUsage{}, err
	}
	return s.usage, nil
}

func (s *runStore) commitAgentStage(_ context.Context, claim planning.AgentClaim, data *planning.AgentStageData, progress planning.AgentProgress) error {
	if err := progress.ValidateFor(claim.Stage); err != nil {
		return err
	}
	state := progress.State
	if state == "" {
		state = "processing"
	}
	var scope planning.AgentStageData
	if data != nil {
		scope = data.ForSelection(claim.SelectionRevision)
		if err := scope.Validate(); err != nil {
			return err
		}
	}
	now := s.clock()
	if s.pending != nil {
		if state != "processing" || data != nil {
			return errors.New("the run has unresolved dispatch work")
		}
	} else {
		usage, err := s.usage.WithProcessingSince(s.accountedAt, now)
		if err != nil {
			return err
		}
		s.usage, s.accountedAt = charged(usage), now
	}
	// A complete proposal leaves the checkpoint to wait for confirmation.
	if state == "awaiting_confirmation" {
		if !scope.Proposal.Confirmable() {
			return planning.ErrAgentProposalNotConfirmable
		}
		s.proposal, scope.Proposal = scope.Proposal, nil
	}
	if state != "processing" {
		s.accountedAt = time.Time{}
		s.elapsed += now.Sub(s.claimedAt)
	}
	if data != nil {
		s.checkpoint = planning.AgentStageCheckpoint{Version: 1, Stage: claim.Stage, StageRevision: claim.StageRevision, Data: scope}
	}
	s.state, s.outcome = state, progress.Outcome
	return nil
}

func (s *runStore) ReserveDispatch(_ context.Context, claim planning.AgentClaim, request planning.AgentDispatchRequest) (planning.AgentDispatchReservation, error) {
	var none planning.AgentDispatchReservation
	if s.pending != nil {
		return none, errors.New("the run has unresolved dispatch work")
	}
	now := s.clock()
	usage, err := s.usage.WithProcessingSince(s.accountedAt, now)
	if err != nil {
		return none, err
	}
	usage = charged(usage)
	allowed, err := usage.Allow(request.Operation, request.BatchSize)
	if err != nil {
		return none, err
	}
	window := min(request.Window, allowed.ProcessingLeft, claim.ExpiresAt.Sub(now))
	if window <= 0 {
		return none, planning.AgentProcessingLimitReached
	}
	usage.ToolAttempts += allowed.ToolAttempts
	usage.RepairRounds += allowed.RepairRounds
	usage.Processing += window
	usage = charged(usage)
	s.usage, s.accountedAt = usage, now
	reservation := planning.AgentDispatchReservation{
		RunID: claim.RunID, FirstEventNo: s.events + 1, AttemptCount: max(1, allowed.ToolAttempts),
		Deadline: now.Add(window), Usage: usage,
	}
	s.events += int64(reservation.AttemptCount)
	s.pending = &pendingDispatch{reservation: reservation, startedAt: now, reserved: roundUp(window)}
	return reservation, nil
}

// SettleDispatch replaces the reserved time of the dispatch with the time it
// took.
func (s *runStore) SettleDispatch(_ context.Context, _ planning.AgentClaim, reservation planning.AgentDispatchReservation, settlement planning.AgentDispatchSettlement) error {
	if s.pending == nil || s.pending.reservation != reservation || len(settlement.Outcomes) != reservation.AttemptCount {
		return errors.New("the settlement does not match the reserved dispatch")
	}
	usage := s.usage
	usage.Processing -= s.pending.reserved
	usage, err := usage.WithProcessingSince(s.pending.startedAt, settlement.CompletedAt)
	if err != nil {
		return err
	}
	s.usage, s.accountedAt, s.pending = charged(usage), settlement.CompletedAt, nil
	return nil
}

// confirm submits a revision of the proposal through the shared transition,
// with every candidate kept and no pins or removals, and queues generation.
func (s *runStore) confirm(revision int64) error {
	proposal, err := json.Marshal(s.proposal)
	if err != nil {
		return err
	}
	current := currentRevision
	state := planning.AgentSelectionState{
		Session: planning.StateOpen, CurrentRun: true, RunState: s.state, Usage: s.usage,
		SelectionRevision: &current, Proposal: proposal,
	}
	if _, err := state.Confirm(revision, false); err != nil {
		return err
	}
	selection := s.proposal.Confirmed(revision, []string{}, []string{})
	s.selection = &selection
	s.claim.Stage, s.claim.SelectionRevision = "generation", &current
	s.claim.StageRevision++
	s.queued, s.state = true, "queued"
	return nil
}

// charged is usage as the PostgreSQL store keeps it. It holds processing time
// in whole milliseconds, rounded up, so both entry points reach the limit at the
// same dispatch.
func charged(usage planning.AgentUsage) planning.AgentUsage {
	usage.Processing = roundUp(usage.Processing)
	return usage
}

func roundUp(d time.Duration) time.Duration {
	return (d + time.Millisecond - 1).Truncate(time.Millisecond)
}

// currentRevision is the revision of an unedited proposal. The CLI edits none.
const currentRevision int64 = 1
