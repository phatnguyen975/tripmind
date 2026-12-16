package planning

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// AgentDraftReason is a safe code for what keeps schema-conformant draft output
// from becoming a checked draft.
type AgentDraftReason string

const (
	AgentDraftMissingPinnedPlace AgentDraftReason = "missingPinnedPlace"
	AgentDraftRemovedPlace       AgentDraftReason = "removedPlace"
	AgentDraftUnproposedPlace    AgentDraftReason = "unproposedPlace"
	AgentDraftUnknownParticipant AgentDraftReason = "unknownParticipant"
	AgentDraftUncheckedOption    AgentDraftReason = "uncheckedOption"
	AgentDraftRepeatedOption     AgentDraftReason = "repeatedOption"
	AgentDraftNoStops            AgentDraftReason = "noStops"
	AgentDraftEndNotAfterStart   AgentDraftReason = "endNotAfterStart"
)

// AgentDraftProblem locates one broken rule by stop and item position. Place is
// set only for a place ID that the confirmed selection itself holds.
type AgentDraftProblem struct {
	Reason    AgentDraftReason `json:"reason"`
	StopIndex *int             `json:"stopIndex,omitempty"`
	ItemIndex *int             `json:"itemIndex,omitempty"`
	Place     string           `json:"place,omitempty"`
}

// AgentDraftError reports draft output that breaks the confirmed selection or
// refers to something outside the run.
type AgentDraftError struct{ Problems []AgentDraftProblem }

func (e *AgentDraftError) Error() string {
	reasons := make([]string, len(e.Problems))
	for i, problem := range e.Problems {
		reasons[i] = string(problem.Reason)
	}
	return "agent draft breaks the confirmed selection: " + strings.Join(reasons, ", ")
}

// AgentDraftEvidence is what draft output is checked against.
type AgentDraftEvidence struct {
	Selection       AgentConfirmedSelection
	ParticipantRefs []string
	// Release is every place of the run's pinned release.
	Release []AgentPlace
}

// AgentCheckedDraft is draft output that conforms to its schema and to the
// confirmed selection. It has not been priced or validated.
type AgentCheckedDraft struct{ Stops []AgentCheckedStop }

// AgentCheckedStop is one stop in draft order. Minutes count from the midnight
// of its trip date.
type AgentCheckedStop struct {
	Date        string `json:"date"`
	Place       string `json:"place"`
	StartMinute int    `json:"startMinute"`
	EndMinute   int    `json:"endMinute"`
	// Selections are in the run's participant order and omit a participant
	// without an option at the stop.
	Selections []AgentDraftSelection `json:"selections"`
}

// AgentDraftSelection is the options of one participant at a stop.
type AgentDraftSelection struct {
	Ref     string        `json:"ref"`
	Options []DraftOption `json:"options"`
}

// CheckAgentDraft checks generation or repair output, the schema first. Output
// that breaks it is reported as an *AgentOutputError and nothing else is
// judged; output that breaks the selection or refers outside the run is
// reported as an *AgentDraftError. Either way there is no draft.
func CheckAgentDraft(raw json.RawMessage, evidence AgentDraftEvidence) (AgentCheckedDraft, error) {
	// Repair returns the same definition, so one stage names it for both.
	output, err := CheckAgentStageOutput("generation", raw)
	if err != nil {
		return AgentCheckedDraft{}, err
	}
	var draft struct {
		Stops []agentDraftStop `json:"stops"`
	}
	if err := json.Unmarshal(output, &draft); err != nil {
		return AgentCheckedDraft{}, fmt.Errorf("decode draft: %w", err)
	}
	if len(evidence.Release) == 0 {
		return AgentCheckedDraft{}, errors.New("the pinned release cannot be read")
	}
	if problems := agentDraftProblems(draft.Stops, evidence); len(problems) > 0 {
		return AgentCheckedDraft{}, &AgentDraftError{Problems: problems}
	}

	checked := AgentCheckedDraft{Stops: make([]AgentCheckedStop, len(draft.Stops))}
	for i, drafted := range draft.Stops {
		start, err := agentMinute(drafted.Start, drafted.StartDayOffset)
		if err != nil {
			return AgentCheckedDraft{}, err
		}
		end, err := agentMinute(drafted.End, drafted.EndDayOffset)
		if err != nil {
			return AgentCheckedDraft{}, err
		}
		stop := AgentCheckedStop{Date: drafted.Date, Place: drafted.Place, StartMinute: start, EndMinute: end}
		chosen, units := agentSelections(drafted, evidence.ParticipantRefs)
		for _, ref := range evidence.ParticipantRefs {
			participant := ParticipantID(ref)
			selection := AgentDraftSelection{Ref: ref}
			for _, option := range chosen[participant] {
				selection.Options = append(selection.Options,
					DraftOption{OptionID: string(option), Quantity: int64(units[participant][option])})
			}
			if len(selection.Options) > 0 {
				stop.Selections = append(stop.Selections, selection)
			}
		}
		checked.Stops[i] = stop
	}
	return checked, nil
}

// agentDraftProblems lists what breaks, by stop and item in draft order and
// then the pins that no stop holds. The items of a place that may not be
// visited are not judged, because its stop has to go.
func agentDraftProblems(stops []agentDraftStop, evidence AgentDraftEvidence) []AgentDraftProblem {
	options := make(map[string][]places.PlanningOption, len(evidence.Release))
	for _, place := range evidence.Release {
		options[place.Facts.ID] = selectableOptions(place)
	}
	selection := evidence.Selection
	unknown := func(ref string) bool { return !slices.Contains(evidence.ParticipantRefs, ref) }

	var problems []AgentDraftProblem
	// A draft without stops can be neither applied nor adopted, so it must not
	// compete with one that can.
	if len(stops) == 0 {
		problems = append(problems, AgentDraftProblem{Reason: AgentDraftNoStops})
	}
	visited := map[string]bool{}
	for i, stop := range stops {
		visited[stop.Place] = true
		if !slices.Contains(selection.AllowedPlaceIDs, stop.Place) {
			problem := AgentDraftProblem{Reason: AgentDraftUnproposedPlace, StopIndex: &i}
			if slices.Contains(selection.RemovedPlaceIDs, stop.Place) {
				problem.Reason, problem.Place = AgentDraftRemovedPlace, stop.Place
			}
			problems = append(problems, problem)
			continue
		}
		// The schema has checked both clocks, so neither fails to parse here.
		start, startErr := agentMinute(stop.Start, stop.StartDayOffset)
		end, endErr := agentMinute(stop.End, stop.EndDayOffset)
		if startErr == nil && endErr == nil && end <= start {
			problems = append(problems, AgentDraftProblem{Reason: AgentDraftEndNotAfterStart, StopIndex: &i})
		}
		named := map[[2]string]bool{}
		for j, item := range stop.Items {
			flag := func(reason AgentDraftReason) {
				problems = append(problems, AgentDraftProblem{Reason: reason, StopIndex: &i, ItemIndex: &j})
			}
			if !slices.ContainsFunc(options[stop.Place], func(o places.PlanningOption) bool { return o.ID == item.Item }) {
				flag(AgentDraftUncheckedOption)
			}
			if slices.ContainsFunc(item.For, unknown) {
				flag(AgentDraftUnknownParticipant)
			}
			refs := item.For
			if len(refs) == 0 {
				refs = evidence.ParticipantRefs
			}
			repeated := false
			for _, ref := range refs {
				key := [2]string{ref, item.Item}
				repeated = repeated || named[key]
				named[key] = true
			}
			if repeated {
				flag(AgentDraftRepeatedOption)
			}
		}
	}
	for _, pinned := range selection.PinnedPlaceIDs {
		if !visited[pinned] {
			problems = append(problems, AgentDraftProblem{Reason: AgentDraftMissingPinnedPlace, Place: pinned})
		}
	}
	return problems
}
