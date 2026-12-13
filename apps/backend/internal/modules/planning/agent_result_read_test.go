package planning_test

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// resultRuns is a run lookup and its stored row under controlled access.
type resultRuns struct {
	run  planning.AgentAdmissionResult
	kept planning.AgentKeptProposal
}

func (r *resultRuns) FindAgentRun(context.Context, string, string, string) (planning.AgentAdmissionResult, error) {
	return r.run, nil
}

func (r *resultRuns) FindAgentProposal(context.Context, string, string, string) (planning.AgentKeptProposal, error) {
	return r.kept, nil
}

// resultPlaces is a pinned release with two places, whose second one the active
// release no longer holds.
type resultPlaces struct{}

func (resultPlaces) ReadRelease(_ context.Context, _ string, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	english := func(text string) *string { return &text }
	held := places.PlanningFactsResult{Places: map[string]places.PlanningPlace{}, Options: map[string]places.PlanningOption{}}
	all := map[string]places.PlanningPlace{
		"p001": {ID: "p001", NameVI: "Công viên", NameEN: english("Park"), Outdoor: true},
		"p002": {ID: "p002", NameVI: "Bảo tàng", NameEN: english("Museum")},
	}
	for _, id := range request.PlaceIDs {
		if place, found := all[id]; found {
			held.Places[id] = place
		}
	}
	options := map[string]places.PlanningOption{
		"p001-m1": {ID: "p001-m1", PlaceID: "p001", Name: "Vé", PriceVND: 30_000, VisitChargeRelation: places.CoversVisit},
		"p002-m2": {ID: "p002-m2", PlaceID: "p002", Name: "Gửi xe", PriceVND: 5_000, VisitChargeRelation: places.AddOn},
	}
	for _, id := range request.OptionIDs {
		if option, found := options[id]; found {
			held.Options[id] = option
		}
	}
	return held, nil
}

// ReadForDisplay holds the requested place and option of p001 only, as an
// active release that dropped the museum and its option would.
func (resultPlaces) ReadForDisplay(_ context.Context, request places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	held := places.PlanningFactsResult{Places: map[string]places.PlanningPlace{}, Options: map[string]places.PlanningOption{}}
	if slices.Contains(request.PlaceIDs, "p001") {
		held.Places["p001"] = places.PlanningPlace{ID: "p001"}
	}
	if slices.Contains(request.OptionIDs, "p001-m1") {
		held.Options["p001-m1"] = places.PlanningOption{ID: "p001-m1", PlaceID: "p001"}
	}
	return held, nil
}

type resultGroup struct{}

func (resultGroup) Read(context.Context, planning.Actor, string) (planning.GroupInputs, error) {
	return planning.GroupInputs{Members: []planning.GroupMember{
		{AccountID: linh, DisplayName: "Linh", Eligible: true}, {AccountID: minh, DisplayName: "Minh", Eligible: true},
	}}, nil
}

func stopIndexOf(index int) *int { return &index }

// offeredData is an invalid result of two stops, listed out of date order.
func offeredData() planning.AgentStageData {
	revision := int64(1)
	chosen := func(ref, option string, quantity int64) planning.AgentDraftSelection {
		return planning.AgentDraftSelection{Ref: ref, Options: []planning.DraftOption{{OptionID: option, Quantity: quantity}}}
	}
	amount := func(value planning.Vnd) *planning.Vnd { return &value }
	cost := func(index int, ref string, visit, addOns, total planning.Vnd) planning.AgentResultStopCost {
		return planning.AgentResultStopCost{StopIndex: index, Costs: []planning.AgentResultCost{
			{Ref: ref, VisitChargeVnd: amount(visit), AddOnsVnd: addOns, TotalVnd: amount(total)}}}
	}
	return planning.AgentStageData{
		Result: &planning.AgentAvailableResult[planning.AgentStageResult]{SelectionRevision: &revision,
			Value: planning.AgentStageResult{Validation: "invalid", PlaceIDs: []string{"p002", "p001"},
				Projection: &planning.AgentResultProjection{CheckOrder: 1, ReleaseID: "release-1",
					Stops: []planning.AgentCheckedStop{
						{Date: "2026-12-13", Place: "p002", StartMinute: 600, EndMinute: 660,
							Selections: []planning.AgentDraftSelection{chosen("traveler-1", "p002-m2", 1)}},
						{Date: "2026-12-12", Place: "p001", StartMinute: 540, EndMinute: 630,
							Selections: []planning.AgentDraftSelection{chosen("traveler-1", "p001-m1", 2), chosen("traveler-2", "p001-m1", 1)}},
					},
					Spending: &planning.AgentResultSpending{TotalVnd: 95_000,
						Participants: []planning.AgentResultEstimate{
							{Ref: "traveler-1", EstimateVnd: 65_000, Complete: true},
							{Ref: "traveler-2", EstimateVnd: 30_000, Complete: true, ExceedsApplicableCap: true},
						},
						Stops: []planning.AgentResultStopCost{
							cost(0, "traveler-1", 0, 5_000, 5_000), cost(1, "traveler-2", 30_000, 0, 30_000)},
					},
					Violations: []planning.AgentResultViolation{
						{Code: "travelGap", StopIndex: stopIndexOf(0), Date: "2026-12-13"},
						{Code: "participantCapExceeded", Ref: "traveler-2"},
						{Code: "optionWrongPlace", StopIndex: stopIndexOf(1), Item: "p002-m2", Date: "2026-12-12", CivilDate: "2026-12-13"},
					},
					Warnings: []planning.AgentResultWarning{{Code: "forecastUnavailable", StopIndex: stopIndexOf(1), Date: "2026-12-12"}},
				}}},
		Published: &planning.AgentResultPublication{SelectionRevision: 1, ResultRevision: 9},
	}
}

func resultReader(t *testing.T, data planning.AgentStageData, group bool) planning.AgentResults {
	t.Helper()
	revision := int64(1)
	session := linhSession()
	session.Mode, session.CreatorID, session.CreatorDisplayName = planning.AgentMode, linh, "Linh alone"
	session.GroupID = nil
	if group {
		id := "group-1"
		session.GroupID = &id
	}
	run := planning.AgentAdmissionResult{RunID: proposalRunID, SelectionRevision: &revision, ResultValidation: "invalid"}
	runs := &resultRuns{run: run, kept: planning.AgentKeptProposal{InputRevision: 2, ReleaseID: "release-1", ReleaseVersion: "hcm-r1",
		InputSnapshot: proposalSnapshot(t), SelectionRevision: &revision,
		Checkpoint: encoded(t, planning.AgentStageCheckpoint{Version: 1, Stage: "generation", StageRevision: 3, Data: data})}}
	return planning.AgentResults{
		Runs:    planning.AgentSnapshots{Sessions: &readStore{record: session}, Groups: resultGroup{}, Runs: runs},
		Results: runs, Releases: resultPlaces{}, Display: resultPlaces{},
	}
}

func readResult(t *testing.T, reader planning.AgentResults) planning.AgentResultView {
	t.Helper()
	view, err := reader.Get(context.Background(), linhActor, sessionID, proposalRunID, planning.English)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

// FEAT-006-T06.6-AC-01: the offered result is projected with its stops,
// spending, violations and warnings tied by the same stop identities.
func TestAgentResultReadProjectsTheOfferedResult(t *testing.T) {
	view := readResult(t, resultReader(t, offeredData(), true))
	if view.RunID != proposalRunID || view.ResultRevision != 9 || view.InputRevision != 2 || view.SelectionRevision != 1 ||
		view.AppliedDraftRevision != nil || view.ReleaseVersion != "hcm-r1" || view.Validation != "invalid" {
		t.Fatalf("view = %+v", view)
	}
	if len(view.Itinerary) != 2 || view.Itinerary[0].Date.String() != "2026-12-12" || view.Itinerary[1].Date.String() != "2026-12-13" {
		t.Fatalf("itinerary = %+v", view.Itinerary)
	}
	park, museum := view.Itinerary[0].Stops[0], view.Itinerary[1].Stops[0]
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuid.MatchString(string(park.ID)) || !uuid.MatchString(string(museum.ID)) || park.ID == museum.ID {
		t.Fatalf("stop IDs = %q, %q", park.ID, museum.ID)
	}
	english := "Park"
	if want := (planning.PlaceView{ID: "p001", NameVI: "Công viên", NameEN: &english, Outdoor: true, Available: true}); !reflect.DeepEqual(park.Place, want) {
		t.Errorf("park = %+v", park.Place)
	}
	if museum.Place.Available || museum.Place.NameVI != "Bảo tàng" || park.StartMinute != 540 || park.EndMinute != 630 {
		t.Errorf("stops = %+v, %+v", park, museum)
	}
	price, relation := planning.Vnd(30_000), "coversVisit"
	ticket := func(quantity int64) []planning.SelectedOptionView {
		return []planning.SelectedOptionView{{ID: "p001-m1", Name: "Vé", Quantity: quantity, PriceVnd: &price, VisitChargeRelation: &relation, Available: true}}
	}
	if want := []planning.SelectionView{{ParticipantID: linh, Options: ticket(2)}, {ParticipantID: minh, Options: ticket(1)}}; !reflect.DeepEqual(park.Selections, want) {
		t.Errorf("selections = %+v", park.Selections)
	}

	// An option the active release dropped keeps the name and price it was
	// checked with, and says it is no longer available.
	parking, addOn, relationOfAddOn := museum.Selections[0].Options[0], planning.Vnd(5_000), "addOn"
	if want := (planning.SelectedOptionView{ID: "p002-m2", Name: "Gửi xe", Quantity: 1, PriceVnd: &addOn,
		VisitChargeRelation: &relationOfAddOn, Available: false}); !reflect.DeepEqual(parking, want) {
		t.Errorf("dropped option = %+v", parking)
	}

	spending := view.Spending
	if spending == nil || spending.TotalVnd != 95_000 || len(spending.Participants) != 2 || len(spending.Stops) != 2 {
		t.Fatalf("spending = %+v", spending)
	}
	if want := (planning.ParticipantEstimate{ParticipantID: minh, DisplayName: "Minh", EstimateVnd: 30_000, Complete: true,
		ExceedsApplicableCap: true}); spending.Participants[1] != want || spending.Participants[0].DisplayName != "Linh" {
		t.Errorf("participants = %+v", spending.Participants)
	}
	// Costs follow the itinerary and name its stops.
	if spending.Stops[0].StopID != park.ID || spending.Stops[1].StopID != museum.ID ||
		spending.Stops[0].Costs[0].ParticipantID != minh || *spending.Stops[1].Costs[0].TotalVnd != 5_000 {
		t.Errorf("stop costs = %+v", spending.Stops)
	}

	if len(view.Violations) != 3 || len(view.Warnings) != 1 {
		t.Fatalf("violations = %+v, warnings = %+v", view.Violations, view.Warnings)
	}
	gap, capped, wrong, warning := view.Violations[0], view.Violations[1], view.Violations[2], view.Warnings[0]
	if gap.StopID != museum.ID || !strings.Contains(gap.Message, "Museum") || gap.Date.String() != "2026-12-13" {
		t.Errorf("travel gap = %+v", gap)
	}
	if capped.ParticipantID != minh || capped.StopID != "" || capped.Message == "" {
		t.Errorf("cap = %+v", capped)
	}
	if wrong.StopID != park.ID || wrong.OptionID != "p002-m2" || wrong.CivilDate.String() != "2026-12-13" ||
		!strings.Contains(wrong.Message, "Gửi xe") {
		t.Errorf("wrong place = %+v", wrong)
	}
	if warning.StopID != park.ID || warning.Date.String() != "2026-12-12" || !strings.Contains(warning.Message, "Park") {
		t.Errorf("warning = %+v", warning)
	}

	// The same result reads the same, and another result has other identities.
	if again := readResult(t, resultReader(t, offeredData(), true)); !reflect.DeepEqual(again, view) {
		t.Errorf("a second read differs: %+v", again)
	}
	later := offeredData()
	later.Published.ResultRevision = 10
	if other := readResult(t, resultReader(t, later, true)); other.Itinerary[0].Stops[0].ID == park.ID {
		t.Error("another result reused a stop identity")
	}
	alone := readResult(t, resultReader(t, offeredData(), false))
	if alone.Spending.Participants[0].DisplayName != "Linh alone" {
		t.Errorf("individual trip names = %+v", alone.Spending.Participants)
	}
}

// FEAT-006-T06.6-AC-02 and AC-03: an unchecked preview has no spending, and a
// checkpoint that offers nothing is not a result.
func TestAgentResultReadRefusesWhatIsNotOffered(t *testing.T) {
	preview := offeredData()
	preview.Result.Value.Validation, preview.Result.Value.Projection.Spending = "unchecked", nil
	preview.Result.Value.Projection.Violations, preview.Result.Value.Projection.Warnings = nil, nil
	view := readResult(t, resultReader(t, preview, true))
	if view.Validation != "unchecked" || view.Spending != nil || len(view.Violations) != 0 || len(view.Itinerary) != 2 {
		t.Errorf("preview = %+v", view)
	}

	for name, change := range map[string]func(*planning.AgentStageData){
		"not published":     func(d *planning.AgentStageData) { d.Published = nil },
		"no result":         func(d *planning.AgentStageData) { d.Result, d.Published = nil, nil },
		"another selection": func(d *planning.AgentStageData) { d.Published.SelectionRevision = 2 },
		"no stops kept":     func(d *planning.AgentStageData) { d.Result.Value.Projection = nil },
	} {
		data := offeredData()
		change(&data)
		_, err := resultReader(t, data, true).Get(context.Background(), linhActor, sessionID, proposalRunID, planning.English)
		if !errors.Is(err, planning.ErrAgentResultUnavailable) {
			t.Errorf("%s: %v", name, err)
		}
	}

	stranger := offeredData()
	stranger.Result.Value.Projection.Stops[0].Selections[0].Ref = "traveler-9"
	view, err := resultReader(t, stranger, true).Get(context.Background(), linhActor, sessionID, proposalRunID, planning.English)
	if err == nil || errors.Is(err, planning.ErrAgentResultUnavailable) || strings.Contains(err.Error(), "traveler-9") || view.Itinerary != nil {
		t.Errorf("a traveler outside the run = %+v, %v", view, err)
	}
}

// FEAT-006-T06.6-AC-01 and AC-02: the run offers the published result of its
// selection, and only a checked invalid one of the current workspace can be
// adopted.
func TestAgentRunOffersThePublishedResult(t *testing.T) {
	applied := int64(4)
	for name, tc := range map[string]struct {
		change               func(*planning.AgentAdmissionResult, *planning.AgentStageData)
		available, adoptable bool
	}{
		"invalid": {nil, true, true},
		"valid": {func(_ *planning.AgentAdmissionResult, d *planning.AgentStageData) {
			d.Result.Value.Validation = "valid"
		}, true, false},
		"unchecked": {func(_ *planning.AgentAdmissionResult, d *planning.AgentStageData) {
			d.Result.Value.Validation = "unchecked"
		}, true, false},
		"applied": {func(_ *planning.AgentAdmissionResult, d *planning.AgentStageData) {
			d.Published.AppliedDraftRevision = &applied
		}, true, false},
		"past workspace": {func(r *planning.AgentAdmissionResult, _ *planning.AgentStageData) { r.CurrentWorkspace = false }, true, false},
		"not published":  {func(_ *planning.AgentAdmissionResult, d *planning.AgentStageData) { d.Published = nil }, false, false},
		"revised selection": {func(r *planning.AgentAdmissionResult, _ *planning.AgentStageData) {
			next := int64(2)
			r.SelectionRevision = &next
		}, false, false},
	} {
		revision := int64(1)
		run := planning.AgentAdmissionResult{SelectionRevision: &revision, CurrentWorkspace: true}
		data := offeredData()
		if tc.change != nil {
			tc.change(&run, &data)
		}
		run.Offer(data)
		if run.ResultAvailable() != tc.available || run.ResultAdoptable() != tc.adoptable {
			t.Errorf("%s: available %t, adoptable %t", name, run.ResultAvailable(), run.ResultAdoptable())
		}
	}
}
