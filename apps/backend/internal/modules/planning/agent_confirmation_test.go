package planning

import (
	"errors"
	"testing"
)

// FEAT-006-T04.7-AC-02, AC-03 and AC-05: a confirmed revision replays whatever
// happened since; anything else is judged in order.
func TestAgentSelectionConfirm(t *testing.T) {
	later := int64(2)
	for name, tc := range map[string]struct {
		revision int64
		sealed   bool
		edit     func(*AgentSelectionState)
		replay   bool
		want     error
	}{
		"current":      {1, false, func(*AgentSelectionState) {}, false, nil},
		"last attempt": {1, false, func(s *AgentSelectionState) { s.Usage.ToolAttempts = 10 }, false, nil},
		"repeated":     {1, true, func(s *AgentSelectionState) { s.RunState = "queued" }, true, nil},
		"repeated after the run moved on": {1, true, func(s *AgentSelectionState) {
			s.Session, s.RunState, s.SessionInputRevision, s.SelectionRevision = StateSaved, "completed", 2, &later
		}, true, nil},
		"inputs changed": {1, false, func(s *AgentSelectionState) {
			s.SessionInputRevision, s.RunState = 2, "cancelled"
		}, false, ErrAgentInputRevisionStale},
		"replaced run": {1, false, func(s *AgentSelectionState) { s.CurrentRun = false }, false, ErrAgentSelectionNotConfirmable},
		"partial proposal": {1, false, func(s *AgentSelectionState) {
			s.RunState, s.SelectionRevision, s.Proposal = "failed", nil, nil
		}, false, ErrAgentSelectionNotConfirmable},
		"unknown proposal layout": {1, false, func(s *AgentSelectionState) { s.Proposal = []byte(`{"v":2}`) }, false, ErrAgentSelectionNotConfirmable},
		"not waiting":             {1, false, func(s *AgentSelectionState) { s.RunState = "cancelled" }, false, ErrAgentSelectionNotConfirmable},
		"older revision":          {1, false, func(s *AgentSelectionState) { s.SelectionRevision = &later }, false, ErrAgentSelectionStale},
		"future revision":         {2, false, func(*AgentSelectionState) {}, false, ErrAgentSelectionStale},
		"no tool room":            {1, false, func(s *AgentSelectionState) { s.Usage.ToolAttempts = 11 }, false, ErrAgentRunLimitReached},
		"no time":                 {1, false, func(s *AgentSelectionState) { s.Usage.Processing = AgentProcessingLimit }, false, ErrAgentRunLimitReached},
	} {
		state := selectionState(t)
		tc.edit(&state)
		replay, err := state.Confirm(tc.revision, tc.sealed)
		if replay != tc.replay || !errors.Is(err, tc.want) {
			t.Errorf("%s = %t, %v, want %t, %v", name, replay, err, tc.replay, tc.want)
		}
	}
	state := selectionState(t)
	state.Session = StateCancelled
	var closed *SessionClosedError
	if _, err := state.Confirm(1, false); !errors.As(err, &closed) || closed.State != StateCancelled {
		t.Errorf("closed session = %v", err)
	}
}

// FEAT-006-T04.7-AC-05: the snapshot offers confirmation only while a
// generation attempt still fits.
func TestAgentRunSelectionConfirmable(t *testing.T) {
	revision := int64(1)
	for name, tc := range map[string]struct {
		state   string
		current bool
		usage   AgentUsage
		want    bool
	}{
		"awaiting":          {"awaiting_confirmation", true, AgentUsage{ToolAttempts: 10}, true},
		"no tool room":      {"awaiting_confirmation", true, AgentUsage{ToolAttempts: 11}, false},
		"no time":           {"awaiting_confirmation", true, AgentUsage{Processing: AgentProcessingLimit}, false},
		"ended":             {"completed", true, AgentUsage{}, false},
		"not the workspace": {"awaiting_confirmation", false, AgentUsage{}, false},
	} {
		run := AgentAdmissionResult{State: tc.state, CurrentWorkspace: tc.current, SelectionRevision: &revision, Usage: tc.usage}
		if got := run.SelectionConfirmable(); got != tc.want {
			t.Errorf("%s: confirmable = %t", name, got)
		}
	}
}
