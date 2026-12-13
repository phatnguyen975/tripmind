package planning

import (
	"reflect"
	"testing"
)

// FEAT-006-T04.8-AC-01: generation is given the candidates, the creator's sets
// and the places it may still use, as its own copies.
func TestAgentStoredProposalConfirmed(t *testing.T) {
	proposal := AgentStoredProposal{Candidates: []AgentProposalCandidate{{Place: "p002"}, {Place: "p001"}, {Place: "p003"}}}
	pinned, removed := []string{"p001"}, []string{"p002"}
	got := proposal.Confirmed(3, pinned, removed)
	want := AgentConfirmedSelection{Revision: 3, CandidatePlaceIDs: []string{"p002", "p001", "p003"},
		PinnedPlaceIDs: []string{"p001"}, RemovedPlaceIDs: []string{"p002"}, AllowedPlaceIDs: []string{"p001", "p003"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("selection = %+v", got)
	}
	pinned[0], removed[0] = "p009", "p009"
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the selection shares the caller's sets: %+v", got)
	}
}
