package planning_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const largestAmount = 1<<53 - 1

// agentEditRig is Linh's session with an empty draft in the mode, over a
// release that sells an admission and a drink at p001.
func agentEditRig(mode string) (*rig, *readStore) {
	r := newRig()
	r.releases.result.Options["p001-adm"] = places.PlanningOption{ID: "p001-adm", PlaceID: "p001", Name: "Vé vào cổng", PriceVND: 70000, VisitChargeRelation: places.CoversVisit}
	r.releases.result.Options["p001-d1"] = places.PlanningOption{ID: "p001-d1", PlaceID: "p001", Name: "Nước uống", PriceVND: 15000, VisitChargeRelation: places.AddOn}
	record := emptyDraftSession()
	record.Mode = mode
	return r, &readStore{record: record}
}

func quantities(participant string, options ...planning.DraftOption) planning.DraftEditSelection {
	return planning.DraftEditSelection{ParticipantID: participant, Options: options}
}

func units(option string, quantity int64) planning.DraftOption {
	return planning.DraftOption{OptionID: option, Quantity: quantity}
}

func museum(selections ...planning.DraftEditSelection) planning.DraftEditRequest {
	return editOf(1, editDate(dec12, newStop("", "p001", 540, 630, selections...)))
}

// shownQuantities are the units of each option of the first stop.
func shownQuantities(itinerary []planning.ItineraryDayView) []int64 {
	var out []int64
	for _, selection := range itinerary[0].Stops[0].Selections {
		for _, option := range selection.Options {
			out = append(out, option.Quantity)
		}
	}
	return out
}

func requireIssue(t *testing.T, err error, pointer string) {
	t.Helper()
	var invalid *planning.InvalidInputError
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %v, want invalid input at %s", err, pointer)
	}
	if want := []planning.FieldIssue{{Pointer: pointer, Code: planning.IssueInvalid}}; !reflect.DeepEqual(invalid.Issues, want) {
		t.Errorf("issues = %+v, want %+v", invalid.Issues, want)
	}
}

// FEAT-006-T05.5-AC-01: submitted quantities are stored, shown and priced by
// the Agent Mode rules.
func TestReplaceDraftStoresSubmittedQuantities(t *testing.T) {
	r, store := agentEditRig(planning.AgentMode)

	got, err := replace(newEditor(r, store), museum(quantities(linh, units("p001-adm", 1), units("p001-d1", 2))))
	if err != nil {
		t.Fatal(err)
	}

	stored := store.edits[0].Draft.Itinerary[0].Stops[0].Selections[0].Options
	if want := []planning.DraftOption{units("p001-adm", 1), units("p001-d1", 2)}; !reflect.DeepEqual(stored, want) {
		t.Errorf("stored = %+v, want %+v", stored, want)
	}
	if shown := shownQuantities(got.Itinerary); !slices.Equal(shown, []int64{1, 2}) {
		t.Errorf("shown quantities = %v, want 1 and 2", shown)
	}
	if estimate := got.Evaluation.Participants[0].EstimateVnd; estimate != 100000 {
		t.Errorf("estimate = %d, want 100000", estimate)
	}
}

// FEAT-006-T05.5-AC-01 and AC-06: an option ID is one unit in Agent Mode, and a
// Manual Mode session shows no quantity.
func TestReplaceDraftShowsQuantitiesOnlyInAgentMode(t *testing.T) {
	for mode, want := range map[string][]int64{planning.AgentMode: {1, 1}, planning.ManualMode: {0, 0}} {
		t.Run(mode, func(t *testing.T) {
			r, store := agentEditRig(mode)

			got, err := replace(newEditor(r, store), museum(choose(linh, "p001-adm", "p001-d1")))
			if err != nil {
				t.Fatal(err)
			}

			if shown := shownQuantities(got.Itinerary); !slices.Equal(shown, want) {
				t.Errorf("shown quantities = %v, want %v", shown, want)
			}
		})
	}
}

// FEAT-006-T05.5-AC-02: a stored draft is evaluated by the rules of its mode.
func TestEvaluateAgentDraftByAgentRules(t *testing.T) {
	for name, tc := range map[string]struct {
		mode    string
		options []planning.DraftEditSelection
		codes   []string
		total   planning.Vnd
	}{
		"agent, add-on only":   {planning.AgentMode, []planning.DraftEditSelection{choose(linh, "p001-d1")}, []string{"agentAdmissionRequired"}, 0},
		"agent, no selection":  {planning.AgentMode, nil, []string{"agentSelectionRequired", "agentAdmissionRequired"}, 0},
		"manual, no selection": {planning.ManualMode, nil, nil, 60000},
	} {
		t.Run(name, func(t *testing.T) {
			r, store := agentEditRig(tc.mode)
			sessions := newEditor(r, store)
			if _, err := replace(sessions, museum(tc.options...)); err != nil {
				t.Fatal(err)
			}

			got, err := sessions.Get(context.Background(), linhActor, sessionID, planning.English)
			if err != nil {
				t.Fatal(err)
			}

			var codes []string
			for _, code := range violationCodes(*got.Evaluation) {
				if code == "visitChargeUnresolved" || code == "agentSelectionRequired" || code == "agentAdmissionRequired" {
					codes = append(codes, code)
				}
			}
			if !slices.Equal(codes, tc.codes) || got.Evaluation.TotalVnd != tc.total {
				t.Errorf("codes = %v total %d, want %v total %d", codes, got.Evaluation.TotalVnd, tc.codes, tc.total)
			}
		})
	}
}

// FEAT-006-T05.5-AC-03: quantities belong to Agent Mode, an option is named
// once across both forms, and no amount passes the public limit.
func TestReplaceDraftRefusesUnacceptableQuantities(t *testing.T) {
	const at = "/itinerary/0/stops/0/selections"
	for name, tc := range map[string]struct {
		mode    string
		request planning.DraftEditRequest
		pointer string
	}{
		"options in Manual Mode":    {planning.ManualMode, museum(quantities(linh, units("p001-d1", 1))), at + "/0/options"},
		"repeated across forms":     {planning.AgentMode, museum(choose(linh, "p001-d1"), quantities(linh, units("p001-d1", 2))), at + "/1/options/0/optionId"},
		"a product above the limit": {planning.AgentMode, museum(quantities(linh, units("p001-adm", 1), units("p001-d1", largestAmount))), at + "/0/options/1/quantity"},
		"a sum above the limit": {planning.AgentMode, editOf(1, editDate(dec12,
			newStop("", "p001", 540, 630, quantities(linh, units("p001-adm", 1), units("p001-d1", 300_000_000_000))),
			newStop("", "p001", 660, 720, quantities(linh, units("p001-adm", 1), units("p001-d1", 400_000_000_000))))), "/itinerary/0/stops/1/selections/0/options/1/quantity"},
	} {
		t.Run(name, func(t *testing.T) {
			r, store := agentEditRig(tc.mode)

			_, err := replace(newEditor(r, store), tc.request)

			requireIssue(t, err, tc.pointer)
			if len(store.edits) != 0 {
				t.Errorf("edits = %+v, want nothing written", store.edits)
			}
		})
	}
}

// FEAT-006-T05.5-AC-01: the current draft of a stale write shows its
// quantities too.
func TestReplaceDraftReportsQuantitiesWithAStaleRevision(t *testing.T) {
	store := &readStore{record: agentDraftSession()}

	_, err := replace(newEditor(newRig(), store), editOf(1))

	var stale *planning.StaleRevisionError
	if !errors.As(err, &stale) {
		t.Fatalf("err = %v, want a StaleRevisionError", err)
	}
	if shown := shownQuantities(stale.Itinerary); !slices.Equal(shown, []int64{2}) {
		t.Errorf("shown quantities = %v, want 2", shown)
	}
}
