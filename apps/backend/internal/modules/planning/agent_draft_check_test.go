package planning

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// draftEvidence confirms a proposal of p1, p3, p4 and p7 that pins p1 and
// removes p7. p2 is in the release but was never proposed.
func draftEvidence() AgentDraftEvidence {
	return AgentDraftEvidence{
		Selection: AgentConfirmedSelection{
			Revision:          1,
			CandidatePlaceIDs: []string{"p1", "p3", "p4", "p7"},
			PinnedPlaceIDs:    []string{"p1"},
			RemovedPlaceIDs:   []string{"p7"},
			AllowedPlaceIDs:   []string{"p1", "p3", "p4"},
		},
		ParticipantRefs: []string{"traveler-1", "traveler-2"},
		Release:         evidencePlaces(),
	}
}

func visit(place string, items ...string) string {
	return stopJSON("2026-12-20", place, "09:00", "10:00", strings.Join(items, ","))
}

func draftProblems(t *testing.T, raw string) []AgentDraftProblem {
	t.Helper()
	draft, err := CheckAgentDraft(json.RawMessage(raw), draftEvidence())
	var rejected *AgentDraftError
	if !errors.As(err, &rejected) {
		t.Fatalf("%s: error = %v, want *AgentDraftError", raw, err)
	}
	if draft.Stops != nil {
		t.Errorf("%s: a rejected output produced the draft %+v", raw, draft)
	}
	return rejected.Problems
}

func at(index int) *int { return &index }

// FEAT-006-T06.1-AC-01: the schema is judged first, so an output that also
// breaks the selection and names an unknown traveler reports only the schema.
func TestCheckAgentDraftRejectsSchemaViolationsBeforeOtherChecks(t *testing.T) {
	raw := draftJSON(stopJSON("2026-12-20", "p7", "9:00", "10:00", `{"item":"nope","for":["stranger"]}`))

	draft, err := CheckAgentDraft(json.RawMessage(raw), draftEvidence())

	var broken *AgentOutputError
	if !errors.As(err, &broken) {
		t.Fatalf("error = %v, want *AgentOutputError", err)
	}
	want := []AgentSchemaViolation{{Path: "/stops/0/start", Rule: "pattern"}}
	if !reflect.DeepEqual(broken.Violations, want) {
		t.Errorf("violations = %+v, want %+v", broken.Violations, want)
	}
	var rejected *AgentDraftError
	if errors.As(err, &rejected) || draft.Stops != nil {
		t.Errorf("later checks ran: %v, draft %+v", err, draft)
	}
}

// FEAT-006-T06.1-AC-02
func TestCheckAgentDraftRejectsWhatBreaksTheSelection(t *testing.T) {
	for name, tc := range map[string]struct {
		raw  string
		want []AgentDraftProblem
	}{
		"omits the pinned place": {draftJSON(visit("p3")),
			[]AgentDraftProblem{{Reason: AgentDraftMissingPinnedPlace, Place: "p1"}}},
		"contains a removed place": {draftJSON(visit("p1"), visit("p7")),
			[]AgentDraftProblem{{Reason: AgentDraftRemovedPlace, StopIndex: at(1), Place: "p7"}}},
		"contains an unproposed place": {draftJSON(visit("p1"), visit("p2")),
			[]AgentDraftProblem{{Reason: AgentDraftUnproposedPlace, StopIndex: at(1)}}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := draftProblems(t, tc.raw); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("problems = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// A stop that does not end after it starts cannot be priced or validated.
func TestCheckAgentDraftRejectsAStopThatDoesNotEndAfterItStarts(t *testing.T) {
	stop := func(start, end string) string {
		return stopJSON("2026-12-20", "p1", start, end, `{"item":"p1-t"}`)
	}
	for name, tc := range map[string]struct {
		raw  string
		want []AgentDraftProblem
	}{
		"ends before it starts": {draftJSON(stop("09:00", "10:00"), stop("15:10", "15:00")),
			[]AgentDraftProblem{{Reason: "endNotAfterStart", StopIndex: at(1)}}},
		"ends when it starts": {draftJSON(stop("15:00", "15:00")),
			[]AgentDraftProblem{{Reason: "endNotAfterStart", StopIndex: at(0)}}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := draftProblems(t, tc.raw); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("problems = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// An empty schedule is no draft, also when the selection pins no place.
func TestCheckAgentDraftRejectsAScheduleWithoutStops(t *testing.T) {
	evidence := draftEvidence()
	evidence.Selection.PinnedPlaceIDs = nil

	_, err := CheckAgentDraft(json.RawMessage(`{"stops":[]}`), evidence)

	var rejected *AgentDraftError
	if !errors.As(err, &rejected) {
		t.Fatalf("error = %v, want *AgentDraftError", err)
	}
	if want := []AgentDraftProblem{{Reason: "noStops"}}; !reflect.DeepEqual(rejected.Problems, want) {
		t.Errorf("problems = %+v, want %+v", rejected.Problems, want)
	}
}

// FEAT-006-T06.1-AC-02
func TestCheckAgentDraftPassesEveryPinAndOnlyRemainingPlaces(t *testing.T) {
	draft, err := CheckAgentDraft(json.RawMessage(draftJSON(visit("p3"), visit("p1"))), draftEvidence())
	if err != nil {
		t.Fatal(err)
	}
	var placed []string
	for _, stop := range draft.Stops {
		placed = append(placed, stop.Place)
	}
	if want := []string{"p3", "p1"}; !reflect.DeepEqual(placed, want) {
		t.Errorf("places = %v, want %v in draft order", placed, want)
	}
}

// FEAT-006-T06.1-AC-03
func TestCheckAgentDraftResolvesParticipantsAndQuantities(t *testing.T) {
	raw := `{"stops":[{"date":"2026-12-21","place":"p1","start":"23:30","end":"00:30","endDayOffset":1,` +
		`"items":[{"item":"p1-t"},{"item":"p1-d","qty":3,"for":["traveler-2"]}]}]}`

	draft, err := CheckAgentDraft(json.RawMessage(raw), draftEvidence())
	if err != nil {
		t.Fatal(err)
	}

	want := []AgentCheckedStop{{Date: "2026-12-21", Place: "p1", StartMinute: 1410, EndMinute: 1470,
		Selections: []AgentDraftSelection{
			{Ref: "traveler-1", Options: []DraftOption{{OptionID: "p1-t", Quantity: 1}}},
			{Ref: "traveler-2", Options: []DraftOption{{OptionID: "p1-t", Quantity: 1}, {OptionID: "p1-d", Quantity: 3}}},
		}}}
	if !reflect.DeepEqual(draft.Stops, want) {
		t.Errorf("stops = %+v, want %+v", draft.Stops, want)
	}
}

// FEAT-006-T06.1-AC-03: a repeated option has no quantity the editor can hold.
func TestCheckAgentDraftRejectsUnknownReferences(t *testing.T) {
	for name, tc := range map[string]struct {
		items  []string
		reason AgentDraftReason
		item   int
	}{
		"unknown participant":     {[]string{`{"item":"p1-t","for":["traveler-3"]}`}, AgentDraftUnknownParticipant, 0},
		"option of another place": {[]string{`{"item":"p1-t"}`, `{"item":"p3-d"}`}, AgentDraftUncheckedOption, 1},
		"unresolved option":       {[]string{`{"item":"p1-u"}`}, AgentDraftUncheckedOption, 0},
		"option named twice for a traveler": {[]string{`{"item":"p1-t"}`, `{"item":"p1-t","qty":2,"for":["traveler-2"]}`},
			AgentDraftRepeatedOption, 1},
	} {
		t.Run(name, func(t *testing.T) {
			want := []AgentDraftProblem{{Reason: tc.reason, StopIndex: at(0), ItemIndex: at(tc.item)}}
			if got := draftProblems(t, draftJSON(visit("p1", tc.items...))); !reflect.DeepEqual(got, want) {
				t.Errorf("problems = %+v, want %+v", got, want)
			}
		})
	}
}

// A repair prompt is built from the rejection, so it carries no model text.
func TestCheckAgentDraftRejectionQuotesNoModelText(t *testing.T) {
	raw := draftJSON(visit("injected-place"),
		visit("p1", `{"item":"INJECTED"}`, `{"item":"p1-t","for":["INJECTED"]}`))

	_, err := CheckAgentDraft(json.RawMessage(raw), draftEvidence())
	var rejected *AgentDraftError
	if !errors.As(err, &rejected) {
		t.Fatalf("error = %v, want *AgentDraftError", err)
	}
	encoded, marshalErr := json.Marshal(rejected.Problems)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if said := string(encoded) + err.Error(); strings.Contains(strings.ToLower(said), "injected") {
		t.Errorf("the rejection quotes model text: %s", said)
	}
	want := "agent draft breaks the confirmed selection: unproposedPlace, uncheckedOption, unknownParticipant"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

// An unreadable release is not the model's fault.
func TestCheckAgentDraftNeedsTheReleaseToJudge(t *testing.T) {
	evidence := draftEvidence()
	evidence.Release = nil

	_, err := CheckAgentDraft(json.RawMessage(draftJSON(visit("p1", `{"item":"p1-t"}`))), evidence)

	var rejected *AgentDraftError
	if err == nil || errors.As(err, &rejected) {
		t.Errorf("error = %v, want a failure that is not a rejection of the draft", err)
	}
}
