package planning

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
)

// selectionState is an open, current run awaiting confirmation of revision 1 of
// a proposal of p001 to p010.
func selectionState(t *testing.T) AgentSelectionState {
	t.Helper()
	proposal := AgentStoredProposal{Version: 1, Kind: AgentProposalComplete,
		DayFrame: []AgentDayFrameEntry{{Date: "2026-12-12", Period: "morning", PlaceIDs: []string{"p001"}}}}
	for i := 1; i <= 10; i++ {
		proposal.Candidates = append(proposal.Candidates, AgentProposalCandidate{
			Place: fmt.Sprintf("p%03d", i), Scores: []AgentProposalScore{{Member: "traveler-1", Score: 7, Rationale: "Fits."}},
		})
	}
	raw, err := json.Marshal(proposal)
	if err != nil {
		t.Fatal(err)
	}
	revision := int64(1)
	return AgentSelectionState{
		Session: StateOpen, SessionInputRevision: 1, RunInputRevision: 1, CurrentRun: true,
		RunState: "awaiting_confirmation", SelectionRevision: &revision, Proposal: raw,
	}
}

func selecting(revision int64, pinned, removed []string) AgentSelectionRequest {
	return AgentSelectionRequest{Revision: revision, Pinned: pinned, Removed: removed}
}

// FEAT-006-T04.6-AC-01: a changed selection is the next unconfirmed revision
// with its sets ordered by place ID.
func TestAgentSelectionReplaceRevisesWithOrderedSets(t *testing.T) {
	request := selecting(1, []string{"p003", "p001"}, []string{"p010", "p002"})
	change, err := selectionState(t).Replace(request)
	if err != nil {
		t.Fatal(err)
	}
	want := AgentSelectionChange{Revise: true, Selection: AgentSelectionView{
		Revision: 2, Pinned: []string{"p001", "p003"}, Removed: []string{"p002", "p010"},
	}}
	if !reflect.DeepEqual(change, want) {
		t.Errorf("change = %+v", change)
	}
	if !slices.Equal(request.Pinned, []string{"p003", "p001"}) {
		t.Errorf("the request was reordered: %v", request.Pinned)
	}

	// Empty arrays clear the sets, which is a change from a stored pin.
	state := selectionState(t)
	state.Pinned = []string{"p001"}
	change, err = state.Replace(selecting(1, nil, nil))
	if err != nil || !change.Revise || change.Selection.Revision != 2 ||
		len(change.Selection.Pinned) != 0 || len(change.Selection.Removed) != 0 {
		t.Errorf("cleared = %+v, %v", change, err)
	}
}

// FEAT-006-T04.6-AC-01: identical sets return the stored selection, whether it
// is confirmed or not and whatever allowance is left.
func TestAgentSelectionReplaceKeepsAnIdenticalSelection(t *testing.T) {
	for name, edit := range map[string]func(*AgentSelectionState){
		"awaiting": func(*AgentSelectionState) {},
		"ended without allowance": func(s *AgentSelectionState) {
			s.RunState, s.Confirmed, s.Usage.Processing = "completed", true, AgentProcessingLimit
		},
	} {
		t.Run(name, func(t *testing.T) {
			state := selectionState(t)
			state.Pinned, state.Removed = []string{"p001", "p003"}, []string{"p002"}
			edit(&state)
			change, err := state.Replace(selecting(1, []string{"p003", "p001"}, []string{"p002"}))
			want := AgentSelectionChange{Selection: AgentSelectionView{
				Revision: 1, Pinned: state.Pinned, Removed: state.Removed, Confirmed: state.Confirmed,
			}}
			if err != nil || !reflect.DeepEqual(change, want) {
				t.Errorf("change = %+v, %v", change, err)
			}
		})
	}
}

// FEAT-006-T04.6-AC-02: a set outside the rules names the offending fields.
func TestAgentSelectionReplaceRejectsSetsOutsideTheProposal(t *testing.T) {
	all := []string{"p001", "p002", "p003", "p004", "p005", "p006", "p007", "p008", "p009", "p010"}
	for name, tc := range map[string]struct {
		pinned, removed, pointers []string
	}{
		"pinned and removed":  {[]string{"p001"}, []string{"p002", "p001"}, []string{"/removedPlaceIds/1"}},
		"unknown pin":         {[]string{"p011"}, nil, []string{"/pinnedPlaceIds/0"}},
		"unknown removal":     {nil, []string{"p001", "nowhere"}, []string{"/removedPlaceIds/1"}},
		"repeated pin":        {[]string{"p001", "p001"}, nil, []string{"/pinnedPlaceIds/1"}},
		"repeated removal":    {nil, []string{"p001", "p001"}, []string{"/removedPlaceIds/1"}},
		"every place removed": {nil, all, []string{"/removedPlaceIds"}},
	} {
		t.Run(name, func(t *testing.T) {
			change, err := selectionState(t).Replace(selecting(1, tc.pinned, tc.removed))
			var invalid *InvalidInputError
			if !errors.As(err, &invalid) {
				t.Fatalf("change = %+v, %v", change, err)
			}
			var pointers []string
			for _, issue := range invalid.Issues {
				pointers = append(pointers, issue.Pointer)
				if issue.Code != IssueInvalid {
					t.Errorf("code of %s = %q", issue.Pointer, issue.Code)
				}
			}
			if !slices.Equal(pointers, tc.pointers) {
				t.Errorf("pointers = %v, want %v", pointers, tc.pointers)
			}
		})
	}
	// One remaining place is enough.
	if change, err := selectionState(t).Replace(selecting(1, []string{"p010"}, all[:9])); err != nil || !change.Revise {
		t.Errorf("one place left = %+v, %v", change, err)
	}
}

// FEAT-006-T04.6-AC-02 and AC-04: each refusal is told apart, with the session
// first, then its inputs, then the run and last the revision.
func TestAgentSelectionReplaceRefusesAWrite(t *testing.T) {
	older := int64(3)
	for name, tc := range map[string]struct {
		edit func(*AgentSelectionState)
		want error
	}{
		// A run that a changed input cancelled reports the input change.
		"inputs changed": {func(s *AgentSelectionState) {
			s.SessionInputRevision, s.RunState, s.CurrentRun = 2, "cancelled", true
		}, ErrAgentInputRevisionStale},
		"replaced run": {func(s *AgentSelectionState) { s.RunState, s.CurrentRun = "completed", false }, ErrAgentSelectionNotEditable},
		"queued":       {func(s *AgentSelectionState) { s.RunState = "queued" }, ErrAgentSelectionNotEditable},
		"processing":   {func(s *AgentSelectionState) { s.RunState = "processing" }, ErrAgentSelectionNotEditable},
		"cancelled":    {func(s *AgentSelectionState) { s.RunState = "cancelled" }, ErrAgentSelectionNotEditable},
		"partial proposal": {func(s *AgentSelectionState) {
			s.RunState, s.SelectionRevision, s.Proposal = "failed", nil, nil
		}, ErrAgentSelectionNotEditable},
		"unknown proposal layout": {func(s *AgentSelectionState) { s.Proposal = []byte(`{"v":2}`) }, ErrAgentSelectionNotEditable},
		"older revision":          {func(s *AgentSelectionState) { s.SelectionRevision = &older }, ErrAgentSelectionStale},
	} {
		t.Run(name, func(t *testing.T) {
			state := selectionState(t)
			tc.edit(&state)
			// The pin is unknown too: a refusal is decided before the sets.
			change, err := state.Replace(selecting(1, []string{"p999"}, nil))
			if !errors.Is(err, tc.want) {
				t.Errorf("change = %+v, %v, want %v", change, err, tc.want)
			}
		})
	}
	// A revision that does not exist yet is as stale as an old one.
	if _, err := selectionState(t).Replace(selecting(2, nil, []string{"p001"})); !errors.Is(err, ErrAgentSelectionStale) {
		t.Errorf("a future revision = %v", err)
	}
	for _, closed := range []string{StateSaved, StateCancelled} {
		state := selectionState(t)
		schedule := "schedule"
		state.Session, state.ScheduleID, state.SessionInputRevision, state.RunState = closed, &schedule, 2, "cancelled"
		_, err := state.Replace(selecting(1, nil, nil))
		var refusal *SessionClosedError
		if !errors.As(err, &refusal) || refusal.State != closed || refusal.ScheduleID == nil || *refusal.ScheduleID != schedule {
			t.Errorf("closed %v = %v", closed, err)
		}
	}
}

// FEAT-006-T04.6-AC-03 and AC-04: a change reopens an ended run only while a
// generation attempt and its two checks still fit.
func TestAgentSelectionReplaceReopensAnEndedRunWithinAllowance(t *testing.T) {
	change := selecting(1, nil, []string{"p001"})
	for _, ended := range []string{"completed", "limited", "failed"} {
		for name, tc := range map[string]struct {
			usage AgentUsage
			fits  bool
		}{
			"unused":       {AgentUsage{}, true},
			"last attempt": {AgentUsage{ToolAttempts: 10, RepairRounds: 2, Processing: AgentProcessingLimit - 1}, true},
			"no tool room": {AgentUsage{ToolAttempts: 11}, false},
			"no time":      {AgentUsage{Processing: AgentProcessingLimit}, false},
		} {
			state := selectionState(t)
			state.RunState, state.Usage = ended, tc.usage
			got, err := state.Replace(change)
			if tc.fits && (err != nil || !got.Reopen || !got.Revise || got.Selection.Revision != 2) {
				t.Errorf("%s, %s = %+v, %v", ended, name, got, err)
			}
			if !tc.fits && !errors.Is(err, ErrAgentRunLimitReached) {
				t.Errorf("%s, %s = %+v, %v", ended, name, got, err)
			}
		}
	}
	// A run still awaiting confirmation is not reopened; its allowance is
	// checked when it is confirmed.
	state := selectionState(t)
	state.Usage.Processing = AgentProcessingLimit
	if got, err := state.Replace(change); err != nil || got.Reopen || !got.Revise {
		t.Errorf("awaiting without allowance = %+v, %v", got, err)
	}
}

// FEAT-006-T04.6-AC-03 and AC-04: a run offers the edit while it awaits
// confirmation, or has ended with room for another generation attempt.
func TestAgentRunSelectionEditable(t *testing.T) {
	revision := int64(1)
	for name, tc := range map[string]struct {
		state string
		usage AgentUsage
		want  bool
	}{
		"awaiting":                   {"awaiting_confirmation", AgentUsage{Processing: AgentProcessingLimit}, true},
		"completed":                  {"completed", AgentUsage{ToolAttempts: 10}, true},
		"limited":                    {"limited", AgentUsage{}, true},
		"failed":                     {"failed", AgentUsage{}, true},
		"completed without attempts": {"completed", AgentUsage{ToolAttempts: 11}, false},
		"limited without time":       {"limited", AgentUsage{Processing: AgentProcessingLimit}, false},
		"queued":                     {"queued", AgentUsage{}, false},
		"processing":                 {"processing", AgentUsage{}, false},
		"cancelled":                  {"cancelled", AgentUsage{}, false},
	} {
		run := AgentAdmissionResult{State: tc.state, CurrentWorkspace: true, SelectionRevision: &revision, Usage: tc.usage}
		if got := run.SelectionEditable(); got != tc.want {
			t.Errorf("%s: editable = %t", name, got)
		}
		run.CurrentWorkspace = false
		if run.SelectionEditable() {
			t.Errorf("%s outside the current workspace is editable", name)
		}
		run.CurrentWorkspace, run.SelectionRevision = true, nil
		if run.SelectionEditable() {
			t.Errorf("%s without a selection is editable", name)
		}
	}
}
