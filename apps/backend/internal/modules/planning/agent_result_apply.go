package planning

import (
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
