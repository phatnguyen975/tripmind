package planning

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// ErrAgentProposalUnavailable reports a run that keeps no proposal to read.
var ErrAgentProposalUnavailable = errors.New("the run has no proposal to read")

// AgentKeptProposal is a run's proposal as storage keeps it, read together with
// the selection revision it belongs to.
type AgentKeptProposal struct {
	InputRevision             int64
	ReleaseID, ReleaseVersion string
	InputSnapshot             []byte
	// SelectionRevision is set once the run has a complete proposal. Its row
	// holds Proposal and the creator's choices.
	SelectionRevision *int64
	Proposal          []byte
	Pinned, Removed   []string
	Confirmed         bool
	// Checkpoint keeps the proposal of a run without a selection.
	Checkpoint []byte
}

// AgentProposalReader reads the kept proposal of one of the creator's runs.
type AgentProposalReader interface {
	FindAgentProposal(ctx context.Context, creatorID, sessionID, runID string) (AgentKeptProposal, error)
}

// AgentProposals reads the checked proposal of a run. It changes nothing.
type AgentProposals struct {
	// Runs decides who may read the run.
	Runs      AgentSnapshots
	Proposals AgentProposalReader
	// Releases names candidates from the run's pinned release.
	Releases AcceptedReleaseSource
	// Display says which candidates the active release still holds.
	Display DisplayFactsSource
}

// AgentProposalView is a proposal as its creator sees it.
type AgentProposalView struct {
	RunID          string
	InputRevision  int64
	ReleaseVersion string
	Language       Language
	// Kind is complete, or partial for anything that cannot be confirmed.
	Kind       AgentProposalKind
	Candidates []AgentCandidateView
	DayFrame   []AgentDayFrameEntry
	// Selection is set only for a complete proposal.
	Selection *AgentSelectionView
}

// AgentCandidateView is a candidate with its display facts and scores.
type AgentCandidateView struct {
	Place  PlaceView
	Scores []AgentScoreView
}

// AgentScoreView is one participant's score of a candidate.
type AgentScoreView struct {
	ParticipantID ParticipantID
	Score         float64
	Rationale     string
}

// AgentSelectionView is the creator's saved choices on a proposal.
type AgentSelectionView struct {
	Revision        int64
	Pinned, Removed []string
	Confirmed       bool
}

// Get returns the proposal of a run to its creator.
func (p AgentProposals) Get(ctx context.Context, actor Actor, sessionID, runID string) (AgentProposalView, error) {
	var none AgentProposalView
	run, err := p.Runs.Get(ctx, actor, sessionID, runID)
	if err != nil {
		return none, err
	}
	// The run lookup has accepted the identifier.
	sessionID, _ = canonicalSessionID(sessionID)
	kept, err := p.Proposals.FindAgentProposal(ctx, actor.AccountID, sessionID, run.RunID)
	if err != nil {
		return none, err
	}
	stored, selection, err := kept.shown()
	if err != nil {
		return none, err
	}
	var snapshot AgentAdmissionSnapshot
	if err := json.Unmarshal(kept.InputSnapshot, &snapshot); err != nil {
		return none, fmt.Errorf("decode the admitted inputs: %w", err)
	}
	candidates, err := p.candidates(ctx, kept.ReleaseID, stored.Candidates, snapshot.Participants)
	if err != nil {
		return none, err
	}
	frame := slices.Clone(stored.DayFrame)
	slices.SortStableFunc(frame, func(a, b AgentDayFrameEntry) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(agentPeriodOrder[a.Period], agentPeriodOrder[b.Period]))
	})
	return AgentProposalView{
		RunID: run.RunID, InputRevision: kept.InputRevision, ReleaseVersion: kept.ReleaseVersion,
		Language: snapshot.Language, Kind: stored.Kind, Candidates: candidates, DayFrame: frame, Selection: selection,
	}, nil
}

// agentPeriodOrder orders the times of one day.
var agentPeriodOrder = map[string]int{"morning": 0, "afternoon": 1, "evening": 2, "night": 3}

// shown returns the proposal to present, with the selection of a complete one.
// One in a layout this backend does not know is never shown, and whatever has
// no selection behind it is at most partial.
func (k AgentKeptProposal) shown() (AgentStoredProposal, *AgentSelectionView, error) {
	var none AgentStoredProposal
	if k.SelectionRevision != nil {
		stored, err := DecodeAgentSelectionProposal(k.Proposal)
		if err != nil {
			return none, nil, ErrAgentProposalUnavailable
		}
		return stored, &AgentSelectionView{
			Revision: *k.SelectionRevision, Pinned: k.Pinned, Removed: k.Removed, Confirmed: k.Confirmed,
		}, nil
	}
	var checkpoint AgentStageCheckpoint
	if json.Unmarshal(k.Checkpoint, &checkpoint) != nil || checkpoint.Version != 1 ||
		checkpoint.Data.Validate() != nil || checkpoint.Data.Proposal == nil ||
		checkpoint.Data.Proposal.Kind == AgentProposalComplete {
		return none, nil, ErrAgentProposalUnavailable
	}
	stored := *checkpoint.Data.Proposal
	stored.Kind = AgentProposalPartial
	return stored, nil, nil
}

// candidates names each candidate from the pinned release, says whether the
// active release still holds it, and scores it by participant.
func (p AgentProposals) candidates(ctx context.Context, releaseID string, proposed []AgentProposalCandidate, participants []AgentAdmissionParticipant) ([]AgentCandidateView, error) {
	var request places.PlanningFactsRequest
	for _, candidate := range proposed {
		request.PlaceIDs = append(request.PlaceIDs, candidate.Place)
	}
	pinned, err := p.Releases.ReadRelease(ctx, releaseID, request)
	if err != nil {
		return nil, fmt.Errorf("read the pinned release: %w", err)
	}
	active, err := p.Display.ReadForDisplay(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("read the active release: %w", err)
	}
	accounts := make(map[string]ParticipantID, len(participants))
	for _, participant := range participants {
		accounts[participant.Ref] = ParticipantID(participant.AccountID)
	}
	views := make([]AgentCandidateView, 0, len(proposed))
	for _, candidate := range proposed {
		place, found := pinned.Places[candidate.Place]
		if !found {
			return nil, fmt.Errorf("the pinned release lacks place %q", candidate.Place)
		}
		_, available := active.Places[candidate.Place]
		view := AgentCandidateView{Place: PlaceView{
			ID: PlaceID(candidate.Place), NameVI: place.NameVI, NameEN: place.NameEN,
			Outdoor: place.Outdoor, Available: available,
		}}
		for _, score := range candidate.Scores {
			if account, selected := accounts[score.Member]; selected {
				view.Scores = append(view.Scores, AgentScoreView{ParticipantID: account, Score: score.Score, Rationale: score.Rationale})
			}
		}
		views = append(views, view)
	}
	return views, nil
}
