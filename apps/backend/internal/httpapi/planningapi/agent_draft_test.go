package planningapi

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// draftWith is a draft of one stop with the selection entries.
func draftWith(selections string) string {
	return `{"draftRevision":4,"itinerary":[{"date":"2026-12-12","stops":[{"placeId":"p001","startMinute":480,"endMinute":540,"selections":[` +
		selections + `]}]}]}`
}

func entry(fields string) string { return `{"participantId":"` + linhID + `",` + fields + `}` }

// FEAT-006-T05.5-AC-01: a selection is decoded in either of its forms.
func TestPutDraftDecodesQuantities(t *testing.T) {
	r := newReadRig(member("active", "member"))

	requireOK(t, r.put(t, linhID, "application/json",
		draftWith(entry(`"options":[{"optionId":"p001-d1","quantity":2},{"optionId":"p001-d2","quantity":9007199254740991}]`))))

	got := r.reader.calls[0].edit.Itinerary[0].Stops[0].Selections
	want := []planning.DraftEditSelection{{ParticipantID: linhID, Options: []planning.DraftOption{
		{OptionID: "p001-d1", Quantity: 2}, {OptionID: "p001-d2", Quantity: 9007199254740991},
	}}}
	if !reflect.DeepEqual(got, want) || len(r.reader.calls[0].edit.Issues) != 0 {
		t.Errorf("selections = %+v, issues %+v; want %+v", got, r.reader.calls[0].edit.Issues, want)
	}
}

// FEAT-006-T05.5-AC-03: each unreadable part of a quantity selection is named.
func TestPutDraftReportsUnreadableQuantities(t *testing.T) {
	const at = "/itinerary/0/stops/0/selections/0"
	issue := func(pointer, code string) []planning.FieldIssue {
		return []planning.FieldIssue{{Pointer: at + pointer, Code: code}}
	}
	option := func(fields string) string { return entry(`"options":[{` + fields + `}]`) }
	many := `"options":[` + strings.TrimSuffix(strings.Repeat(`{"optionId":"a","quantity":1},`, 21), ",") + `]`
	for name, tc := range map[string]struct {
		selection string
		want      []planning.FieldIssue
	}{
		"both forms":           {entry(`"optionIds":["a"],"options":[{"optionId":"a","quantity":1}]`), issue("/options", httpapi.FieldInvalid)},
		"no options":           {entry(`"options":[]`), issue("/options", httpapi.FieldInvalid)},
		"options not a list":   {entry(`"options":{}`), issue("/options", httpapi.FieldInvalid)},
		"21 options":           {entry(many), issue("/options", httpapi.FieldInvalid)},
		"an option not object": {entry(`"options":["a"]`), issue("/options/0", httpapi.FieldInvalid)},
		"no option ID":         {option(`"quantity":1`), issue("/options/0/optionId", httpapi.FieldRequired)},
		"an empty option ID":   {option(`"optionId":"","quantity":1`), issue("/options/0/optionId", httpapi.FieldInvalid)},
		"no quantity":          {option(`"optionId":"a"`), issue("/options/0/quantity", httpapi.FieldRequired)},
		"quantity zero":        {option(`"optionId":"a","quantity":0`), issue("/options/0/quantity", httpapi.FieldInvalid)},
		"quantity too large":   {option(`"optionId":"a","quantity":9007199254740992`), issue("/options/0/quantity", httpapi.FieldInvalid)},
		"quantity a fraction":  {option(`"optionId":"a","quantity":1.5`), issue("/options/0/quantity", httpapi.FieldInvalid)},
		"quantity a string":    {option(`"optionId":"a","quantity":"2"`), issue("/options/0/quantity", httpapi.FieldInvalid)},
		"an unknown field":     {option(`"optionId":"a","quantity":1,"price":0`), issue("/options/0/price", httpapi.FieldInvalid)},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(member("active", "member"))

			r.put(t, linhID, "application/json", draftWith(tc.selection))

			if got := r.reader.calls[0].edit.Issues; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("issues = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// FEAT-006-T05.5-AC-01 and AC-06: a quantity is on the wire only when the
// session shows one.
func TestItineraryBodyCarriesQuantities(t *testing.T) {
	body := itineraryBody([]planning.ItineraryDayView{{Stops: []planning.StopView{{Selections: []planning.SelectionView{{
		Options: []planning.SelectedOptionView{{ID: "a", Quantity: 2}, {ID: "b"}},
	}}}}}})

	raw, err := json.Marshal(body[0].Stops[0].Selections[0].Options)
	if err != nil {
		t.Fatal(err)
	}
	var options []map[string]any
	if err := json.Unmarshal(raw, &options); err != nil {
		t.Fatal(err)
	}
	if _, present := options[1]["quantity"]; options[0]["quantity"] != float64(2) || present {
		t.Errorf("options = %s, want a quantity of 2 and none", raw)
	}
}
