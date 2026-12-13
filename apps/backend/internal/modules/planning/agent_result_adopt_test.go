package planning

import (
	"errors"
	"testing"
)

// FEAT-006-T06.7-AC-03: only the offered checked draft with violations of the
// current run is adopted, and only once.
func TestAgentAdoptDecidesFromTheOfferedResult(t *testing.T) {
	selection, applied := int64(1), int64(4)
	offered := func(validation string, appliedAt *int64) AgentStageData {
		return AgentStageData{
			Result: &AgentAvailableResult[AgentStageResult]{SelectionRevision: &selection, Value: AgentStageResult{
				Validation: validation, Projection: &AgentResultProjection{Stops: []AgentCheckedStop{{Place: "p001"}}},
			}},
			Published: &AgentResultPublication{SelectionRevision: 1, ResultRevision: 7, AppliedDraftRevision: appliedAt},
		}
	}
	cases := []struct {
		name      string
		data      AgentStageData
		selection int64
		current   bool
		revision  int64
		want      error
	}{
		{"invalid draft", offered("invalid", nil), 1, true, 7, nil},
		{"no result", AgentStageData{}, 1, true, 7, ErrAgentResultNotEditable},
		{"revised selection", offered("invalid", nil), 2, true, 7, ErrAgentResultNotEditable},
		{"superseded result", offered("invalid", nil), 1, true, 6, ErrAgentResultStale},
		{"superseded run", offered("invalid", nil), 1, false, 7, ErrAgentResultStale},
		{"valid", offered("valid", nil), 1, true, 7, ErrAgentResultNotEditable},
		{"unchecked", offered("unchecked", nil), 1, true, 7, ErrAgentResultNotEditable},
		{"already applied", offered("invalid", &applied), 1, true, 7, ErrAgentResultNotEditable},
	}
	for _, c := range cases {
		published, result, err := c.data.Adopt(&c.selection, c.current, c.revision)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.name, err, c.want)
		}
		if c.want == nil && (published.ResultRevision != 7 || result.Projection == nil) {
			t.Errorf("%s: published %+v, result %+v", c.name, published, result)
		}
	}
}
