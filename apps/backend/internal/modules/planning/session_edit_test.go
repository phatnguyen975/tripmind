package planning_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// EditSession applies the change to the controlled record, as the adapter
// does to the stored session, unless a race or a refusal is configured.
func (s *readStore) EditSession(_ context.Context, edit planning.SessionEdit) (planning.SessionRecord, error) {
	s.edits = append(s.edits, edit)
	if s.beforeEdit != nil {
		s.beforeEdit(s)
	}
	switch {
	case s.notFound || edit.CreatorID != s.record.CreatorID || edit.SessionID != s.record.ID:
		return planning.SessionRecord{}, planning.ErrSessionNotFound
	case s.race != nil:
		return *s.race, planning.ErrRevisionStale
	case s.closed != nil:
		return planning.SessionRecord{}, s.closed
	case edit.ExpectedDraftRevision != 0 && edit.ExpectedDraftRevision != s.record.DraftRevision:
		return s.record, planning.ErrRevisionStale
	}
	record := s.record
	if edit.Draft != nil {
		record.Draft = *edit.Draft
	}
	if edit.Request != nil {
		record.Request = *edit.Request
	}
	if edit.AdvanceInput {
		record.InputRevision++
	}
	if edit.AdvanceDraft {
		record.DraftRevision++
	}
	record.UpdatedAt = edit.At
	s.record = record
	return record, nil
}

var (
	dec12 = day(2026, time.December, 12)
	dec13 = day(2026, time.December, 13)
	dec14 = day(2026, time.December, 14)
)

// sequentialIDs makes the identities of new stops: ...0001, ...0002 and on.
func sequentialIDs() func() string {
	next := 0
	return func() string {
		next++
		return fmt.Sprintf("00000000-0000-4000-8000-%012d", next)
	}
}

func newEditor(r *rig, store *readStore) planning.Sessions {
	sessions := newSessions(r, store, nil)
	sessions.NewStopID = sequentialIDs()
	return sessions
}

func newStop(id string, place planning.PlaceID, start, end int, selections ...planning.DraftEditSelection) planning.DraftEditStop {
	return planning.DraftEditStop{StopID: id, PlaceID: place, StartMinute: start, EndMinute: end, Selections: selections}
}

func editDate(date planning.LocalDate, stops ...planning.DraftEditStop) planning.DraftEditDate {
	return planning.DraftEditDate{Date: date, Stops: stops}
}

func editOf(revision int64, dates ...planning.DraftEditDate) planning.DraftEditRequest {
	return planning.DraftEditRequest{DraftRevision: revision, Itinerary: dates, Language: planning.English}
}

func choose(participant string, options ...string) planning.DraftEditSelection {
	return planning.DraftEditSelection{ParticipantID: participant, OptionIDs: options}
}

// emptyDraftSession is Linh's session S1 with an empty draft at revision 1.
func emptyDraftSession() planning.SessionRecord {
	record := linhSession()
	record.Draft, record.DraftRevision = planning.DraftDocument{V: 1, Itinerary: []planning.DraftDate{}}, 1
	return record
}

func replace(s planning.Sessions, request planning.DraftEditRequest) (planning.Session, error) {
	return s.ReplaceDraft(context.Background(), linhActor, sessionID, request)
}

// FEAT-004-T04.8-AC-01: a stop added without an identity gets one from the
// server, an edit is stored with the revision it was based on, and moving the
// stop keeps its identity.
func TestReplaceDraftAssignsIdentitiesAndKeepsThemWhenAStopMoves(t *testing.T) {
	r := newRig()
	store := &readStore{record: emptyDraftSession()}
	sessions := newEditor(r, store)

	got, err := replace(sessions, editOf(1, editDate(dec12, newStop("", "p001", 540, 630))))
	if err != nil {
		t.Fatal(err)
	}

	const first = "00000000-0000-4000-8000-000000000001"
	if got.DraftRevision != 2 || got.InputRevision != 2 || len(got.Itinerary) != 1 || len(got.Itinerary[0].Stops) != 1 || got.Itinerary[0].Stops[0].ID != first {
		t.Fatalf("session = revisions %d/%d, itinerary %+v; want draft revision 2 and the new stop %s", got.InputRevision, got.DraftRevision, got.Itinerary, first)
	}
	if len(store.edits) != 1 {
		t.Fatalf("edits = %+v, want one", store.edits)
	}
	want := planning.SessionEdit{
		SessionID: sessionID, CreatorID: linh, Basis: planning.DraftBasis, ExpectedRevision: 1, AdvanceDraft: true,
		Event: planning.EventDraftEdited, At: readNow(),
		Draft: &planning.DraftDocument{V: 1, Itinerary: []planning.DraftDate{{Date: "2026-12-12", Stops: []planning.DraftStop{
			{StopID: first, PlaceID: "p001", StartMinute: 540, EndMinute: 630, Selections: []planning.DraftSelection{}},
		}}}},
	}
	if got := store.edits[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("edit = %+v\nwant %+v", got, want)
	}
	if !got.UpdatedAt.Equal(readNow()) || got.EvaluationStatus != planning.EvaluationAvailable || got.Evaluation == nil {
		t.Errorf("updated %v, status %q, evaluation %v", got.UpdatedAt, got.EvaluationStatus, got.Evaluation)
	}

	got, err = replace(sessions, editOf(2, editDate(dec12, newStop(first, "p001", 570, 660))))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Itinerary) != 1 || len(got.Itinerary[0].Stops) != 1 {
		t.Fatalf("itinerary = %+v, want one stop", got.Itinerary)
	}
	stop := got.Itinerary[0].Stops[0]
	if got.DraftRevision != 3 || stop.ID != first || stop.StartMinute != 570 || stop.EndMinute != 660 {
		t.Errorf("session = revision %d, stop %+v; want revision 3 and the same stop at 570 to 660", got.DraftRevision, stop)
	}
	if len(store.edits) != 2 || store.edits[1].ExpectedRevision != 2 {
		t.Errorf("edits = %+v, want a second one based on revision 2", store.edits)
	}
}

// FEAT-004-T04.8-AC-02: a draft based on an older revision is refused with
// the current inputs and draft, before the release or the draft's rules.
func TestReplaceDraftRefusesAStaleRevisionWithTheCurrentDraft(t *testing.T) {
	for name, tc := range map[string]struct {
		request planning.DraftEditRequest
		prepare func(*rig)
	}{
		"valid draft":        {editOf(4, editDate(dec12, newStop("", "p001", 540, 630))), func(*rig) {}},
		"invalid draft":      {editOf(4, editDate(dec12, newStop("", "p404", 600, 600)), editDate(dec12)), func(*rig) {}},
		"no active release":  {editOf(4, editDate(dec12, newStop("", "p001", 540, 630))), func(r *rig) { r.releases.err = places.ErrUnavailable }},
		"transport problems": {planning.DraftEditRequest{DraftRevision: 4, Issues: []planning.FieldIssue{{Pointer: "/itinerary", Code: "invalid"}}}, func(*rig) {}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig()
			tc.prepare(r)
			store := &readStore{record: linhSession()}

			_, err := replace(newEditor(r, store), tc.request)

			var stale *planning.StaleRevisionError
			if !errors.As(err, &stale) {
				t.Fatalf("err = %v, want a StaleRevisionError", err)
			}
			if stale.InputRevision != 2 || stale.DraftRevision != 5 || len(stale.Itinerary) != 1 || len(stale.Itinerary[0].Stops) != 2 || stale.Itinerary[0].Stops[0].Place.NameVI != "Bảo tàng Chứng tích" {
				t.Errorf("current = %d/%d %+v, want revisions 2 and 5 and the stored stops with their names", stale.InputRevision, stale.DraftRevision, stale.Itinerary)
			}
			if len(store.edits) != 0 {
				t.Errorf("edits = %+v, want nothing written", store.edits)
			}
		})
	}
}

// FEAT-004-T04.8-AC-02: of two writes on one revision the store accepts one, and
// the other is reported as stale with the winner's draft.
func TestReplaceDraftReportsALostRaceAsStale(t *testing.T) {
	winner := linhSession()
	winner.DraftRevision = 6
	winner.Draft.Itinerary = nil
	store := &readStore{record: linhSession(), race: &winner}

	_, err := replace(newEditor(newRig(), store), editOf(5, editDate(dec12, newStop("", "p001", 540, 630))))

	var stale *planning.StaleRevisionError
	if !errors.As(err, &stale) || stale.DraftRevision != 6 || len(stale.Itinerary) != 0 {
		t.Fatalf("err = %v (%+v), want a StaleRevisionError with the winner's revision 6 and no stops", err, stale)
	}
}

// FEAT-004-T04.8-AC-03: a stop sent with its identity keeps it when it moves,
// a changed place gives the stop a new identity and drops its selections, and
// a stop left out is removed.
func TestReplaceDraftRenewsTheIdentityOfAStopWhosePlaceChanges(t *testing.T) {
	record := linhSession()
	store := &readStore{record: record}

	got, err := replace(newEditor(newRig(), store), editOf(5, editDate(dec12, newStop("s1", "p015", 540, 600, choose(linh, "p015-m2")))))
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Itinerary) != 1 || len(got.Itinerary[0].Stops) != 1 {
		t.Fatalf("itinerary = %+v, want one stop", got.Itinerary)
	}
	stop := got.Itinerary[0].Stops[0]
	if stop.ID == "s1" || stop.ID != "00000000-0000-4000-8000-000000000001" || stop.Place.ID != "p015" || len(stop.Selections) != 0 {
		t.Errorf("stop = %+v, want place p015 with a new identity and no selections", stop)
	}

	got, err = replace(newEditor(newRig(), &readStore{record: record}), editOf(5, editDate(dec12, newStop("s2", "p001", 700, 760), newStop("s1", "p001", 540, 630))))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Itinerary) != 1 || len(got.Itinerary[0].Stops) != 2 {
		t.Fatalf("itinerary = %+v, want two stops", got.Itinerary)
	}
	ids := []planning.StopID{got.Itinerary[0].Stops[0].ID, got.Itinerary[0].Stops[1].ID}
	if want := []planning.StopID{"00000000-0000-4000-8000-000000000001", "s1"}; !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v: s2 changed place, s1 only moved in the order", ids, want)
	}
}

// FEAT-004-T04.8-AC-04: a draft that breaks planning rules is stored, and the
// evaluation reports each rule. Its messages follow the language.
func TestReplaceDraftStoresADraftThatBreaksPlanningRules(t *testing.T) {
	breaking := map[string]planning.DraftEditRequest{
		"out of order":     editOf(5, editDate(dec12, newStop("s2", "p015", 660, 720), newStop("s1", "p001", 540, 630))),
		"overlapping":      editOf(5, editDate(dec12, newStop("s1", "p001", 540, 700), newStop("s2", "p015", 660, 720))),
		"outside a window": editOf(5, editDate(dec12, newStop("s1", "p001", 60, 120))),
		"option of another place": editOf(5, editDate(dec12, newStop("s1", "p001", 540, 630, choose(linh, "p015-m2")),
			newStop("s2", "p015", 660, 720))),
	}
	for name, request := range breaking {
		t.Run(name, func(t *testing.T) {
			store := &readStore{record: linhSession()}

			got, err := replace(newEditor(newRig(), store), request)
			if err != nil {
				t.Fatalf("err = %v, want the draft stored", err)
			}

			if len(store.edits) != 1 || got.Evaluation == nil || got.Evaluation.Saveable || len(got.Evaluation.Violations) == 0 {
				t.Errorf("edits %d, evaluation %+v; want the draft stored and reported", len(store.edits), got.Evaluation)
			}
		})
	}

	english, vietnamese := editOf(5, editDate(dec12, newStop("s1", "p001", 540, 700), newStop("s2", "p015", 660, 720))), editOf(5, editDate(dec12, newStop("s1", "p001", 540, 700), newStop("s2", "p015", 660, 720)))
	vietnamese.Language = planning.Vietnamese
	en, err := replace(newEditor(newRig(), &readStore{record: linhSession()}), english)
	if err != nil {
		t.Fatal(err)
	}
	vi, err := replace(newEditor(newRig(), &readStore{record: linhSession()}), vietnamese)
	if err != nil {
		t.Fatal(err)
	}
	if en.Evaluation == nil || vi.Evaluation == nil {
		t.Fatalf("evaluations = %v and %v, want both", en.Evaluation, vi.Evaluation)
	}
	if !slices.Equal(violationCodes(*en.Evaluation), violationCodes(*vi.Evaluation)) || len(en.Evaluation.Violations) == 0 {
		t.Fatalf("codes differ between languages: %v and %v", violationCodes(*en.Evaluation), violationCodes(*vi.Evaluation))
	}
	if en.Evaluation.Violations[0].Message == vi.Evaluation.Violations[0].Message {
		t.Errorf("message = %q in both languages, want it to follow the request's language", en.Evaluation.Violations[0].Message)
	}
}

// FEAT-004-T04.8-AC-05: each structural error is reported with the pointer of
// the offending item, and nothing is written.
func TestReplaceDraftRejectsAStructurallyInvalidDraftWithPointers(t *testing.T) {
	var thirteen []planning.DraftEditStop
	for i := 0; i < 13; i++ {
		thirteen = append(thirteen, newStop("", "p001", 480+i*10, 485+i*10))
	}
	cases := []struct {
		name    string
		request planning.DraftEditRequest
		want    []planning.FieldIssue
	}{
		{"a 13th stop", editOf(5, editDate(dec12, thirteen...)), []planning.FieldIssue{{Pointer: "/itinerary/0/stops", Code: "invalid"}}},
		{"a stop added outside the trip", editOf(5, editDate(dec12, newStop("s1", "p001", 540, 630)), editDate(dec14, newStop("", "p001", 540, 630))),
			[]planning.FieldIssue{{Pointer: "/itinerary/1/date", Code: "invalid"}}},
		{"a stop moved outside the trip", editOf(5, editDate(dec14, newStop("s1", "p001", 540, 630))),
			[]planning.FieldIssue{{Pointer: "/itinerary/0/date", Code: "invalid"}}},
		{"an end that is not later than its start", editOf(5, editDate(dec12, newStop("s1", "p001", 540, 540))),
			[]planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/endMinute", Code: "invalid"}}},
		{"an introduced place outside the release", editOf(5, editDate(dec12, newStop("", "p404", 540, 630))),
			[]planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/placeId", Code: "invalid"}}},
		{"an introduced option outside the release", editOf(5, editDate(dec12, newStop("s2", "p015", 660, 720, choose(linh, "p015-m2", "p015-m9")))),
			[]planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/optionIds/1", Code: "invalid"}}},
		{"a selection for someone who is not a participant", editOf(5, editDate(dec12, newStop("s2", "p015", 660, 720, choose("acct-bao", "p015-m2")))),
			[]planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/participantId", Code: "invalid"}}},
		{"an option selected twice", editOf(5, editDate(dec12, newStop("s2", "p015", 660, 720, choose(linh, "p015-m2", "p015-m2")))),
			[]planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/selections/0/optionIds/1", Code: "invalid"}}},
		{"a repeated date", editOf(5, editDate(dec12, newStop("s1", "p001", 540, 630)), editDate(dec12, newStop("s2", "p015", 660, 720))),
			[]planning.FieldIssue{{Pointer: "/itinerary/1/date", Code: "invalid"}}},
		{"a repeated stop identity", editOf(5, editDate(dec12, newStop("s1", "p001", 540, 630)), editDate(dec13, newStop("s1", "p001", 540, 630))),
			[]planning.FieldIssue{{Pointer: "/itinerary/1/stops/0/stopId", Code: "invalid"}}},
		{"several errors in the order of the draft", editOf(5, editDate(dec12, newStop("", "p404", 540, 540)), editDate(dec14, newStop("", "p001", 540, 630))),
			[]planning.FieldIssue{
				{Pointer: "/itinerary/0/stops/0/placeId", Code: "invalid"}, {Pointer: "/itinerary/0/stops/0/endMinute", Code: "invalid"},
				{Pointer: "/itinerary/1/date", Code: "invalid"},
			}},
		{"problems the transport found", planning.DraftEditRequest{DraftRevision: 5, Issues: []planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/startMinute", Code: "invalid"}}},
			[]planning.FieldIssue{{Pointer: "/itinerary/0/stops/0/startMinute", Code: "invalid"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store := &readStore{record: linhSession()}

			_, err := replace(newEditor(newRig(), store), c.request)

			var invalid *planning.InvalidInputError
			if !errors.As(err, &invalid) {
				t.Fatalf("err = %v, want an InvalidInputError", err)
			}
			if !reflect.DeepEqual(invalid.Issues, c.want) {
				t.Errorf("issues = %+v, want %+v", invalid.Issues, c.want)
			}
			if len(store.edits) != 0 {
				t.Errorf("edits = %+v, want nothing written", store.edits)
			}
		})
	}
}

// FEAT-004-T04.8-AC-05: a place the release no longer contains, an option it no
// longer contains and a stop on a date that left the trip stay in the draft
// and do not block an edit to another stop.
func TestReplaceDraftKeepsWhatWasAlreadyInTheDraft(t *testing.T) {
	r := newRig()
	r.releases.result.RetiredPlaces = map[string]places.RetiredPlace{"p900": {ID: "p900", NameVI: "Nơi cũ"}}
	record := linhSession()
	record.Draft.Itinerary = []planning.DraftDate{
		{Date: "2026-12-12", Stops: []planning.DraftStop{
			{StopID: "s1", PlaceID: "p001", StartMinute: 540, EndMinute: 630, Selections: []planning.DraftSelection{}},
			{StopID: "s3", PlaceID: "p900", StartMinute: 660, EndMinute: 720, Selections: []planning.DraftSelection{}},
			{StopID: "s4", PlaceID: "p002", StartMinute: 740, EndMinute: 800, Selections: []planning.DraftSelection{{ParticipantID: linh, OptionIDs: []string{"p002-m2"}}}},
		}},
		{Date: "2026-12-14", Stops: []planning.DraftStop{{StopID: "s5", PlaceID: "p015", StartMinute: 540, EndMinute: 600, Selections: []planning.DraftSelection{}}}},
	}
	store := &readStore{record: record}

	got, err := replace(newEditor(r, store), editOf(5,
		editDate(dec12, newStop("s1", "p001", 550, 640), newStop("s3", "p900", 660, 720), newStop("s4", "p002", 740, 800, choose(linh, "p002-m2"))),
		editDate(dec14, newStop("s5", "p015", 540, 600))))
	if err != nil {
		t.Fatalf("err = %v, want the edit accepted", err)
	}

	if len(store.edits) != 1 || len(got.Itinerary) != 2 || len(got.Itinerary[0].Stops) != 3 || got.Itinerary[0].Stops[1].Place.Available {
		t.Errorf("itinerary = %+v, want every stop kept, the retired place marked unavailable", got.Itinerary)
	}
}

// FEAT-004-T04.8-AC-06: with no active release an edit that introduces a place
// or an option is unavailable and changes nothing, and one that only moves
// existing stops is stored and returned with no evaluation. A closed session is
// refused even with a stale revision, and only the creator reaches a session.
func TestReplaceDraftWithoutAnActiveRelease(t *testing.T) {
	r := newRig()
	r.releases.err = places.ErrUnavailable
	store := &readStore{record: linhSession()}

	_, err := replace(newEditor(r, store), editOf(5, editDate(dec12, newStop("s1", "p001", 540, 630), newStop("s2", "p015", 660, 720), newStop("", "p002", 740, 800))))
	if !errors.Is(err, planning.ErrReleaseUnavailable) || len(store.edits) != 0 {
		t.Fatalf("introducing a place: err = %v, edits %d; want ErrReleaseUnavailable and nothing written", err, len(store.edits))
	}
	_, err = replace(newEditor(r, store), editOf(5, editDate(dec12, newStop("s1", "p001", 540, 630), newStop("s2", "p015", 660, 720, choose(linh, "p015-m2", "p001-m1")))))
	if !errors.Is(err, planning.ErrReleaseUnavailable) || len(store.edits) != 0 {
		t.Fatalf("introducing an option: err = %v, edits %d; want ErrReleaseUnavailable and nothing written", err, len(store.edits))
	}

	got, err := replace(newEditor(r, store), editOf(5, editDate(dec12, newStop("s2", "p015", 700, 760, choose(linh, "p015-m2")), newStop("s1", "p001", 540, 630))))
	if err != nil {
		t.Fatal(err)
	}
	if len(store.edits) != 1 || got.EvaluationStatus != planning.EvaluationUnavailable || got.Evaluation != nil || got.DraftRevision != 6 {
		t.Errorf("edits %d, status %q, evaluation %v, revision %d; want the move stored without an evaluation", len(store.edits), got.EvaluationStatus, got.Evaluation, got.DraftRevision)
	}
	if len(store.edits[0].ViolationCodes) != 0 {
		t.Errorf("violation codes = %v, want none without an evaluation", store.edits[0].ViolationCodes)
	}
}

func TestReplaceDraftRefusesAClosedSessionAndAForeignOne(t *testing.T) {
	record := linhSession()
	record.State = planning.StateCancelled
	store := &readStore{record: record}
	_, err := replace(newEditor(newRig(), store), editOf(1, editDate(dec12, newStop("", "p001", 540, 630))))
	var closed *planning.SessionClosedError
	if !errors.As(err, &closed) || closed.State != planning.StateCancelled || len(store.edits) != 0 {
		t.Fatalf("err = %v, edits %d; want a SessionClosedError even with a stale revision", err, len(store.edits))
	}

	store = &readStore{record: linhSession()}
	_, err = newEditor(newRig(), store).ReplaceDraft(context.Background(), minhActor, sessionID, editOf(5))
	if !errors.Is(err, planning.ErrSessionNotFound) || len(store.edits) != 0 {
		t.Errorf("another member: err = %v, edits %d; want ErrSessionNotFound", err, len(store.edits))
	}
	for _, id := range []string{"not-a-uuid", ""} {
		if _, err = newEditor(newRig(), store).ReplaceDraft(context.Background(), linhActor, id, editOf(5)); !errors.Is(err, planning.ErrSessionNotFound) {
			t.Errorf("%q: err = %v, want ErrSessionNotFound", id, err)
		}
	}
	admin, store := planning.Actor{AccountID: linh, Role: "administrator", Status: "active"}, &readStore{record: linhSession()}
	if _, err = newEditor(newRig(), store).ReplaceDraft(context.Background(), admin, sessionID, editOf(5)); !errors.Is(err, planning.ErrAccessDenied) || len(store.finds) != 0 {
		t.Errorf("administrator: err = %v, finds %d; want ErrAccessDenied and no lookup", err, len(store.finds))
	}
}

// FEAT-004-T04.8-AC-07: the edit asks the store to record the distinct codes of
// the resulting violations, and nothing when there are none. Codes are all it
// carries.
func TestReplaceDraftReportsTheViolationCodesOfTheNewRevision(t *testing.T) {
	r := newRig()
	store := &readStore{record: emptyDraftSession()}
	sessions := newEditor(r, store)

	if _, err := replace(sessions, editOf(1, editDate(dec12, newStop("", "p001", 540, 600)))); err != nil {
		t.Fatal(err)
	}
	if _, err := replace(sessions, editOf(2, editDate(dec12,
		newStop("00000000-0000-4000-8000-000000000001", "p001", 540, 600), newStop("", "p002", 600, 660), newStop("", "p001", 660, 720)))); err != nil {
		t.Fatal(err)
	}
	if _, err := replace(sessions, editOf(3, editDate(dec12,
		newStop("00000000-0000-4000-8000-000000000001", "p001", 540, 600), newStop("00000000-0000-4000-8000-000000000002", "p002", 610, 660),
		newStop("00000000-0000-4000-8000-000000000003", "p001", 670, 720)))); err != nil {
		t.Fatal(err)
	}

	var codes [][]string
	for _, edit := range store.edits {
		codes = append(codes, edit.ViolationCodes)
	}
	if want := [][]string{nil, {"travelGap"}, nil}; !reflect.DeepEqual(codes, want) {
		t.Errorf("violation codes = %#v, want %#v: one code for two gaps, none once fixed", codes, want)
	}
}

// A draft is stored in date order with only the dates that have stops, and a
// participant sent twice is stored once.
func TestReplaceDraftNormalizesTheStoredDraft(t *testing.T) {
	store := &readStore{record: emptyDraftSession()}

	_, err := replace(newEditor(newRig(), store), editOf(1,
		editDate(dec13, newStop("", "p001", 540, 600, choose(linh, "p015-m2"), choose(linh, "p001-m1"))),
		editDate(dec12),
		editDate(dec14),
		editDate(dec12, newStop("", "p015", 540, 600))))
	var invalid *planning.InvalidInputError
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %v, want the repeated date reported", err)
	}

	store = &readStore{record: emptyDraftSession()}
	r := newRig()
	r.releases.result.Options["p001-m1"] = places.PlanningOption{ID: "p001-m1", PlaceID: "p001", Name: "Vé", PriceVND: 40000, VisitChargeRelation: places.CoversVisit}
	got, err := replace(newEditor(r, store), editOf(1,
		editDate(dec13, newStop("", "p001", 540, 600, choose(linh, "p015-m2"), choose(linh, "p001-m1"))),
		editDate(dec12, newStop("", "p015", 540, 600))))
	if err != nil {
		t.Fatal(err)
	}
	if len(store.edits) != 1 || len(got.Itinerary) != 2 {
		t.Fatalf("edits = %+v, itinerary %+v; want one edit of two dates", store.edits, got.Itinerary)
	}
	stored := store.edits[0].Draft.Itinerary
	if len(stored) != 2 || stored[0].Date != "2026-12-12" || stored[1].Date != "2026-12-13" {
		t.Fatalf("stored dates = %+v, want 2026-12-12 then 2026-12-13", stored)
	}
	if want := []planning.DraftSelection{{ParticipantID: linh, OptionIDs: []string{"p015-m2", "p001-m1"}}}; !reflect.DeepEqual(stored[1].Stops[0].Selections, want) {
		t.Errorf("selections = %+v, want %+v", stored[1].Stops[0].Selections, want)
	}
	if got.Itinerary[0].Date != dec12 {
		t.Errorf("returned itinerary = %+v, want date order", got.Itinerary)
	}
}

// A date with no stops is not part of the draft, and the stored form of an
// empty edit is an empty itinerary.
func TestReplaceDraftDropsDatesWithoutStops(t *testing.T) {
	store := &readStore{record: linhSession()}

	got, err := replace(newEditor(newRig(), store), editOf(5, editDate(dec12), editDate(dec13)))
	if err != nil {
		t.Fatal(err)
	}

	if len(store.edits) != 1 || store.edits[0].Draft == nil {
		t.Fatalf("edits = %+v, want one that stores a draft", store.edits)
	}
	if len(got.Itinerary) != 0 || len(store.edits[0].Draft.Itinerary) != 0 || store.edits[0].Draft.Itinerary == nil {
		t.Errorf("itinerary = %+v, stored %+v; want an empty, non-nil itinerary", got.Itinerary, store.edits[0].Draft)
	}
}

// A new stop identity is a random version 4 UUID when none is injected.
func TestReplaceDraftMakesRandomIdentitiesByDefault(t *testing.T) {
	store := &readStore{record: emptyDraftSession()}
	sessions := newSessions(newRig(), store, nil)

	got, err := replace(sessions, editOf(1, editDate(dec12, newStop("", "p001", 540, 600), newStop("", "p015", 660, 720))))
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Itinerary) != 1 || len(got.Itinerary[0].Stops) != 2 {
		t.Fatalf("itinerary = %+v, want two stops", got.Itinerary)
	}
	first, second := got.Itinerary[0].Stops[0].ID, got.Itinerary[0].Stops[1].ID
	pattern := "^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$"
	for _, id := range []planning.StopID{first, second} {
		if !regexpMatch(pattern, string(id)) {
			t.Errorf("identity %q is not a version 4 UUID", id)
		}
	}
	if first == second {
		t.Errorf("identities %q are not distinct", first)
	}
}

func regexpMatch(pattern, text string) bool { return regexp.MustCompile(pattern).MatchString(text) }

// FEAT-004-T05.4-AC-10, AC-11 (D-10): a draft without stops is reported but its
// violation is not recorded as an event, and the other violations of a draft
// are recorded without it.
func TestReplaceDraftRecordsNoViolationForAnEmptyDraft(t *testing.T) {
	store := &readStore{record: linhSession()}

	got, err := replace(newEditor(newRig(), store), editOf(5))
	if err != nil {
		t.Fatal(err)
	}

	if got.Evaluation == nil || got.Evaluation.Saveable || len(got.Evaluation.Violations) != 1 || got.Evaluation.Violations[0].Code != "scheduleEmpty" {
		t.Fatalf("evaluation = %+v, want only scheduleEmpty", got.Evaluation)
	}
	if len(store.edits) != 1 || len(store.edits[0].ViolationCodes) != 0 {
		t.Errorf("recorded violation codes = %v, want none for scheduleEmpty alone", store.edits)
	}
}

// FEAT-004-T05.4-AC-01: an account that is not an active member is denied by a
// Save before the session store is called.
func TestSaveIsDeniedBeforeAnySessionLookup(t *testing.T) {
	for name, actor := range map[string]planning.Actor{
		"suspended":     {AccountID: linh, Role: "member", Status: "suspended"},
		"pending":       {AccountID: linh, Role: "member", Status: "pending_activation"},
		"business":      {AccountID: linh, Role: "business", Status: "active"},
		"administrator": {AccountID: linh, Role: "admin", Status: "active"},
	} {
		t.Run(name, func(t *testing.T) {
			store := &readStore{record: linhSession()}
			saves := planning.Saves{Sessions: store}

			_, err := saves.Save(context.Background(), actor, planning.SaveRequest{SaveSubmission: planning.SaveSubmission{
				SessionID: sessionID, InputRevision: 1, DraftRevision: 1, EstimateDigest: "e1.x",
			}})

			if !errors.Is(err, planning.ErrAccessDenied) || len(store.finds) != 0 {
				t.Errorf("err = %v after %d session lookups, want access denied and none", err, len(store.finds))
			}
		})
	}
}
