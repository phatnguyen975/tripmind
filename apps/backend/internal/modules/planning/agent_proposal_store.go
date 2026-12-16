package planning

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
)

// agentStoredProposalVersion is the only layout of a kept proposal that this
// backend reads.
const agentStoredProposalVersion = 1

// ErrAgentProposalNotConfirmable rejects a wait for confirmation that has no
// complete proposal behind it.
var ErrAgentProposalNotConfirmable = errors.New("only a complete proposal can await confirmation")

// AgentStoredProposal is a checked proposal as it is kept: a complete one in
// its selection row, any other in the run checkpoint. Its scores name the
// run's participant references, never accounts.
type AgentStoredProposal struct {
	Version    int                      `json:"v"`
	Kind       AgentProposalKind        `json:"kind"`
	Candidates []AgentProposalCandidate `json:"candidates"`
	DayFrame   []AgentDayFrameEntry     `json:"dayFrame"`
	Reasons    []AgentProposalReason    `json:"reasons,omitempty"`
	Menus      []agentMenu              `json:"menus,omitempty"`
}

// StageOutput is the proposal stage outcome of a checked proposal. Only a
// complete one waits for confirmation. A shortfall or a broken proposal fails
// the run and keeps what is safe to show.
func (p AgentCheckedProposal) StageOutput() AgentStageOutput {
	stored := AgentStoredProposal{
		Version: agentStoredProposalVersion, Kind: p.Kind,
		Candidates: p.Candidates, DayFrame: p.DayFrame, Reasons: p.Reasons,
	}
	progress := AgentProgress{Milestone: "finished", State: "failed", Outcome: "invalidModelOutput"}
	switch p.Kind {
	case AgentProposalComplete:
		progress = AgentProgress{Milestone: "findingCandidates", State: "awaiting_confirmation"}
	case AgentProposalPartial:
		progress.Outcome = "candidateShortfall"
	}
	return AgentStageOutput{Data: &AgentStageData{Proposal: stored.clone()}, Progress: progress}
}

// DecodeAgentSelectionProposal reads the proposal of a selection row. A row
// holds only a complete proposal in a layout this backend knows, so anything
// else is never offered for confirmation.
func DecodeAgentSelectionProposal(raw []byte) (AgentStoredProposal, error) {
	var stored AgentStoredProposal
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&stored) != nil || decoder.Decode(&struct{}{}) != io.EOF ||
		stored.Kind != AgentProposalComplete || stored.validate() != nil {
		return AgentStoredProposal{}, ErrAgentCheckpointInvalid
	}
	return stored, nil
}

// Confirmable reports whether a creator can be asked to confirm the proposal.
func (p *AgentStoredProposal) Confirmable() bool {
	return p != nil && p.Kind == AgentProposalComplete && p.validate() == nil
}

func (p AgentStoredProposal) validate() error {
	if p.Version != agentStoredProposalVersion {
		return ErrAgentCheckpointInvalid
	}
	switch p.Kind {
	case AgentProposalComplete:
		unscored := func(c AgentProposalCandidate) bool { return len(c.Scores) == 0 }
		if len(p.Candidates) < agentProposalMinimum || len(p.DayFrame) == 0 || len(p.Reasons) > 0 ||
			slices.ContainsFunc(p.Candidates, unscored) {
			return ErrAgentCheckpointInvalid
		}
	case AgentProposalPartial, AgentProposalInvalid:
	default:
		return ErrAgentCheckpointInvalid
	}
	for _, candidate := range p.Candidates {
		if !placeIDPattern.MatchString(candidate.Place) {
			return ErrAgentCheckpointInvalid
		}
	}
	if len(p.Menus) > agentSearchLimit {
		return ErrAgentCheckpointInvalid
	}
	for _, menu := range p.Menus {
		if !slices.ContainsFunc(p.Candidates, func(candidate AgentProposalCandidate) bool { return candidate.Place == menu.Place }) {
			return ErrAgentCheckpointInvalid
		}
	}
	for _, entry := range p.DayFrame {
		for _, id := range entry.PlaceIDs {
			if !placeIDPattern.MatchString(id) {
				return ErrAgentCheckpointInvalid
			}
		}
	}
	return nil
}

func (p AgentStoredProposal) clone() *AgentStoredProposal {
	p.Candidates = slices.Clone(p.Candidates)
	p.Menus = slices.Clone(p.Menus)
	for i := range p.Menus {
		p.Menus[i].Options = slices.Clone(p.Menus[i].Options)
	}
	for i := range p.Candidates {
		p.Candidates[i].Scores = slices.Clone(p.Candidates[i].Scores)
	}
	p.DayFrame = slices.Clone(p.DayFrame)
	for i := range p.DayFrame {
		p.DayFrame[i].PlaceIDs = slices.Clone(p.DayFrame[i].PlaceIDs)
	}
	p.Reasons = slices.Clone(p.Reasons)
	return &p
}
