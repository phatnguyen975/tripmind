package planning_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const proposalRunID = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"

// proposalRuns is a run lookup and a kept proposal under controlled access.
type proposalRuns struct {
	missing bool
	kept    planning.AgentKeptProposal
	reads   int
}

func (r *proposalRuns) FindAgentRun(_ context.Context, _, _, runID string) (planning.AgentAdmissionResult, error) {
	if r.missing || runID != proposalRunID {
		return planning.AgentAdmissionResult{}, planning.ErrAgentRunNotFound
	}
	return planning.AgentAdmissionResult{RunID: runID}, nil
}

func (r *proposalRuns) FindAgentProposal(context.Context, string, string, string) (planning.AgentKeptProposal, error) {
	r.reads++
	return r.kept, nil
}

// proposalPlaces holds every candidate in the pinned release. retired lists
// those the active release no longer holds.
type proposalPlaces struct {
	retired map[string]bool
	pinned  []string
}

func (p *proposalPlaces) ReadRelease(_ context.Context, releaseID string, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	p.pinned = append(p.pinned, releaseID)
	result := places.PlanningFactsResult{Places: map[string]places.PlanningPlace{}}
	for _, id := range request.PlaceIDs {
		english := "Pinned " + id
		result.Places[id] = places.PlanningPlace{ID: id, NameVI: "Ghim " + id, NameEN: &english, Outdoor: id == "p001"}
	}
	return result, nil
}

func (p *proposalPlaces) ReadForDisplay(_ context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	result := places.PlanningFactsResult{Places: map[string]places.PlanningPlace{}}
	for _, id := range request.PlaceIDs {
		if !p.retired[id] {
			result.Places[id] = places.PlanningPlace{ID: id, NameVI: "Active " + id}
		}
	}
	return result, nil
}

func proposalCandidates(count int, members ...string) []planning.AgentProposalCandidate {
	candidates := make([]planning.AgentProposalCandidate, count)
	for i := range candidates {
		candidates[i].Place = fmt.Sprintf("p%03d", i+1)
		for n, member := range members {
			candidates[i].Scores = append(candidates[i].Scores,
				planning.AgentProposalScore{Member: member, Score: float64(8 - n), Rationale: "Fits " + member + "."})
		}
	}
	return candidates
}

func encoded(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// proposalSnapshot is the admission snapshot of a run for Linh and Minh.
func proposalSnapshot(t *testing.T) []byte {
	t.Helper()
	limit := int64(500_000)
	return encoded(t, planning.AgentAdmissionSnapshot{V: 1, InputRevision: 2, Language: planning.English,
		Participants: []planning.AgentAdmissionParticipant{
			{Ref: "traveler-1", AccountID: linh, PersonalCapVnd: &limit}, {Ref: "traveler-2", AccountID: minh},
		}})
}

func keptProposal(t *testing.T) planning.AgentKeptProposal {
	t.Helper()
	return planning.AgentKeptProposal{InputRevision: 2, ReleaseID: "release-1", ReleaseVersion: "hcm-r1",
		InputSnapshot: proposalSnapshot(t)}
}

func completeKept(t *testing.T) planning.AgentKeptProposal {
	t.Helper()
	kept, revision := keptProposal(t), int64(3)
	kept.SelectionRevision, kept.Pinned, kept.Removed, kept.Confirmed = &revision, []string{"p002"}, []string{"p003"}, true
	kept.Proposal = encoded(t, planning.AgentStoredProposal{
		Version: 1, Kind: planning.AgentProposalComplete,
		Candidates: proposalCandidates(8, "traveler-1", "traveler-2"),
		DayFrame: []planning.AgentDayFrameEntry{
			{Date: "2026-12-13", Period: "morning", PlaceIDs: []string{"p001"}},
			{Date: "2026-12-12", Period: "night", PlaceIDs: []string{"p002"}},
			{Date: "2026-12-12", Period: "evening", PlaceIDs: []string{"p003"}},
			{Date: "2026-12-12", Period: "afternoon", PlaceIDs: []string{"p004"}},
			{Date: "2026-12-12", Period: "morning", PlaceIDs: []string{"p005"}},
		},
	})
	return kept
}

// checkpointKept keeps a proposal that cannot be confirmed.
func checkpointKept(t *testing.T, proposal *planning.AgentStoredProposal) planning.AgentKeptProposal {
	t.Helper()
	kept := keptProposal(t)
	kept.Checkpoint = encoded(t, planning.AgentStageCheckpoint{Version: 1, Stage: "proposal", StageRevision: 1,
		Data: planning.AgentStageData{Proposal: proposal}})
	return kept
}

func proposalReader(t *testing.T, runs *proposalRuns, facts *proposalPlaces) (planning.AgentProposals, *readStore) {
	t.Helper()
	session := linhSession()
	session.Mode = planning.AgentMode
	store := &readStore{record: session}
	return planning.AgentProposals{
		Runs:      planning.AgentSnapshots{Sessions: store, Runs: runs},
		Proposals: runs, Releases: facts, Display: facts,
	}, store
}

func readProposal(t *testing.T, kept planning.AgentKeptProposal, facts *proposalPlaces) (planning.AgentProposalView, error) {
	t.Helper()
	service, _ := proposalReader(t, &proposalRuns{kept: kept}, facts)
	return service.Get(context.Background(), linhActor, sessionID, proposalRunID)
}

// FEAT-006-T04.5-AC-01: a complete proposal names participants by ID, its
// places from the pinned release and its day frame by trip date and period.
func TestAgentProposalReadsACompleteProposal(t *testing.T) {
	facts := &proposalPlaces{retired: map[string]bool{"p002": true}}
	view, err := readProposal(t, completeKept(t), facts)
	if err != nil {
		t.Fatal(err)
	}
	if view.RunID != proposalRunID || view.InputRevision != 2 || view.ReleaseVersion != "hcm-r1" ||
		view.Language != planning.English || view.Kind != planning.AgentProposalComplete || len(view.Candidates) != 8 {
		t.Fatalf("view = %+v", view)
	}
	want := planning.AgentSelectionView{Revision: 3, Pinned: []string{"p002"}, Removed: []string{"p003"}, Confirmed: true}
	if view.Selection == nil || !reflect.DeepEqual(*view.Selection, want) {
		t.Errorf("selection = %+v", view.Selection)
	}
	first, second := view.Candidates[0], view.Candidates[1]
	if first.Place.ID != "p001" || first.Place.NameVI != "Ghim p001" || first.Place.NameEN == nil ||
		*first.Place.NameEN != "Pinned p001" || !first.Place.Outdoor || !first.Place.Available {
		t.Errorf("first place = %+v", first.Place)
	}
	if second.Place.NameVI != "Ghim p002" || second.Place.Available {
		t.Errorf("a retired place = %+v", second.Place)
	}
	scores := []planning.AgentScoreView{
		{ParticipantID: linh, Score: 8, Rationale: "Fits traveler-1."},
		{ParticipantID: minh, Score: 7, Rationale: "Fits traveler-2."},
	}
	if !reflect.DeepEqual(first.Scores, scores) {
		t.Errorf("scores = %+v", first.Scores)
	}
	var frame []string
	for _, entry := range view.DayFrame {
		frame = append(frame, entry.Date+" "+entry.Period)
	}
	ordered := []string{"2026-12-12 morning", "2026-12-12 afternoon", "2026-12-12 evening", "2026-12-12 night", "2026-12-13 morning"}
	if !reflect.DeepEqual(frame, ordered) {
		t.Errorf("day frame = %v", frame)
	}
	if !reflect.DeepEqual(facts.pinned, []string{"release-1"}) {
		t.Errorf("releases read = %v", facts.pinned)
	}
}

// FEAT-006-T04.5-AC-02 and AC-03: a shortfall and a scoring defect are both
// partial, with no selection to confirm.
func TestAgentProposalReadsAnUnconfirmableProposalAsPartial(t *testing.T) {
	for name, stored := range map[string]planning.AgentStoredProposal{
		"shortfall": {Version: 1, Kind: planning.AgentProposalPartial, Candidates: proposalCandidates(7, "traveler-1", "traveler-2"),
			Reasons: []planning.AgentProposalReason{planning.AgentProposalInsufficientCandidates}},
		"scoring defect": {Version: 1, Kind: planning.AgentProposalInvalid, Candidates: proposalCandidates(10, "traveler-1"),
			Reasons: []planning.AgentProposalReason{planning.AgentProposalMissingScore}},
		"no score left": {Version: 1, Kind: planning.AgentProposalInvalid, Candidates: proposalCandidates(2),
			Reasons: []planning.AgentProposalReason{planning.AgentProposalScoreRange}},
	} {
		view, err := readProposal(t, checkpointKept(t, &stored), &proposalPlaces{})
		if err != nil || view.Kind != planning.AgentProposalPartial || view.Selection != nil ||
			len(view.Candidates) != len(stored.Candidates) {
			t.Errorf("%s: view = %s with %d candidates, selection %+v, %v",
				name, view.Kind, len(view.Candidates), view.Selection, err)
			continue
		}
		if len(view.Candidates[0].Scores) != len(stored.Candidates[0].Scores) {
			t.Errorf("%s: scores = %+v", name, view.Candidates[0].Scores)
		}
	}
}

// FEAT-006-T04.5-AC-04: a run without a readable proposal has none, and a kept
// proposal in an unknown layout is never presented.
func TestAgentProposalIsUnavailableWithoutAReadableOne(t *testing.T) {
	future := completeKept(t)
	future.Proposal = []byte(`{"v":2,"kind":"complete","candidates":[],"dayFrame":[]}`)
	misplaced := checkpointKept(t, &planning.AgentStoredProposal{Version: 1, Kind: planning.AgentProposalComplete,
		Candidates: proposalCandidates(8, "traveler-1"),
		DayFrame:   []planning.AgentDayFrameEntry{{Date: "2026-12-12", Period: "morning", PlaceIDs: []string{"p001"}}}})
	unreadable := keptProposal(t)
	unreadable.Checkpoint = []byte(`{"v":2}`)
	for name, kept := range map[string]planning.AgentKeptProposal{
		"no checkpoint": keptProposal(t), "no proposal": checkpointKept(t, nil),
		"future selection": future, "complete without a selection": misplaced, "future checkpoint": unreadable,
	} {
		facts := &proposalPlaces{}
		view, err := readProposal(t, kept, facts)
		if !errors.Is(err, planning.ErrAgentProposalUnavailable) || len(view.Candidates) != 0 || len(facts.pinned) != 0 {
			t.Errorf("%s: view = %+v, %v", name, view, err)
		}
	}
}

// FEAT-006-T04.5-AC-04: only the creator's read reaches the proposal.
func TestAgentProposalFollowsRunAccess(t *testing.T) {
	admin := linhActor
	admin.Role = "administrator"
	for name, tc := range map[string]struct {
		actor   planning.Actor
		run     string
		missing bool
		want    error
	}{
		"ineligible":     {actor: admin, run: proposalRunID, want: planning.ErrAccessDenied},
		"another member": {actor: minhActor, run: proposalRunID, want: planning.ErrSessionNotFound},
		"unknown run":    {actor: linhActor, run: proposalRunID, missing: true, want: planning.ErrAgentRunNotFound},
	} {
		runs := &proposalRuns{missing: tc.missing, kept: completeKept(t)}
		service, _ := proposalReader(t, runs, &proposalPlaces{})
		view, err := service.Get(context.Background(), tc.actor, sessionID, tc.run)
		if !errors.Is(err, tc.want) || runs.reads != 0 || len(view.Candidates) != 0 {
			t.Errorf("%s: err = %v, proposal reads %d", name, err, runs.reads)
		}
	}
}
