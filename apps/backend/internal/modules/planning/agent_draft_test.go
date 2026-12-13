package planning_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const agentDraftRun = "00000000-0000-4000-8000-0000000000a1"

// agentDraftSession is Linh's Agent Mode session with two units of one option
// and the provenance of the result that supplied it.
func agentDraftSession() planning.SessionRecord {
	record := linhSession()
	record.Mode = planning.AgentMode
	record.Draft = planning.DraftDocument{
		V:          2,
		Provenance: &planning.DraftProvenance{RunID: agentDraftRun, SelectionRevision: 2, ResultRevision: 7},
		Itinerary: []planning.DraftDate{{Date: "2026-12-12", Stops: []planning.DraftStop{{
			StopID: "s1", PlaceID: "p015", StartMinute: 540, EndMinute: 630,
			Selections: []planning.DraftSelection{{ParticipantID: linh, Options: []planning.DraftOption{{OptionID: "p015-m2", Quantity: 2}}}},
		}}}},
	}
	return record
}

// unitDraftSession is Linh's Manual Mode session with the same stop in version 1.
func unitDraftSession() planning.SessionRecord {
	record := agentDraftSession()
	record.Mode = planning.ManualMode
	record.Draft.V, record.Draft.Provenance = 1, nil
	record.Draft.Itinerary[0].Stops[0].Selections = []planning.DraftSelection{{ParticipantID: linh, OptionIDs: []string{"p015-m2"}}}
	return record
}

// FEAT-006-T05.4-AC-01: an option ID of version 1 is one unit, and a version 2
// selection keeps its order and quantities.
func TestDraftSelectionReadsBothRepresentations(t *testing.T) {
	for name, tc := range map[string]struct {
		stored string
		want   []planning.DraftOption
	}{
		"version 1": {`{"participantId":"a","optionIds":["x","y"]}`, []planning.DraftOption{{OptionID: "x", Quantity: 1}, {OptionID: "y", Quantity: 1}}},
		"version 2": {`{"participantId":"a","options":[{"optionId":"y","quantity":3},{"optionId":"x","quantity":1}]}`, []planning.DraftOption{{OptionID: "y", Quantity: 3}, {OptionID: "x", Quantity: 1}}},
	} {
		t.Run(name, func(t *testing.T) {
			var selection planning.DraftSelection
			if err := json.Unmarshal([]byte(tc.stored), &selection); err != nil {
				t.Fatal(err)
			}
			if got := selection.Selected(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("selected = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// FEAT-006-T05.4-AC-01, AC-02 and AC-03: a direct edit writes the version of the
// session's mode. An Agent Mode edit stores option IDs as units and keeps the
// provenance while stops remain; a Manual Mode edit writes version 1 unchanged.
func TestReplaceDraftWritesTheRepresentationOfTheMode(t *testing.T) {
	request := func() planning.DraftEditRequest {
		return editOf(5, editDate(dec12, newStop("s1", "p015", 540, 630, choose(linh, "p015-m2"))))
	}
	for name, tc := range map[string]struct {
		record planning.SessionRecord
		want   string
	}{
		"agent": {agentDraftSession(), `{"v":2,"provenance":{"runId":"` + agentDraftRun + `","selectionRevision":2,"resultRevision":7},` +
			`"itinerary":[{"date":"2026-12-12","stops":[{"stopId":"s1","placeId":"p015","startMinute":540,"endMinute":630,` +
			`"selections":[{"participantId":"` + linh + `","options":[{"optionId":"p015-m2","quantity":1}]}]}]}]}`},
		"manual": {unitDraftSession(), `{"v":1,"itinerary":[{"date":"2026-12-12","stops":[{"stopId":"s1","placeId":"p015","startMinute":540,"endMinute":630,` +
			`"selections":[{"participantId":"` + linh + `","optionIds":["p015-m2"]}]}]}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			store := &readStore{record: tc.record}
			if _, err := replace(newEditor(newRig(), store), request()); err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(nthEdit(t, store, 0).Draft)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("draft = %s\nwant %s", got, tc.want)
			}
		})
	}
}

// FEAT-006-T05.4-AC-03: an edit that empties the itinerary clears the
// provenance, and one that keeps a stop does not.
func TestReplaceDraftClearsProvenanceOnlyWithTheItinerary(t *testing.T) {
	store := &readStore{record: agentDraftSession()}
	sessions := newEditor(newRig(), store)
	if _, err := replace(sessions, editOf(5, editDate(dec12, newStop("s1", "p015", 600, 690)))); err != nil {
		t.Fatal(err)
	}
	want := planning.DraftProvenance{RunID: agentDraftRun, SelectionRevision: 2, ResultRevision: 7}
	if got := nthEdit(t, store, 0).Draft.Provenance; got == nil || *got != want {
		t.Errorf("provenance after keeping a stop = %+v, want %+v", got, want)
	}
	if _, err := replace(sessions, editOf(6)); err != nil {
		t.Fatal(err)
	}
	if got := nthEdit(t, store, 1).Draft; got.Provenance != nil || got.V != 2 || len(got.Itinerary) != 0 {
		t.Errorf("emptied draft = %+v, want version 2 with no stops and no provenance", got)
	}
}

// FEAT-006-T05.4-AC-02 and AC-04: removing a participant keeps the version, the
// provenance and the other participants' quantities.
func TestChangeInputsKeepsAgentQuantitiesAndProvenance(t *testing.T) {
	record, choices := groupSessionOf(linh, "Linh", []string{linh, minh})
	record.Mode = planning.AgentMode
	record.Draft = agentDraftSession().Draft
	record.Draft.Itinerary[0].Stops[0].Selections = append(record.Draft.Itinerary[0].Stops[0].Selections,
		planning.DraftSelection{ParticipantID: minh, Options: []planning.DraftOption{{OptionID: "p015-m2", Quantity: 4}}})
	store := &readStore{record: record}

	if _, err := changeInputs(newChanger(groupRig(), store, choices), linhActor, participantsChange(record.InputRevision, minh)); err != nil {
		t.Fatal(err)
	}

	got := nthEdit(t, store, 0).Draft
	if got == nil {
		t.Fatal("the draft was not rewritten")
	}
	wantSelections := []planning.DraftSelection{{ParticipantID: minh, Options: []planning.DraftOption{{OptionID: "p015-m2", Quantity: 4}}}}
	if got.V != 2 || got.Provenance == nil || *got.Provenance != *agentDraftSession().Draft.Provenance {
		t.Errorf("draft = version %d, provenance %+v", got.V, got.Provenance)
	}
	if selections := got.Itinerary[0].Stops[0].Selections; !reflect.DeepEqual(selections, wantSelections) {
		t.Errorf("selections = %+v, want %+v", selections, wantSelections)
	}
}

// FEAT-006-T05.4-AC-02: the options of a version 2 draft are described and
// evaluated like any other selection.
func TestGetDescribesTheOptionsOfAnAgentDraft(t *testing.T) {
	store := &readStore{record: agentDraftSession()}

	got, err := newSessions(newRig(), store, nil).Get(t.Context(), linhActor, sessionID, planning.English)
	if err != nil {
		t.Fatal(err)
	}

	selections := got.Itinerary[0].Stops[0].Selections
	if len(selections) != 1 || len(selections[0].Options) != 1 || selections[0].Options[0].ID != "p015-m2" {
		t.Errorf("selections = %+v, want option p015-m2", selections)
	}
}
