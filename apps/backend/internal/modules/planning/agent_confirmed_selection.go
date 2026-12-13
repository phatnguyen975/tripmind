package planning

import "slices"

// AgentConfirmedSelection is the sealed choice that generation and repair must
// respect.
type AgentConfirmedSelection struct {
	Revision int64
	// CandidatePlaceIDs are the proposed places. AllowedPlaceIDs are those the
	// creator did not remove, which include the pinned ones.
	CandidatePlaceIDs, PinnedPlaceIDs, RemovedPlaceIDs, AllowedPlaceIDs []string
}

// Confirmed is the selection that a sealed revision of the proposal hands to
// generation.
func (p AgentStoredProposal) Confirmed(revision int64, pinned, removed []string) AgentConfirmedSelection {
	selection := AgentConfirmedSelection{
		Revision: revision, PinnedPlaceIDs: slices.Clone(pinned), RemovedPlaceIDs: slices.Clone(removed),
	}
	for _, candidate := range p.Candidates {
		selection.CandidatePlaceIDs = append(selection.CandidatePlaceIDs, candidate.Place)
		if !slices.Contains(removed, candidate.Place) {
			selection.AllowedPlaceIDs = append(selection.AllowedPlaceIDs, candidate.Place)
		}
	}
	return selection
}
