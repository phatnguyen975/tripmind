package planning_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	anID  = "acct-an"
	baoID = "acct-bao"
)

func changeInputs(s planning.Sessions, actor planning.Actor, change planning.InputsChange) (planning.Session, error) {
	return s.ChangeInputs(context.Background(), actor, sessionID, change)
}

func newChanger(r *rig, store *readStore, choices *sessionChoices) planning.Sessions {
	sessions := newSessions(r, store, choices)
	sessions.NewStopID = sequentialIDs()
	return sessions
}

func daysChange(revision int64, days ...planning.DayInput) planning.InputsChange {
	return planning.InputsChange{InputRevision: revision, HasDays: true, Days: days, Language: planning.English}
}

func participantsChange(revision int64, ids ...string) planning.InputsChange {
	return planning.InputsChange{InputRevision: revision, HasParticipants: true, ParticipantIDs: ids, Language: planning.English}
}

// groupMembers makes Linh, Minh and An members of the rig's group, each eligible
// unless named in ineligible.
func groupMembers(r *rig, ineligible ...string) {
	r.groups.inputs.Members = nil
	for _, member := range []planning.GroupMember{{AccountID: linh, DisplayName: "Linh"}, {AccountID: minh, DisplayName: "Minh"}, {AccountID: anID, DisplayName: "An"}} {
		member.Eligible = !slices.Contains(ineligible, member.AccountID)
		r.groups.inputs.Members = append(r.groups.inputs.Members, member)
	}
}

// groupSessionOf is an open group session of "Saigon Weekend" that the creator
// started with the given participants, a stop at p002 on 2026-12-12 and a
// draft revision of 5. Linh organizes the group, so the members are Linh, Minh
// and An; those named in unavailable cannot be selected.
func groupSessionOf(creator, name string, participants []string, unavailable ...string) (planning.SessionRecord, *sessionChoices) {
	groupID := saigonWeekend
	record := linhSession()
	record.CreatorID, record.CreatorDisplayName, record.GroupID = creator, name, &groupID
	record.Request.IndividualBudgetVnd, record.Request.ParticipantIDs = nil, participants
	record.Draft = planning.DraftDocument{V: 1, Itinerary: []planning.DraftDate{{Date: "2026-12-12", Stops: []planning.DraftStop{
		{StopID: "s1", PlaceID: "p002", StartMinute: 540, EndMinute: 630, Selections: []planning.DraftSelection{
			{ParticipantID: minh, OptionIDs: []string{"p002-m2"}},
		}},
	}}}}
	choices := &sessionChoices{choices: planning.GroupChoices{GroupID: groupID, Name: "Saigon Weekend"}}
	for _, member := range []planning.GroupChoice{{AccountID: linh, DisplayName: "Linh", IsOrganizer: true}, {AccountID: minh, DisplayName: "Minh"}, {AccountID: anID, DisplayName: "An"}} {
		if slices.Contains(unavailable, member.AccountID) {
			choices.choices.Unavailable = append(choices.choices.Unavailable, member)
		} else {
			choices.choices.Eligible = append(choices.choices.Eligible, member)
		}
	}
	return record, choices
}

func groupRig() *rig {
	r := newRig()
	r.releases.result = withP002M2(r.releases.result)
	groupMembers(r)
	return r
}

func invalidInput(t *testing.T, err error) []planning.FieldIssue {
	t.Helper()
	var invalid *planning.InvalidInputError
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %v, want an InvalidInputError", err)
	}
	return invalid.Issues
}

func pointers(issues []planning.FieldIssue) []string {
	var out []string
	for _, issue := range issues {
		out = append(out, issue.Pointer)
	}
	return out
}

func participantIDsOf(session planning.Session) []string {
	var out []string
	for _, participant := range session.Participants {
		out = append(out, string(participant.ID))
	}
	return out
}

// FEAT-004-T04.9-AC-01: shortening the trip keeps the stop on the dropped date,
// the evaluation reports it, and the change is stored with its inputs event
// and the violation codes of the new revision pair, without rewriting the draft.
func TestChangeInputsKeepsStopsOnDatesNoLongerInTheTrip(t *testing.T) {
	record := linhSession()
	record.Draft.Itinerary = append(record.Draft.Itinerary, planning.DraftDate{Date: "2026-12-13", Stops: []planning.DraftStop{
		{StopID: "s3", PlaceID: "p001", StartMinute: 540, EndMinute: 630, Selections: []planning.DraftSelection{}},
	}})
	store := &readStore{record: record}

	got, err := changeInputs(newChanger(newRig(), store, nil), linhActor, daysChange(2, opens(dec12, 480, 1260)))
	if err != nil {
		t.Fatal(err)
	}

	if got.InputRevision != 3 || got.DraftRevision != 5 || len(got.Days) != 1 || got.Days[0].Date != dec12 {
		t.Errorf("session = revisions %d/%d, days %+v; want input revision 3, draft revision 5 and one date", got.InputRevision, got.DraftRevision, got.Days)
	}
	if len(got.Itinerary) != 2 || got.Itinerary[1].Date != dec13 || len(got.Itinerary[1].Stops) != 1 {
		t.Errorf("itinerary = %+v, want the stop on 2026-12-13 kept", got.Itinerary)
	}
	if got.EvaluationStatus != planning.EvaluationAvailable || got.Evaluation == nil || count(violationCodes(*got.Evaluation), "outsideTripDates") != 1 || got.Evaluation.Saveable {
		t.Fatalf("evaluation = %+v, want one outsideTripDates violation and no Save", got.Evaluation)
	}
	if len(store.edits) != 1 {
		t.Fatalf("edits = %+v, want one", store.edits)
	}
	edit := nthEdit(t, store, 0)
	if edit.Basis != planning.InputBasis || edit.ExpectedRevision != 2 || edit.ExpectedDraftRevision != 5 || !edit.AdvanceInput || edit.AdvanceDraft || edit.Draft != nil ||
		edit.Event != planning.EventInputsChanged || !edit.At.Equal(readNow()) || edit.SessionID != sessionID || edit.CreatorID != linh {
		t.Errorf("edit = %+v, want an inputs change based on revisions 2 and 5 that leaves the draft alone", edit)
	}
	wantRequest := record.Request
	wantRequest.Days = []planning.DayDocument{{Date: "2026-12-12", OpensAtMinute: 480, ClosesAtMinute: 1260}}
	if edit.Request == nil || !reflect.DeepEqual(*edit.Request, wantRequest) {
		t.Errorf("request = %+v, want %+v", edit.Request, wantRequest)
	}
	if !slices.Contains(edit.ViolationCodes, "outsideTripDates") {
		t.Errorf("violation codes = %v, want outsideTripDates", edit.ViolationCodes)
	}
}

// FEAT-004-T04.9-AC-02: the creator may deselect themselves. They stay the
// creator, drop out of the participants and the evaluation, and the removal
// advances the draft revision.
func TestChangeInputsLetsTheCreatorDeselectThemselves(t *testing.T) {
	r := groupRig()
	record, choices := groupSessionOf(minh, "Minh", []string{linh, minh, anID})
	store := &readStore{record: record}

	got, err := changeInputs(newChanger(r, store, choices), minhActor, participantsChange(2, linh, anID))
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{linh, anID}; !reflect.DeepEqual(participantIDsOf(got), want) {
		t.Errorf("participants = %v, want %v", participantIDsOf(got), want)
	}
	for _, participant := range got.Participants {
		if participant.IsCreator {
			t.Errorf("participant %+v is the creator, want none: Minh is no longer a participant", participant)
		}
	}
	if got.Evaluation == nil {
		t.Fatal("no evaluation")
	}
	for _, estimate := range got.Evaluation.Participants {
		if estimate.ParticipantID == minh {
			t.Errorf("evaluation lists an estimate for Minh: %+v", estimate)
		}
	}
	if got.InputRevision != 3 || got.DraftRevision != 6 {
		t.Errorf("revisions = %d/%d, want 3/6", got.InputRevision, got.DraftRevision)
	}
	edit := nthEdit(t, store, 0)
	if edit.Request == nil || !reflect.DeepEqual(edit.Request.ParticipantIDs, []string{linh, anID}) || edit.CreatorID != minh {
		t.Errorf("edit = %+v, want the participants Linh and An for Minh's session", edit)
	}
}

// FEAT-004-T04.9-AC-03: a selection that is empty, names someone who is not an
// eligible member of the group, or repeats someone is refused with the pointer
// of the item, and nothing is written. Members who are selected already are not
// rechecked, and the inputs of the other scope are refused too.
func TestChangeInputsRefusesAnInvalidParticipantSelection(t *testing.T) {
	twentyOne := make([]string, 21)
	for i := range twentyOne {
		twentyOne[i] = linh
	}
	for name, tc := range map[string]struct {
		change planning.InputsChange
		want   []string
	}{
		"no one":         {participantsChange(2), []string{"/participantIds"}},
		"Linh and Bao":   {participantsChange(2, linh, baoID), []string{"/participantIds/1"}},
		"Linh and An":    {participantsChange(2, linh, anID), []string{"/participantIds/1"}},
		"Linh and Linh":  {participantsChange(2, linh, linh), []string{"/participantIds/1"}},
		"too many":       {participantsChange(2, twentyOne...), []string{"/participantIds"}},
		"a budget":       {planning.InputsChange{InputRevision: 2, IndividualBudgetVnd: ptr(int64(500_000))}, []string{"/individualBudgetVnd"}},
		"both problems":  {planning.InputsChange{InputRevision: 2, HasParticipants: true, ParticipantIDs: []string{baoID}, IndividualBudgetVnd: ptr(int64(500_000))}, []string{"/individualBudgetVnd", "/participantIds/0"}},
		"transport once": {planning.InputsChange{InputRevision: 2, Issues: []planning.FieldIssue{{Pointer: "/participantIds/0", Code: planning.IssueInvalid}}, HasParticipants: true, ParticipantIDs: []string{linh}}, []string{"/participantIds/0"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := groupRig()
			record, choices := groupSessionOf(linh, "Linh", []string{linh, minh}, anID)
			store := &readStore{record: record}

			_, err := changeInputs(newChanger(r, store, choices), linhActor, tc.change)

			got := invalidInput(t, err)
			slices.Sort(tc.want)
			if g := pointers(got); !slices.Equal(sortedCopy(g), tc.want) {
				t.Errorf("pointers = %v, want %v", g, tc.want)
			}
			for _, issue := range got {
				if issue.Code != planning.IssueInvalid {
					t.Errorf("issue %+v, want code invalid", issue)
				}
			}
			if len(store.edits) != 0 {
				t.Errorf("edits = %+v, want nothing written", store.edits)
			}
		})
	}

	t.Run("participants of an individual trip", func(t *testing.T) {
		store := &readStore{record: linhSession()}
		_, err := changeInputs(newChanger(newRig(), store, nil), linhActor, participantsChange(2, linh))
		if got := invalidInput(t, err); !reflect.DeepEqual(got, []planning.FieldIssue{{Pointer: "/participantIds", Code: planning.IssueInvalid}}) || len(store.edits) != 0 {
			t.Errorf("issues = %+v, edits = %+v; want /participantIds invalid and nothing written", got, store.edits)
		}
	})
}

// nthEdit is the nth write the store received, and fails the test when there
// were fewer.
func nthEdit(t *testing.T, store *readStore, n int) planning.SessionEdit {
	t.Helper()
	if len(store.edits) <= n {
		t.Fatalf("the store received %d writes, want at least %d", len(store.edits), n+1)
	}
	return store.edits[n]
}

func sortedCopy(items []string) []string {
	out := slices.Clone(items)
	slices.Sort(out)
	return out
}

// FEAT-004-T04.9-AC-04: removing a participant removes their selections and
// advances the draft revision, even when they had none. Adding them again gives
// them no selections, so the evaluation charges the default visit charge.
func TestChangeInputsDiscardsTheSelectionsOfARemovedParticipant(t *testing.T) {
	r := groupRig()
	record, choices := groupSessionOf(linh, "Linh", []string{linh, minh})
	store := &readStore{record: record}
	sessions := newChanger(r, store, choices)

	got, err := changeInputs(sessions, linhActor, participantsChange(2, linh))
	if err != nil {
		t.Fatal(err)
	}
	if got.DraftRevision != 6 || len(got.Itinerary) != 1 || len(got.Itinerary[0].Stops[0].Selections) != 0 {
		t.Fatalf("after the removal: draft revision %d, itinerary %+v; want revision 6 and no selections", got.DraftRevision, got.Itinerary)
	}
	edit := nthEdit(t, store, 0)
	if !edit.AdvanceDraft || edit.Draft == nil || edit.ExpectedDraftRevision != 5 || len(edit.Draft.Itinerary[0].Stops[0].Selections) != 0 {
		t.Errorf("edit = %+v, want a rewritten draft without Minh's selections, based on draft revision 5", edit)
	}

	got, err = changeInputs(sessions, linhActor, participantsChange(3, linh, minh))
	if err != nil {
		t.Fatal(err)
	}
	if got.DraftRevision != 6 || len(got.Itinerary[0].Stops[0].Selections) != 0 {
		t.Errorf("after the return: draft revision %d, selections %+v; want revision 6 and none", got.DraftRevision, got.Itinerary[0].Stops[0].Selections)
	}
	if nthEdit(t, store, 1).Draft != nil || nthEdit(t, store, 1).AdvanceDraft {
		t.Errorf("edit = %+v, want an addition to leave the draft alone", nthEdit(t, store, 1))
	}
	if got.Evaluation == nil || len(got.Evaluation.Stops) == 0 {
		t.Fatalf("evaluation = %+v, want the cost of the stop", got.Evaluation)
	}
	for _, cost := range got.Evaluation.Stops[0].Costs {
		if cost.ParticipantID == minh && (cost.VisitChargeVnd == nil || *cost.VisitChargeVnd != 60000) {
			t.Errorf("Minh's visit charge = %v, want the default 60,000", cost.VisitChargeVnd)
		}
	}

	// A participant who had no selections still advances the draft revision when removed.
	record, choices = groupSessionOf(linh, "Linh", []string{linh, minh, anID})
	store = &readStore{record: record}
	if _, err := changeInputs(newChanger(r, store, choices), linhActor, participantsChange(2, linh, minh)); err != nil {
		t.Fatal(err)
	}
	if edit := nthEdit(t, store, 0); !edit.AdvanceDraft || edit.Draft == nil {
		t.Errorf("edit = %+v, want a removal with no selections to advance the draft revision as well", edit)
	}
}

// The group's order, not the request's, orders the participants.
func TestChangeInputsOrdersTheParticipantsLikeTheGroup(t *testing.T) {
	r := groupRig()
	record, choices := groupSessionOf(linh, "Linh", []string{linh})
	store := &readStore{record: record}

	got, err := changeInputs(newChanger(r, store, choices), linhActor, participantsChange(2, anID, minh, linh))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{linh, minh, anID}; !reflect.DeepEqual(participantIDsOf(got), want) || !reflect.DeepEqual(nthEdit(t, store, 0).Request.ParticipantIDs, want) {
		t.Errorf("participants = %v, stored %v, want %v", participantIDsOf(got), nthEdit(t, store, 0).Request.ParticipantIDs, want)
	}
}

// FEAT-004-T04.9-AC-05: a participant who became ineligible stays selected, is
// not rechecked by a change of the window, and is reported by the evaluation
// until removed.
func TestChangeInputsDoesNotRecheckSelectedMembersButTheEvaluationReportsThem(t *testing.T) {
	r := groupRig()
	groupMembers(r, anID)
	record, choices := groupSessionOf(linh, "Linh", []string{linh, minh, anID}, anID)
	store := &readStore{record: record}
	sessions := newChanger(r, store, choices)

	got, err := changeInputs(sessions, linhActor, daysChange(2, opens(dec12, 9*60, 20*60), opens(dec13, 480, 1260)))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{linh, minh, anID}; !reflect.DeepEqual(participantIDsOf(got), want) {
		t.Errorf("participants = %v, want An kept", participantIDsOf(got))
	}
	if got.Choices == nil || len(got.Choices.Unavailable) != 1 || got.Choices.Unavailable[0].AccountID != anID {
		t.Errorf("choices = %+v, want An among the unavailable members", got.Choices)
	}
	if got.Evaluation == nil {
		t.Fatal("no evaluation")
	}
	var found []planning.ExplainedViolation
	for _, violation := range got.Evaluation.Violations {
		if violation.Code == "participantIneligible" {
			found = append(found, violation)
		}
	}
	if len(found) != 1 || found[0].ParticipantID != anID || got.Evaluation.Saveable {
		t.Fatalf("violations = %+v, saveable %v; want one participantIneligible naming An and no Save", got.Evaluation.Violations, got.Evaluation.Saveable)
	}

	got, err = changeInputs(sessions, linhActor, participantsChange(3, linh, minh))
	if err != nil || got.Evaluation == nil {
		t.Fatalf("err = %v, evaluation = %v", err, got.Evaluation)
	}
	if count(violationCodes(*got.Evaluation), "participantIneligible") != 0 {
		t.Errorf("violations = %v, want none after An was removed", violationCodes(*got.Evaluation))
	}
}

// FEAT-004-T04.9-AC-06: the today and 365-day bounds apply only when the first
// date changes. Resending the stored first date after it has passed is
// accepted and the evaluation reports it.
func TestChangeInputsAppliesTheDateBoundsOnlyToANewFirstDate(t *testing.T) {
	later := at(2026, time.December, 13, 10, 0)

	t.Run("the stored first date is resent", func(t *testing.T) {
		store := &readStore{record: linhSession()}
		sessions := newChanger(newRig(), store, nil)
		sessions.Evaluator.Now = later

		got, err := changeInputs(sessions, linhActor, daysChange(2, opens(dec12, 9*60, 20*60), opens(dec13, 480, 1260)))
		if err != nil {
			t.Fatal(err)
		}
		if got.Evaluation == nil || count(violationCodes(*got.Evaluation), "tripDatePast") != 1 {
			t.Errorf("violations = %v, want tripDatePast", got.Evaluation)
		}
	})

	for name, tc := range map[string]struct {
		first planning.LocalDate
		ok    bool
	}{
		"a first date before today":        {dec12, false},
		"today":                            {day(2026, time.December, 13), true},
		"the last day within 365":          {day(2027, time.December, 13), true},
		"one day past the 365-day horizon": {day(2027, time.December, 14), false},
	} {
		t.Run(name, func(t *testing.T) {
			record := linhSession()
			record.Request.Days = []planning.DayDocument{{Date: "2026-12-14", OpensAtMinute: 480, ClosesAtMinute: 1260}}
			store := &readStore{record: record}
			sessions := newChanger(newRig(), store, nil)
			sessions.Evaluator.Now = later

			_, err := changeInputs(sessions, linhActor, daysChange(2, opens(tc.first, 480, 1260)))

			if tc.ok {
				if err != nil {
					t.Fatalf("err = %v, want accepted", err)
				}
				return
			}
			if got := invalidInput(t, err); !reflect.DeepEqual(got, []planning.FieldIssue{{Pointer: "/days/0/date", Code: planning.IssueInvalid}}) || len(store.edits) != 0 {
				t.Errorf("issues = %+v, edits = %+v; want /days/0/date invalid and nothing written", got, store.edits)
			}
		})
	}
}

// Days are checked as at the start: 1 to 7 consecutive dates, each with a valid
// window, and nothing else is checked when only days are sent.
func TestChangeInputsChecksOnlyTheValuesSent(t *testing.T) {
	r := newRig()
	delete(r.releases.result.Places, "p017") // the stored starting place left the release
	store := &readStore{record: linhSession()}

	got, err := changeInputs(newChanger(r, store, nil), linhActor, daysChange(2, opens(dec12, 480, 1260)))
	if err != nil {
		t.Fatalf("err = %v, want the days accepted although the stored starting place left the release", err)
	}
	if got.Evaluation == nil || count(violationCodes(*got.Evaluation), "placeNotInRelease") == 0 {
		t.Errorf("violations = %v, want the evaluation to report the starting place", got.Evaluation)
	}

	eight := make([]planning.DayInput, 8)
	for i := range eight {
		eight[i] = opens(dec12.AddDays(i), 480, 1260)
	}
	for name, tc := range map[string]struct {
		change planning.InputsChange
		want   []string
	}{
		"no dates":                {planning.InputsChange{InputRevision: 2, HasDays: true}, []string{"/days"}},
		"eight dates":             {daysChange(2, eight...), []string{"/days"}},
		"a gap between dates":     {daysChange(2, opens(dec12, 480, 1260), opens(dec14, 480, 1260)), []string{"/days/1/date"}},
		"a window past 24 hours":  {daysChange(2, opens(dec12, 480, 2000)), []string{"/days/0/closesAtMinute"}},
		"a close before the open": {daysChange(2, opens(dec12, 600, 600)), []string{"/days/0/closesAtMinute"}},
		"a place outside":         {planning.InputsChange{InputRevision: 2, HasStartPlace: true, StartPlaceID: "p404"}, []string{"/startingPlaceId"}},
		"a malformed place":       {planning.InputsChange{InputRevision: 2, HasStartPlace: true, StartPlaceID: "P 1"}, []string{"/startingPlaceId"}},
		"a budget too small":      {planning.InputsChange{InputRevision: 2, IndividualBudgetVnd: ptr(int64(999))}, []string{"/individualBudgetVnd"}},
		"a budget too large":      {planning.InputsChange{InputRevision: 2, IndividualBudgetVnd: ptr(int64(1_000_000_001))}, []string{"/individualBudgetVnd"}},
	} {
		t.Run(name, func(t *testing.T) {
			store := &readStore{record: linhSession()}
			_, err := changeInputs(newChanger(newRig(), store, nil), linhActor, tc.change)
			if got := pointers(invalidInput(t, err)); !slices.Equal(got, tc.want) || len(store.edits) != 0 {
				t.Errorf("pointers = %v, edits = %+v; want %v and nothing written", got, store.edits, tc.want)
			}
		})
	}
}

// The starting place and the individual budget change the inputs and the
// evaluation, and a budget on its own leaves the draft alone.
func TestChangeInputsChangesTheStartingPlaceAndTheBudget(t *testing.T) {
	store := &readStore{record: linhSession()}
	sessions := newChanger(newRig(), store, nil)

	got, err := changeInputs(sessions, linhActor, planning.InputsChange{
		InputRevision: 2, HasStartPlace: true, StartPlaceID: "p001", IndividualBudgetVnd: ptr(int64(2_000_000)), Language: planning.English,
	})
	if err != nil {
		t.Fatal(err)
	}

	if got.StartingPlace.ID != "p001" || got.IndividualBudgetVnd == nil || *got.IndividualBudgetVnd != 2_000_000 ||
		got.Evaluation == nil || got.Evaluation.Budget == nil || got.Evaluation.Budget.AmountVnd != 2_000_000 {
		t.Errorf("session = starting place %+v, budget %v, evaluation %+v", got.StartingPlace, got.IndividualBudgetVnd, got.Evaluation)
	}
	edit := nthEdit(t, store, 0)
	if edit.Request.StartingPlaceID != "p001" || edit.Request.IndividualBudgetVnd == nil || *edit.Request.IndividualBudgetVnd != 2_000_000 || edit.Draft != nil || edit.AdvanceDraft {
		t.Errorf("edit = %+v, want the new place and budget and the draft untouched", edit)
	}
}

// FEAT-004-T04.9-AC-07: a closed session is refused before the revision, the
// revision before the release and the values, and a lost race is stale too.
func TestChangeInputsRefusesAClosedOrStaleSessionBeforeLookingAtTheValues(t *testing.T) {
	broken := daysChange(1, opens(dec12, 600, 600))
	broken.HasStartPlace, broken.StartPlaceID = true, "p001"

	t.Run("stale", func(t *testing.T) {
		r := newRig()
		r.releases.err = places.ErrUnavailable
		store := &readStore{record: linhSession()}

		_, err := changeInputs(newChanger(r, store, nil), linhActor, broken)

		var stale *planning.StaleRevisionError
		if !errors.As(err, &stale) || stale.InputRevision != 2 || stale.DraftRevision != 5 || len(stale.Itinerary) != 1 || len(store.edits) != 0 {
			t.Fatalf("err = %v (%+v), edits %+v; want a StaleRevisionError with revisions 2 and 5 and nothing written", err, stale, store.edits)
		}
	})

	t.Run("a closed session even with a stale revision", func(t *testing.T) {
		record := linhSession()
		record.State = planning.StateCancelled
		store := &readStore{record: record}

		_, err := changeInputs(newChanger(newRig(), store, nil), linhActor, broken)

		var closed *planning.SessionClosedError
		if !errors.As(err, &closed) || closed.State != planning.StateCancelled || len(store.edits) != 0 {
			t.Fatalf("err = %v, edits %+v; want a SessionClosedError for the cancelled session", err, store.edits)
		}
	})

	t.Run("a lost race on the input revision", func(t *testing.T) {
		winner := linhSession()
		winner.InputRevision = 3
		store := &readStore{record: linhSession(), race: &winner}

		_, err := changeInputs(newChanger(newRig(), store, nil), linhActor, daysChange(2, opens(dec12, 480, 1260)))

		var stale *planning.StaleRevisionError
		if !errors.As(err, &stale) || stale.InputRevision != 3 {
			t.Fatalf("err = %v, want a StaleRevisionError with the winner's input revision 3", err)
		}
	})

	t.Run("a draft edit between the read and the write", func(t *testing.T) {
		record := linhSession()
		store := &readStore{record: record}
		sessions := newChanger(newRig(), store, nil)
		store.beforeEdit = func(s *readStore) { s.record.DraftRevision++ }

		_, err := changeInputs(sessions, linhActor, daysChange(2, opens(dec12, 480, 1260)))

		var stale *planning.StaleRevisionError
		if !errors.As(err, &stale) || stale.DraftRevision != 6 || nthEdit(t, store, 0).ExpectedDraftRevision != 5 {
			t.Fatalf("err = %v, edits %+v; want a StaleRevisionError with draft revision 6, from a write that expected 5", err, store.edits)
		}
	})
}

// FEAT-004-T04.9-AC-07: with no active release a change that sends the
// starting place is unavailable, whatever else is wrong with it, and any other
// change is accepted without an evaluation.
func TestChangeInputsNeedsTheReleaseOnlyForTheStartingPlace(t *testing.T) {
	r := newRig()
	r.releases.err = places.ErrUnavailable

	t.Run("a starting place", func(t *testing.T) {
		for name, change := range map[string]planning.InputsChange{
			"with invalid days":      {InputRevision: 2, HasStartPlace: true, StartPlaceID: "p001", HasDays: true, Days: []planning.DayInput{opens(dec12, 600, 600)}, Language: planning.English},
			"with transport issues":  {InputRevision: 2, HasStartPlace: true, StartPlaceID: "p001", Issues: []planning.FieldIssue{{Pointer: "/days", Code: planning.IssueInvalid}}},
			"that cannot be decoded": {InputRevision: 2, HasStartPlace: true, Issues: []planning.FieldIssue{{Pointer: "/startingPlaceId", Code: planning.IssueInvalid}}},
		} {
			store := &readStore{record: linhSession()}
			_, err := changeInputs(newChanger(r, store, nil), linhActor, change)
			if !errors.Is(err, planning.ErrReleaseUnavailable) || len(store.edits) != 0 {
				t.Errorf("%s: err = %v, edits %+v; want ErrReleaseUnavailable and nothing written", name, err, store.edits)
			}
		}
	})

	t.Run("a window", func(t *testing.T) {
		store := &readStore{record: linhSession()}

		got, err := changeInputs(newChanger(r, store, nil), linhActor, daysChange(2, opens(dec12, 9*60, 20*60)))
		if err != nil {
			t.Fatal(err)
		}
		if got.EvaluationStatus != planning.EvaluationUnavailable || got.Evaluation != nil || got.InputRevision != 3 {
			t.Errorf("status %q, evaluation %v, input revision %d; want unavailable, none and 3", got.EvaluationStatus, got.Evaluation, got.InputRevision)
		}
		if edit := nthEdit(t, store, 0); len(edit.ViolationCodes) != 0 || edit.Event != planning.EventInputsChanged {
			t.Errorf("edit = %+v, want the inputs event and no violation codes", edit)
		}
	})
}

// Only the creator reaches a session, and an account that cannot plan is
// refused before any lookup.
func TestChangeInputsIsForTheCreatorOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		actor planning.Actor
		id    string
		want  error
		finds int
	}{
		"another member":      {minhActor, sessionID, planning.ErrSessionNotFound, 1},
		"a malformed id":      {linhActor, "s1", planning.ErrSessionNotFound, 0},
		"an administrator":    {planning.Actor{AccountID: "acct-admin", Role: "admin", Status: "active"}, sessionID, planning.ErrAccessDenied, 0},
		"a suspended account": {planning.Actor{AccountID: linh, Role: "member", Status: "suspended"}, sessionID, planning.ErrAccessDenied, 0},
	} {
		t.Run(name, func(t *testing.T) {
			store := &readStore{record: linhSession()}

			_, err := newChanger(newRig(), store, nil).ChangeInputs(context.Background(), tc.actor, tc.id, daysChange(2, opens(dec12, 480, 1260)))

			if !errors.Is(err, tc.want) || len(store.finds) != tc.finds || len(store.edits) != 0 {
				t.Errorf("err = %v, finds %v, edits %+v; want %v after %d lookups and nothing written", err, store.finds, store.edits, tc.want, tc.finds)
			}
		})
	}
}

// FEAT-004-T04.9-AC-05: a member who is selected already is not rechecked when
// the selection changes, so removing someone else keeps an ineligible member
// selected and reported.
func TestChangeInputsDoesNotRecheckAMemberWhoIsSelectedAlready(t *testing.T) {
	r := groupRig()
	groupMembers(r, anID)
	record, choices := groupSessionOf(linh, "Linh", []string{linh, minh, anID}, anID)
	store := &readStore{record: record}

	got, err := changeInputs(newChanger(r, store, choices), linhActor, participantsChange(2, linh, anID))
	if err != nil {
		t.Fatalf("err = %v, want the selection accepted although An is not eligible: An was selected already", err)
	}
	if want := []string{linh, anID}; !reflect.DeepEqual(participantIDsOf(got), want) {
		t.Errorf("participants = %v, want %v", participantIDsOf(got), want)
	}
	if got.Evaluation == nil || count(violationCodes(*got.Evaluation), "participantIneligible") != 1 {
		t.Errorf("evaluation = %+v, want An still reported", got.Evaluation)
	}
}
