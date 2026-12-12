package planning_test

import (
	"context"
	"encoding/base64"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// rigDisplay answers a display read from the rig's release source without
// counting as a release read: with no active release it names everything from
// an earlier release.
type rigDisplay struct{ r *rig }

func (d rigDisplay) ReadForDisplay(_ context.Context, _ places.PlanningFactsRequest) (places.PlanningFactsResult, error) {
	result, err := d.r.releases.result, d.r.releases.err
	if !errors.Is(err, places.ErrUnavailable) {
		return result, err
	}
	retired := places.PlanningFactsResult{
		Places: map[string]places.PlanningPlace{}, Options: map[string]places.PlanningOption{}, TravelMinutes: map[places.TravelLeg]int{},
		RetiredPlaces: map[string]places.RetiredPlace{}, RetiredOptions: map[string]places.RetiredOption{},
	}
	for id, place := range result.Places {
		retired.RetiredPlaces[id] = places.RetiredPlace{ID: id, NameVI: place.NameVI, NameEN: place.NameEN, Outdoor: place.Outdoor}
	}
	for id, option := range result.Options {
		retired.RetiredOptions[id] = places.RetiredOption{ID: id, PlaceID: option.PlaceID, Name: option.Name}
	}
	for id, option := range result.RetiredOptions {
		retired.RetiredOptions[id] = option
	}
	return retired, nil
}

// readStore is a controlled session store that records what it is asked.
type readStore struct {
	record  planning.SessionRecord
	closed  *planning.SessionClosedError
	items   []planning.SessionListItem
	finds   [][2]string
	lists   []listCall
	cancels [][2]string
	edits   []planning.SessionEdit
	// race is the record of a session that another request changed between
	// the read and the write.
	race     *planning.SessionRecord
	notFound bool
	// beforeEdit runs when a write arrives, before the store checks it, as another
	// request that commits first would.
	beforeEdit func(*readStore)
}

type listCall struct {
	creator string
	after   *planning.ListPosition
	limit   int
}

func (s *readStore) FindSession(_ context.Context, creatorID, sessionID string) (planning.SessionRecord, error) {
	s.finds = append(s.finds, [2]string{creatorID, sessionID})
	if s.notFound || creatorID != s.record.CreatorID || sessionID != s.record.ID {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	return s.record, nil
}

func (s *readStore) ListOpenSessions(_ context.Context, creatorID string, after *planning.ListPosition, limit int) ([]planning.SessionListItem, error) {
	s.lists = append(s.lists, listCall{creator: creatorID, after: after, limit: limit})
	return s.items, nil
}

func (s *readStore) CancelSession(_ context.Context, creatorID, sessionID string, _ time.Time) (planning.SessionRecord, error) {
	s.cancels = append(s.cancels, [2]string{creatorID, sessionID})
	if s.notFound || creatorID != s.record.CreatorID || sessionID != s.record.ID {
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	}
	if s.closed != nil {
		return planning.SessionRecord{}, s.closed
	}
	s.record.State = planning.StateCancelled
	return s.record, nil
}

// sessionChoices is a controlled group choices source.
type sessionChoices struct {
	choices planning.GroupChoices
	err     error
	reads   []readOf
}

func (c *sessionChoices) Read(_ context.Context, actor planning.Actor, groupID string) (planning.GroupChoices, error) {
	c.reads = append(c.reads, readOf{actor, groupID})
	return c.choices, c.err
}

var readNow = at(2026, time.December, 7, 10, 0)

// linhSession is Linh's open individual session S1: two trip dates from p017,
// a budget of 1,000,000 VND, and a draft of a stop at p001 and a stop at p015
// with a parking option.
func linhSession() planning.SessionRecord {
	budget := int64(1_000_000)
	return planning.SessionRecord{
		ID: sessionID, CreatorID: linh, CreatorDisplayName: "Linh", State: planning.StateOpen,
		InputRevision: 2, DraftRevision: 5,
		Request: planning.RequestDocument{
			V: 1, StartingPlaceID: "p017", IndividualBudgetVnd: &budget, ParticipantIDs: []string{linh},
			Days: []planning.DayDocument{{Date: "2026-12-12", OpensAtMinute: 480, ClosesAtMinute: 1260}, {Date: "2026-12-13", OpensAtMinute: 480, ClosesAtMinute: 1260}},
		},
		Draft: planning.DraftDocument{V: 1, Itinerary: []planning.DraftDate{{Date: "2026-12-12", Stops: []planning.DraftStop{
			{StopID: "s1", PlaceID: "p001", StartMinute: 540, EndMinute: 630, Selections: []planning.DraftSelection{}},
			{StopID: "s2", PlaceID: "p015", StartMinute: 660, EndMinute: 720, Selections: []planning.DraftSelection{{ParticipantID: linh, OptionIDs: []string{"p015-m2"}}}},
		}}}},
		CreatedAt: time.Date(2026, time.December, 7, 2, 55, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC),
	}
}

func newSessions(r *rig, store *readStore, choices *sessionChoices) planning.Sessions {
	evaluator := r.evaluator(readNow)
	evaluator.Evidence.Display = rigDisplay{r}
	sessions := planning.Sessions{Evaluator: evaluator, Store: store}
	if choices != nil {
		sessions.Choices = choices
	}
	return sessions
}

// FEAT-004-T04.7-AC-02: resuming a session returns its inputs, participants,
// draft with the facts of each stop and a current evaluation, and writes
// nothing.
func TestGetReturnsTheSessionWithItsDraftAndEvaluation(t *testing.T) {
	r := newRig()
	store := &readStore{record: linhSession()}

	got, err := newSessions(r, store, nil).Get(context.Background(), linhActor, sessionID, planning.English)
	if err != nil {
		t.Fatal(err)
	}

	if got.ID != sessionID || got.State != planning.StateOpen || got.ScheduleID != nil || got.Mode != planning.ManualMode {
		t.Errorf("session = %+v", got)
	}
	if got.InputRevision != 2 || got.DraftRevision != 5 {
		t.Errorf("revisions = %d, %d, want 2, 5", got.InputRevision, got.DraftRevision)
	}
	if !got.CreatedAt.Equal(store.record.CreatedAt) || !got.UpdatedAt.Equal(store.record.UpdatedAt) {
		t.Errorf("times = %v, %v, want the stored ones", got.CreatedAt, got.UpdatedAt)
	}
	if got.Scope != planning.IndividualTrip || got.Group != nil || got.Choices != nil || got.IndividualBudgetVnd == nil || *got.IndividualBudgetVnd != 1_000_000 {
		t.Errorf("scope %q, group %v, choices %v, budget %v", got.Scope, got.Group, got.Choices, got.IndividualBudgetVnd)
	}
	wantDays := []planning.TripDay{
		{Date: day(2026, time.December, 12), OpensAtMinute: 480, ClosesAtMinute: 1260},
		{Date: day(2026, time.December, 13), OpensAtMinute: 480, ClosesAtMinute: 1260},
	}
	if !reflect.DeepEqual(got.Days, wantDays) {
		t.Errorf("days = %+v, want %+v", got.Days, wantDays)
	}
	if want := (planning.PlaceView{ID: "p017", NameVI: "Phố đi bộ Nguyễn Huệ", NameEN: ptr("Nguyen Hue Walking Street"), Outdoor: true, Available: true}); !reflect.DeepEqual(got.StartingPlace, want) {
		t.Errorf("starting place = %+v, want %+v", got.StartingPlace, want)
	}
	if want := []planning.SessionParticipant{{ID: linh, DisplayName: "Linh", IsCreator: true}}; !reflect.DeepEqual(got.Participants, want) {
		t.Errorf("participants = %+v, want %+v", got.Participants, want)
	}

	if len(got.Itinerary) != 1 || got.Itinerary[0].Date != day(2026, time.December, 12) || len(got.Itinerary[0].Stops) != 2 {
		t.Fatalf("itinerary = %+v, want one date with two stops", got.Itinerary)
	}
	first, second := got.Itinerary[0].Stops[0], got.Itinerary[0].Stops[1]
	if first.ID != "s1" || first.Place.ID != "p001" || first.Place.NameVI != "Bảo tàng Chứng tích" || first.Place.Outdoor || !first.Place.Available ||
		first.StartMinute != 540 || first.EndMinute != 630 || len(first.Selections) != 0 {
		t.Errorf("first stop = %+v", first)
	}
	wantOption := planning.SelectedOptionView{ID: "p015-m2", Name: "Gửi xe máy", PriceVnd: ptr(planning.Vnd(5000)), VisitChargeRelation: ptr("addOn"), Available: true}
	if second.ID != "s2" || !second.Place.Outdoor || len(second.Selections) != 1 || second.Selections[0].ParticipantID != linh ||
		!reflect.DeepEqual(second.Selections[0].Options, []planning.SelectedOptionView{wantOption}) {
		t.Errorf("second stop = %+v, want the parking option %+v", second, wantOption)
	}

	if got.EvaluationStatus != planning.EvaluationAvailable || got.Evaluation == nil {
		t.Fatalf("status %q, evaluation %v, want a current evaluation", got.EvaluationStatus, got.Evaluation)
	}
	if got.Evaluation.Budget == nil || got.Evaluation.Budget.Kind != planning.IndividualBudget || got.Evaluation.Budget.AmountVnd != 1_000_000 || len(got.Evaluation.Stops) != 2 {
		t.Errorf("evaluation = %+v, want the individual budget and two stops", got.Evaluation)
	}
	if len(store.finds) != 1 || store.finds[0] != [2]string{linh, sessionID} || len(store.cancels) != 0 || len(r.groups.reads) != 0 {
		t.Errorf("finds %v, cancels %v, group reads %d", store.finds, store.cancels, len(r.groups.reads))
	}
}

// FEAT-004-T04.7-AC-02: a group session names its participants from the
// group's members, lists the members it can select from and evaluates under
// the group's current budget.
func TestGetNamesAGroupSessionFromTheGroupsMembers(t *testing.T) {
	r := newRig()
	r.groups.inputs = groupInputs(2_500_000)
	record := linhSession()
	groupID := "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"
	record.CreatorID, record.CreatorDisplayName, record.GroupID = minh, "Minh", &groupID
	record.Request.IndividualBudgetVnd, record.Request.ParticipantIDs = nil, []string{linh, minh, "acct-an"}
	record.Draft.Itinerary = nil
	store := &readStore{record: record}
	choices := &sessionChoices{choices: planning.GroupChoices{
		GroupID: groupID, Name: "Saigon Weekend",
		Eligible:    []planning.GroupChoice{{AccountID: linh, DisplayName: "Linh", IsOrganizer: true}, {AccountID: minh, DisplayName: "Minh"}},
		Unavailable: []planning.GroupChoice{{AccountID: "acct-an", DisplayName: "An"}},
	}}

	got, err := newSessions(r, store, choices).Get(context.Background(), minhActor, sessionID, planning.English)
	if err != nil {
		t.Fatal(err)
	}

	if got.Scope != planning.GroupTrip || got.Group == nil || *got.Group != (planning.StartedGroup{ID: groupID, Name: "Saigon Weekend"}) || got.IndividualBudgetVnd != nil {
		t.Errorf("scope %q, group %+v, budget %v", got.Scope, got.Group, got.IndividualBudgetVnd)
	}
	want := []planning.SessionParticipant{{ID: linh, DisplayName: "Linh"}, {ID: minh, DisplayName: "Minh", IsCreator: true}, {ID: "acct-an", DisplayName: "An"}}
	if !reflect.DeepEqual(got.Participants, want) {
		t.Errorf("participants = %+v, want %+v", got.Participants, want)
	}
	if got.Choices == nil || !reflect.DeepEqual(*got.Choices, choices.choices) {
		t.Errorf("choices = %+v, want %+v", got.Choices, choices.choices)
	}
	if got.Evaluation == nil || got.Evaluation.Budget == nil || *got.Evaluation.Budget != (planning.Budget{Kind: planning.GroupBudget, AmountVnd: 2_500_000}) {
		t.Errorf("evaluation = %+v, want the group's current budget of 2,500,000", got.Evaluation)
	}
	if len(choices.reads) != 1 || choices.reads[0] != (readOf{minhActor, groupID}) {
		t.Errorf("choice reads = %+v, want one read as Minh", choices.reads)
	}
	if len(r.groups.reads) != 1 || r.groups.reads[0] != (readOf{minhActor, groupID}) {
		t.Errorf("group reads = %+v, want the evaluation's own read as Minh", r.groups.reads)
	}
}

// FEAT-004-T04.7-AC-05: with no active release the session is still returned,
// named from earlier releases, with no evaluation.
func TestGetWithoutAnActiveReleaseHasNoEvaluation(t *testing.T) {
	r := newRig()
	r.releases.err = places.ErrUnavailable
	store := &readStore{record: linhSession()}

	got, err := newSessions(r, store, nil).Get(context.Background(), linhActor, sessionID, planning.English)
	if err != nil {
		t.Fatal(err)
	}

	if got.EvaluationStatus != planning.EvaluationUnavailable || got.Evaluation != nil {
		t.Errorf("status %q, evaluation %v, want unavailable and none", got.EvaluationStatus, got.Evaluation)
	}
	if want := (planning.PlaceView{ID: "p017", NameVI: "Phố đi bộ Nguyễn Huệ", NameEN: ptr("Nguyen Hue Walking Street"), Outdoor: true}); !reflect.DeepEqual(got.StartingPlace, want) {
		t.Errorf("starting place = %+v, want %+v", got.StartingPlace, want)
	}
	if len(got.Itinerary) != 1 || len(got.Itinerary[0].Stops) != 2 || got.Itinerary[0].Stops[0].Place.Available {
		t.Fatalf("itinerary = %+v, want the two stops named from an earlier release", got.Itinerary)
	}
	if len(got.Itinerary[0].Stops[1].Selections) != 1 || len(got.Itinerary[0].Stops[1].Selections[0].Options) != 1 {
		t.Fatalf("selections = %+v, want the parking option", got.Itinerary[0].Stops[1].Selections)
	}
	option := got.Itinerary[0].Stops[1].Selections[0].Options[0]
	if option.Name != "Gửi xe máy" || option.Available || option.PriceVnd != nil || option.VisitChargeRelation != nil {
		t.Errorf("option = %+v, want its earlier name with no price or relation", option)
	}
	if len(r.forecasts.requests) != 0 || len(r.groups.reads) != 0 {
		t.Errorf("forecast requests %d, group reads %d, want none", len(r.forecasts.requests), len(r.groups.reads))
	}
}

// FEAT-004-T04.7-AC-06: a selection of an option the active release no longer
// contains is described with its earlier name, no price and no relation, and
// the evaluation reports it.
func TestGetDescribesAnOptionThatLeftTheActiveRelease(t *testing.T) {
	r := newRig()
	record := linhSession()
	record.Draft.Itinerary[0].Stops = []planning.DraftStop{{
		StopID: "s1", PlaceID: "p002", StartMinute: 600, EndMinute: 660,
		Selections: []planning.DraftSelection{{ParticipantID: linh, OptionIDs: []string{"p002-m2"}}},
	}}
	store := &readStore{record: record}

	got, err := newSessions(r, store, nil).Get(context.Background(), linhActor, sessionID, planning.English)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Itinerary) != 1 || len(got.Itinerary[0].Stops) != 1 || len(got.Itinerary[0].Stops[0].Selections) != 1 || len(got.Itinerary[0].Stops[0].Selections[0].Options) != 1 {
		t.Fatalf("itinerary = %+v, want one stop with one selected option", got.Itinerary)
	}
	option := got.Itinerary[0].Stops[0].Selections[0].Options[0]
	want := planning.SelectedOptionView{ID: "p002-m2", Name: "Vé giảm 50%"}
	if !reflect.DeepEqual(option, want) {
		t.Errorf("option = %+v, want %+v", option, want)
	}
	if got.Evaluation == nil || !slices.Contains(violationCodes(*got.Evaluation), "optionNotInRelease") {
		t.Errorf("evaluation = %+v, want an optionNotInRelease violation", got.Evaluation)
	}
}

// A starting place that left the active release is named from an earlier one.
func TestGetNamesAStartingPlaceThatLeftTheActiveRelease(t *testing.T) {
	r := newRig()
	r.releases.result.RetiredPlaces = map[string]places.RetiredPlace{"p900": {ID: "p900", NameVI: "Nơi cũ", NameEN: ptr("Old place"), Outdoor: true}}
	record := linhSession()
	record.Request.StartingPlaceID = "p900"
	store := &readStore{record: record}

	got, err := newSessions(r, store, nil).Get(context.Background(), linhActor, sessionID, planning.English)
	if err != nil {
		t.Fatal(err)
	}

	if want := (planning.PlaceView{ID: "p900", NameVI: "Nơi cũ", NameEN: ptr("Old place"), Outdoor: true}); !reflect.DeepEqual(got.StartingPlace, want) {
		t.Errorf("starting place = %+v, want %+v", got.StartingPlace, want)
	}
}

// FEAT-004-T04.7-AC-03: only the creator reaches a session. Another account, an
// unknown session and a malformed identifier are one error, and a malformed
// identifier reaches no store.
func TestSessionAccessIsLimitedToTheCreator(t *testing.T) {
	operations := map[string]func(planning.Sessions, planning.Actor, string) error{
		"get": func(s planning.Sessions, a planning.Actor, id string) error {
			_, err := s.Get(context.Background(), a, id, planning.English)
			return err
		},
		"evaluate": func(s planning.Sessions, a planning.Actor, id string) error {
			_, err := s.Evaluate(context.Background(), a, id, planning.English)
			return err
		},
		"cancel": func(s planning.Sessions, a planning.Actor, id string) error {
			_, err := s.Cancel(context.Background(), a, id, planning.English)
			return err
		},
	}
	for name, operate := range operations {
		for who, actor := range map[string]planning.Actor{"another member": minhActor, "unknown session": linhActor} {
			t.Run(name+"/"+who, func(t *testing.T) {
				store := &readStore{record: linhSession()}
				id := sessionID
				if who == "unknown session" {
					id = "00000000-0000-4000-8000-000000000000"
				}
				if err := operate(newSessions(newRig(), store, nil), actor, id); !errors.Is(err, planning.ErrSessionNotFound) {
					t.Fatalf("err = %v, want ErrSessionNotFound", err)
				}
				if len(store.cancels) > 0 && store.record.State != planning.StateOpen {
					t.Errorf("the session of another creator was cancelled")
				}
			})
		}
		t.Run(name+"/malformed identifier", func(t *testing.T) {
			store := &readStore{record: linhSession()}
			for _, id := range []string{"", "not-a-uuid", sessionID + "0", "3a5c7e9b1d2f4a6b8c0e2f4a6c8e0b13"} {
				if err := operate(newSessions(newRig(), store, nil), linhActor, id); !errors.Is(err, planning.ErrSessionNotFound) {
					t.Errorf("%q: err = %v, want ErrSessionNotFound", id, err)
				}
			}
			if len(store.finds) != 0 || len(store.cancels) != 0 {
				t.Errorf("finds %v, cancels %v, want the store untouched", store.finds, store.cancels)
			}
		})
		t.Run(name+"/ineligible account", func(t *testing.T) {
			store := &readStore{record: linhSession()}
			admin := planning.Actor{AccountID: linh, Role: "administrator", Status: "active"}
			if err := operate(newSessions(newRig(), store, nil), admin, sessionID); !errors.Is(err, planning.ErrAccessDenied) {
				t.Fatalf("err = %v, want ErrAccessDenied", err)
			}
			if len(store.finds) != 0 || len(store.cancels) != 0 {
				t.Errorf("finds %v, cancels %v, want no session lookup", store.finds, store.cancels)
			}
		})
	}
}

// The identifier is looked up in its canonical lower-case form.
func TestSessionIdentifiersAreLookedUpInCanonicalForm(t *testing.T) {
	store := &readStore{record: linhSession()}

	if _, err := newSessions(newRig(), store, nil).Get(context.Background(), linhActor, "3A5C7E9B-1D2F-4A6B-8C0E-2F4A6C8E0B13", planning.English); err != nil {
		t.Fatal(err)
	}

	if len(store.finds) != 1 || store.finds[0][1] != sessionID {
		t.Errorf("finds = %v, want the lower-case identifier", store.finds)
	}
}

// FEAT-004-T04.7-AC-04: a closed session is returned read-only: no evaluation
// is calculated, whatever the release.
func TestGetReturnsAClosedSessionWithoutEvaluating(t *testing.T) {
	for _, state := range []string{planning.StateCancelled, planning.StateSaved} {
		t.Run(state, func(t *testing.T) {
			r := newRig()
			record := linhSession()
			record.State = state
			if state == planning.StateSaved {
				record.ScheduleID = ptr("9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e")
			}
			store := &readStore{record: record}

			got, err := newSessions(r, store, nil).Get(context.Background(), linhActor, sessionID, planning.English)
			if err != nil {
				t.Fatal(err)
			}

			if got.State != state || got.EvaluationStatus != planning.EvaluationClosed || got.Evaluation != nil {
				t.Errorf("state %q, status %q, evaluation %v", got.State, got.EvaluationStatus, got.Evaluation)
			}
			if !reflect.DeepEqual(got.ScheduleID, record.ScheduleID) {
				t.Errorf("schedule = %v, want %v", got.ScheduleID, record.ScheduleID)
			}
			if len(r.releases.requests) != 0 || len(r.calendars.years) != 0 || len(r.forecasts.requests) != 0 || len(r.groups.reads) != 0 {
				t.Errorf("release %d, calendar %d, forecast %d, group %d reads, want none", len(r.releases.requests), len(r.calendars.years), len(r.forecasts.requests), len(r.groups.reads))
			}
		})
	}
}

// FEAT-004-T04.7-AC-02: an evaluation carries the revisions it was calculated
// for.
func TestEvaluateReturnsTheEvaluationWithTheSessionsRevisions(t *testing.T) {
	r := newRig()
	store := &readStore{record: linhSession()}

	got, err := newSessions(r, store, nil).Evaluate(context.Background(), linhActor, sessionID, planning.English)
	if err != nil {
		t.Fatal(err)
	}

	if got.InputRevision != 2 || got.DraftRevision != 5 {
		t.Errorf("revisions = %d, %d, want 2, 5", got.InputRevision, got.DraftRevision)
	}
	if len(got.Result.Stops) != 2 || got.Result.ReleaseVersion != "hcm-r1" || got.Result.Budget == nil || got.Result.Budget.AmountVnd != 1_000_000 {
		t.Errorf("result = %+v, want the evaluation of the stored draft", got.Result)
	}
	if len(store.cancels) != 0 {
		t.Errorf("cancels = %v, want none", store.cancels)
	}
}

// FEAT-004-T04.7-AC-04, AC-05: a closed session is refused before the release
// is read, and an open one needs an active release.
func TestEvaluateRefusesAClosedSessionAndNeedsAnActiveRelease(t *testing.T) {
	r := newRig()
	r.releases.err = places.ErrUnavailable
	record := linhSession()
	record.State = planning.StateCancelled
	closed, err := newSessions(r, &readStore{record: record}, nil).Evaluate(context.Background(), linhActor, sessionID, planning.English)
	var refusal *planning.SessionClosedError
	if !errors.As(err, &refusal) || refusal.State != planning.StateCancelled || refusal.ScheduleID != nil {
		t.Fatalf("closed: err = %v (%+v), want a SessionClosedError for a cancelled session", err, closed)
	}

	_, err = newSessions(r, &readStore{record: linhSession()}, nil).Evaluate(context.Background(), linhActor, sessionID, planning.English)
	if !errors.Is(err, planning.ErrReleaseUnavailable) {
		t.Fatalf("open: err = %v, want ErrReleaseUnavailable", err)
	}
}

// A saved session names its schedule when it is refused.
func TestEvaluateNamesTheScheduleOfASavedSession(t *testing.T) {
	record := linhSession()
	record.State, record.ScheduleID = planning.StateSaved, ptr("9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e")

	_, err := newSessions(newRig(), &readStore{record: record}, nil).Evaluate(context.Background(), linhActor, sessionID, planning.English)

	var refusal *planning.SessionClosedError
	if !errors.As(err, &refusal) || refusal.State != planning.StateSaved || refusal.ScheduleID == nil || *refusal.ScheduleID != "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e" {
		t.Fatalf("err = %v, want a SessionClosedError naming the schedule", err)
	}
}

// FEAT-004-T04.7-AC-04, AC-05: cancelling returns the closed session, once,
// and needs no release.
func TestCancelReturnsTheClosedSessionAndNeedsNoRelease(t *testing.T) {
	r := newRig()
	r.releases.err = places.ErrUnavailable
	store := &readStore{record: linhSession()}
	sessions := newSessions(r, store, nil)

	got, err := sessions.Cancel(context.Background(), linhActor, sessionID, planning.English)
	if err != nil {
		t.Fatal(err)
	}

	if got.State != planning.StateCancelled || got.EvaluationStatus != planning.EvaluationClosed || got.Evaluation != nil || got.ID != sessionID {
		t.Errorf("session = state %q, status %q, evaluation %v", got.State, got.EvaluationStatus, got.Evaluation)
	}
	if !got.UpdatedAt.Equal(store.record.UpdatedAt) {
		t.Errorf("updated at = %v, want the stored time unchanged", got.UpdatedAt)
	}
	if len(store.cancels) != 1 || store.cancels[0] != [2]string{linh, sessionID} {
		t.Errorf("cancels = %v, want one for Linh's session", store.cancels)
	}

	store.closed = &planning.SessionClosedError{State: planning.StateCancelled}
	_, err = sessions.Cancel(context.Background(), linhActor, sessionID, planning.English)
	var refusal *planning.SessionClosedError
	if !errors.As(err, &refusal) || refusal.State != planning.StateCancelled {
		t.Fatalf("second cancel: err = %v, want a SessionClosedError for a cancelled session", err)
	}
}

func listItems(n int) []planning.SessionListItem {
	items := make([]planning.SessionListItem, n)
	for i := range items {
		items[i] = planning.SessionListItem{
			ID:        "00000000-0000-4000-8000-00000000000" + string(rune('1'+i)),
			StartDate: "2026-12-12", EndDate: "2026-12-13",
			UpdatedAt: time.Date(2026, time.December, 7, 3, 10-i, 0, 123456000, time.UTC),
		}
	}
	return items
}

// FEAT-004-T04.7-AC-01: the list asks the store for one more session than a
// page holds, and a full page names the position of its last session.
func TestListReturnsAPageAndTheCursorOfItsLastSession(t *testing.T) {
	store := &readStore{items: listItems(2)}
	store.items[0].Group = &planning.StartedGroup{ID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend"}

	page, err := newSessions(newRig(), store, nil).List(context.Background(), linhActor, planning.ListQuery{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}

	if len(store.lists) != 1 || store.lists[0].creator != linh || store.lists[0].limit != 2 || store.lists[0].after != nil {
		t.Fatalf("lists = %+v, want one read for Linh of limit 2 from the start", store.lists)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items = %+v, want one", page.Items)
	}
	want := planning.SessionSummary{
		ID: store.items[0].ID, Mode: planning.ManualMode, Scope: planning.GroupTrip, Group: store.items[0].Group,
		StartDate: day(2026, time.December, 12), EndDate: day(2026, time.December, 13), UpdatedAt: store.items[0].UpdatedAt,
	}
	if !reflect.DeepEqual(page.Items[0], want) {
		t.Errorf("item = %+v, want %+v", page.Items[0], want)
	}
	position, err := planning.DecodeListCursor(page.NextCursor)
	if err != nil || position.ID != store.items[0].ID || !position.UpdatedAt.Equal(store.items[0].UpdatedAt) {
		t.Errorf("cursor %q = %+v (%v), want the position of the first session", page.NextCursor, position, err)
	}
}

// FEAT-004-T04.7-AC-01: the last page has no cursor, and the position of the
// previous page is passed on unchanged.
func TestListEndsWithoutACursorAndContinuesFromAPosition(t *testing.T) {
	store := &readStore{items: listItems(1)}
	after := &planning.ListPosition{UpdatedAt: time.Date(2026, time.December, 7, 3, 11, 0, 5000, time.UTC), ID: "00000000-0000-4000-8000-000000000009"}

	page, err := newSessions(newRig(), store, nil).List(context.Background(), linhActor, planning.ListQuery{Limit: 1, After: after})
	if err != nil {
		t.Fatal(err)
	}

	if len(page.Items) != 1 || page.NextCursor != "" || page.Items[0].Scope != planning.IndividualTrip || page.Items[0].Group != nil {
		t.Errorf("page = %+v, want one individual session and no cursor", page)
	}
	if len(store.lists) != 1 || store.lists[0].after == nil || *store.lists[0].after != *after {
		t.Errorf("lists = %+v, want the position passed on", store.lists)
	}
}

func TestListWithNoSessionsHasAnEmptyPageAndRefusesAnIneligibleAccount(t *testing.T) {
	store := &readStore{}
	page, err := newSessions(newRig(), store, nil).List(context.Background(), linhActor, planning.ListQuery{Limit: 20})
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor != "" {
		t.Errorf("page = %+v (%v), want an empty, non-nil list", page, err)
	}

	store = &readStore{}
	_, err = newSessions(newRig(), store, nil).List(context.Background(), planning.Actor{AccountID: linh, Role: "member", Status: "suspended"}, planning.ListQuery{Limit: 20})
	if !errors.Is(err, planning.ErrAccessDenied) || len(store.lists) != 0 {
		t.Errorf("err = %v, lists %v, want ErrAccessDenied and no read", err, store.lists)
	}
}

// FEAT-004-T04.7-AC-01: a cursor carries its position to the microsecond and
// only the exact form that EncodeListCursor writes is accepted.
func TestListCursorRoundTripsAndRejectsEveryOtherForm(t *testing.T) {
	position := planning.ListPosition{UpdatedAt: time.Date(2026, time.December, 7, 3, 10, 0, 123456000, time.UTC), ID: sessionID}
	cursor := planning.EncodeListCursor(position)
	if cursor == "" {
		t.Fatal("empty cursor")
	}
	got, err := planning.DecodeListCursor(cursor)
	if err != nil || !got.UpdatedAt.Equal(position.UpdatedAt) || got.ID != position.ID {
		t.Fatalf("round trip = %+v (%v), want %+v", got, err, position)
	}

	token := func(text string) string { return base64.RawURLEncoding.EncodeToString([]byte(text)) }
	for name, bad := range map[string]string{
		"empty":            "",
		"not base64":       "***",
		"not json":         token("not json"),
		"unknown field":    token(`{"s":"2026-12-07T03:10:00.123456Z","i":"` + sessionID + `","x":1}`),
		"missing identity": token(`{"s":"2026-12-07T03:10:00.123456Z"}`),
		"trailing data":    token(`{"s":"2026-12-07T03:10:00.123456Z","i":"` + sessionID + `"}{}`),
		"non-canonical id": token(`{"s":"2026-12-07T03:10:00.123456Z","i":"3A5C7E9B-1D2F-4A6B-8C0E-2F4A6C8E0B13"}`),
		"nanoseconds":      token(`{"s":"2026-12-07T03:10:00.123456789Z","i":"` + sessionID + `"}`),
		"not UTC":          token(`{"s":"2026-12-07T10:10:00.123456+07:00","i":"` + sessionID + `"}`),
		"not a time":       token(`{"s":"yesterday","i":"` + sessionID + `"}`),
		"padded base64":    cursor + "=",
	} {
		if _, err := planning.DecodeListCursor(bad); !errors.Is(err, planning.ErrMalformedListCursor) {
			t.Errorf("%s: err = %v, want ErrMalformedListCursor", name, err)
		}
	}
}
