package planning

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// AgentDraftTarget is the draft a generation may replace: the revision current
// when the work for a selection revision started.
type AgentDraftTarget struct {
	SelectionRevision int64 `json:"selectionRevision"`
	DraftRevision     int64 `json:"draftRevision"`
}

// AgentResultPublication identifies the result a stage outcome offered.
type AgentResultPublication struct {
	SelectionRevision int64 `json:"selectionRevision"`
	// ResultRevision is the progress revision of the commit that offered it.
	ResultRevision int64 `json:"resultRevision"`
	// AppliedDraftRevision is the draft revision the result was written as, or
	// nil while it has not replaced the draft.
	AppliedDraftRevision *int64 `json:"appliedDraftRevision,omitempty"`
}

func (t *AgentDraftTarget) forSelection(revision *int64) *AgentDraftTarget {
	if t == nil || revision == nil || t.SelectionRevision != *revision {
		return nil
	}
	target := *t
	return &target
}

func (p *AgentResultPublication) forSelection(revision *int64) *AgentResultPublication {
	if p == nil || revision == nil || p.SelectionRevision != *revision {
		return nil
	}
	published := *p
	if p.AppliedDraftRevision != nil {
		applied := *p.AppliedDraftRevision
		published.AppliedDraftRevision = &applied
	}
	return &published
}

// validateApplication checks the draft target and the publication against the
// result they are about.
func (d AgentStageData) validateApplication() error {
	if t := d.DraftTarget; t != nil && (t.SelectionRevision <= 0 || t.DraftRevision <= 0) {
		return ErrAgentCheckpointInvalid
	}
	p := d.Published
	if p == nil {
		return nil
	}
	if d.Result == nil || d.Result.SelectionRevision == nil || *d.Result.SelectionRevision != p.SelectionRevision ||
		p.ResultRevision <= 0 || (p.AppliedDraftRevision != nil && *p.AppliedDraftRevision <= 0) {
		return ErrAgentCheckpointInvalid
	}
	return nil
}

// AgentResultDraft is the Agent Mode draft a checked result becomes: its dates
// in order, its stops with new identities and its travelers named by account.
// A nil newStopID takes random ones.
func AgentResultDraft(stops []AgentCheckedStop, accounts map[string]string, provenance DraftProvenance, newStopID func() string) (DraftDocument, error) {
	if len(stops) == 0 {
		return DraftDocument{}, errors.New("an agent result without stops is not a draft")
	}
	if newStopID == nil {
		newStopID = randomUUID
	}
	ordered := slices.Clone(stops)
	slices.SortStableFunc(ordered, func(a, b AgentCheckedStop) int { return strings.Compare(a.Date, b.Date) })
	document := DraftDocument{V: agentDraftVersion, Provenance: &provenance}
	for _, checked := range ordered {
		stop := DraftStop{StopID: newStopID(), PlaceID: checked.Place,
			StartMinute: checked.StartMinute, EndMinute: checked.EndMinute, Selections: []DraftSelection{}}
		for _, selection := range checked.Selections {
			account, known := accounts[selection.Ref]
			if !known || account == "" {
				return DraftDocument{}, errors.New("an agent result names a traveler outside its run")
			}
			stop.Selections = append(stop.Selections,
				DraftSelection{ParticipantID: account, Options: slices.Clone(selection.Options)})
		}
		if last := len(document.Itinerary) - 1; last < 0 || document.Itinerary[last].Date != checked.Date {
			document.Itinerary = append(document.Itinerary, DraftDate{Date: checked.Date})
		}
		date := &document.Itinerary[len(document.Itinerary)-1]
		date.Stops = append(date.Stops, stop)
	}
	return document, nil
}

// AgentDraftWrite is a result to write as the draft, which holds only while the
// draft is still at ExpectedRevision.
type AgentDraftWrite struct {
	ExpectedRevision int64
	Draft            DraftDocument
}

// ReplacesDraft reports whether the claim works towards a result that may
// replace the draft, which only work on a confirmed selection does.
func (c AgentClaim) ReplacesDraft() bool {
	return c.Stage != "proposal" && c.SelectionRevision != nil
}

// PublishAgentStage decides what a commit keeps. data is what the stage
// returned, or nil, stored is the saved checkpoint, and resultRevision is the
// progress revision the commit takes. A commit that ends the stage publishes
// the offered result, and a completed one also asks for it as the draft. The
// store owns the draft target and the publication, so those of data are
// ignored. A nil checkpoint keeps the stored one. A claim that cannot replace
// the draft keeps data as it is.
func PublishAgentStage(claim AgentClaim, stored AgentStageData, data *AgentStageData, state string,
	resultRevision int64, inputSnapshot []byte,
) (*AgentStageData, *AgentDraftWrite, error) {
	if !claim.ReplacesDraft() {
		return data, nil, nil
	}
	ended := state == "completed" || state == "limited" || state == "failed"
	next := stored
	if data != nil {
		next = *data
	} else if !ended || next.Result == nil {
		return nil, nil, nil
	}
	next.DraftTarget, next.Published = stored.DraftTarget, nil
	if !ended || next.Result == nil {
		return &next, nil, nil
	}
	next.Published = &AgentResultPublication{SelectionRevision: *claim.SelectionRevision, ResultRevision: resultRevision}
	if state != "completed" {
		return &next, nil, nil
	}
	write, err := agentDraftWrite(claim.RunID, next, inputSnapshot)
	if err != nil {
		return nil, nil, err
	}
	return &next, write, nil
}

// agentDraftWrite is the published result as a draft, or nil for a result that
// is not valid or has no draft to replace.
func agentDraftWrite(runID string, data AgentStageData, inputSnapshot []byte) (*AgentDraftWrite, error) {
	value, target := data.Result.Value, data.DraftTarget
	// A result kept before results held their stops cannot be written.
	if target == nil || value.Validation != "valid" || value.Projection == nil || len(value.Projection.Stops) == 0 {
		return nil, nil
	}
	var admitted struct {
		Participants []AgentAdmissionParticipant `json:"participants"`
	}
	if err := json.Unmarshal(inputSnapshot, &admitted); err != nil {
		return nil, ErrAgentCheckpointInvalid
	}
	accounts := make(map[string]string, len(admitted.Participants))
	for _, participant := range admitted.Participants {
		accounts[participant.Ref] = participant.AccountID
	}
	draft, err := AgentResultDraft(value.Projection.Stops, accounts, DraftProvenance{
		RunID: runID, SelectionRevision: data.Published.SelectionRevision, ResultRevision: data.Published.ResultRevision,
	}, nil)
	if err != nil {
		return nil, err
	}
	return &AgentDraftWrite{ExpectedRevision: target.DraftRevision, Draft: draft}, nil
}
