//go:build integration

package planningintegration

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	// oneDay is the trip dates of 2026-12-12 alone.
	oneDay = `"days":[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260}]`
	// p002 is a stop at p002 on 2026-12-12 that selects the discount option for Minh.
	minhSelection = `[{"participantId":"` + minhID + `","optionIds":["p002-m2"]}]`
)

// patchAs sends PATCH /planning-sessions/{id} as the account with the content
// type and body.
func (s *startServer) patchAs(t *testing.T, account, id, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPatch, "/planning-sessions/"+id, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if account != "" {
		raw, err := s.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	request.Header.Set("Accept-Language", "en")
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

func (s *startServer) patch(t *testing.T, account, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	return s.patchAs(t, account, id, "application/json", body)
}

// change is the body of an input change at the revision.
func change(revision int, fields string) string {
	return `{"inputRevision":` + itoa(revision) + `,` + fields + `}`
}

func participantsJSON(ids ...string) string {
	return `"participantIds":["` + strings.Join(ids, `","`) + `"]`
}

// startGroupSession starts a group session of "Saigon Weekend" through the HTTP
// route and returns its identifier.
func (s *startServer) startGroupSession(t *testing.T, creator string) string {
	t.Helper()
	response := s.post(t, creator, "application/json", groupStartBody(groupID, ""))
	if response.Code != http.StatusCreated {
		t.Fatalf("group start = %d %s", response.Code, response.Body.String())
	}
	return decode(t, response)["sessionId"].(string)
}

func (s *startServer) revisions(id string) (input, draft int) {
	s.t.Helper()
	if err := s.conn.QueryRow(s.ctx, `SELECT input_revision, draft_revision FROM planning_sessions WHERE id = $1`, id).Scan(&input, &draft); err != nil {
		s.t.Fatal(err)
	}
	return input, draft
}

// storedParticipants returns the participants of the stored request.
func (s *startServer) storedParticipants(id string) []string {
	s.t.Helper()
	var ids []string
	if err := s.conn.QueryRow(s.ctx, `SELECT array(SELECT jsonb_array_elements_text(request -> 'participantIds')) FROM planning_sessions WHERE id = $1`, id).Scan(&ids); err != nil {
		s.t.Fatal(err)
	}
	return ids
}

type eventRow struct {
	kind         string
	input, draft int
	detail       string
}

func (s *startServer) eventsOf(id string) []eventRow {
	s.t.Helper()
	rows, err := s.conn.Query(s.ctx, `SELECT kind, input_revision, draft_revision, detail::text FROM planning_events WHERE session_id = $1 ORDER BY sequence_no`, id)
	if err != nil {
		s.t.Fatal(err)
	}
	defer rows.Close()
	var events []eventRow
	for rows.Next() {
		var e eventRow
		if err := rows.Scan(&e.kind, &e.input, &e.draft, &e.detail); err != nil {
			s.t.Fatal(err)
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		s.t.Fatal(err)
	}
	return events
}

func violationCodesOf(body map[string]any) []string {
	var codes []string
	evaluation, _ := body["evaluation"].(map[string]any)
	for _, violation := range evaluation["violations"].([]any) {
		codes = append(codes, violation.(map[string]any)["code"].(string))
	}
	return codes
}

func participantIDsOf(body map[string]any) []string {
	var ids []string
	for _, participant := range body["inputs"].(map[string]any)["participants"].([]any) {
		ids = append(ids, participant.(map[string]any)["participantId"].(string))
	}
	return ids
}

func estimateIDsOf(body map[string]any) []string {
	var ids []string
	for _, estimate := range body["evaluation"].(map[string]any)["participants"].([]any) {
		ids = append(ids, estimate.(map[string]any)["participantId"].(string))
	}
	return ids
}

// FEAT-004-T04.9-AC-01: shortening the trip keeps the stop on the dropped date,
// the evaluation reports it, and the change is recorded with its inputs event and
// one violation event for the new revision pair.
func TestPatchDatesKeepsAStopOnADroppedDate(t *testing.T) {
	s := newStartServer(t)
	id := s.startSession(t)
	s.documentedAs(t, draftItem, "put", "200", s.put(t, linhID, id, edit(1, "2026-12-13", stopJSON("", "p001", 540, 630, ""))))

	response := s.patch(t, linhID, id, change(1, oneDay))

	s.documentedAs(t, sessionItem, "patch", "200", response)
	body := decode(t, response)
	if body["inputRevision"] != float64(2) || body["draft"].(map[string]any)["draftRevision"] != float64(2) {
		t.Fatalf("revisions = %v / %v, want input revision 2 and draft revision 2", body["inputRevision"], body["draft"].(map[string]any)["draftRevision"])
	}
	if days := body["inputs"].(map[string]any)["days"].([]any); len(days) != 1 || days[0].(map[string]any)["date"] != saturday {
		t.Errorf("days = %v, want 2026-12-12 only", days)
	}
	if stops := stopsOf(t, body); len(stops) != 1 {
		t.Errorf("stops = %v, want the stop on 2026-12-13 kept", stops)
	}
	if codes := violationCodesOf(body); !slices.Equal(codes, []string{"outsideTripDates"}) || body["evaluation"].(map[string]any)["saveable"] != false {
		t.Errorf("violations = %v, want exactly outsideTripDates and no Save", codes)
	}
	want := []eventRow{
		{"planning_started", 1, 1, "{}"}, {"draft_edited", 1, 2, "{}"}, {"inputs_changed", 2, 2, "{}"},
		{"violations_observed", 2, 2, `{"codes": ["outsideTripDates"]}`},
	}
	if got := s.eventsOf(id); !slices.Equal(got, want) {
		t.Errorf("events = %+v, want %+v", got, want)
	}
	if reload := s.send(t, http.MethodGet, "/planning-sessions/"+id, linhID); len(stopsOf(t, decode(t, reload))) != 1 {
		t.Errorf("reloaded session lost the stop: %s", reload.Body.String())
	}
}

// FEAT-004-T04.9-AC-02: the creator deselects themselves. They stay the
// creator, leave the participants and the evaluation, and the draft revision
// advances.
func TestPatchLetsTheCreatorDeselectThemselves(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	id := s.startGroupSession(t, minhID)

	response := s.patch(t, minhID, id, change(1, participantsJSON(linhID, anID)))

	s.documentedAs(t, sessionItem, "patch", "200", response)
	body := decode(t, response)
	if got := participantIDsOf(body); !slices.Equal(got, []string{linhID, anID}) {
		t.Errorf("participants = %v, want Linh and An", got)
	}
	if got := estimateIDsOf(body); !slices.Equal(got, []string{linhID, anID}) {
		t.Errorf("estimates = %v, want Linh and An: no estimate for Minh", got)
	}
	if body["inputRevision"] != float64(2) || body["draft"].(map[string]any)["draftRevision"] != float64(2) {
		t.Errorf("revisions = %v / %v, want 2 / 2", body["inputRevision"], body["draft"].(map[string]any)["draftRevision"])
	}
	var creator string
	if err := s.conn.QueryRow(s.ctx, `SELECT creator_id::text FROM planning_sessions WHERE id = $1`, id).Scan(&creator); err != nil || creator != minhID {
		t.Errorf("creator = %q (%v), want Minh", creator, err)
	}
	if got := s.storedParticipants(id); !slices.Equal(got, []string{linhID, anID}) {
		t.Errorf("stored participants = %v", got)
	}
}

// FEAT-004-T04.9-AC-03: a selection that is empty, names someone outside the
// group or someone unavailable, or repeats a member is refused with the pointer
// of the item and changes nothing. So do the inputs of the other scope.
func TestPatchRefusesAnInvalidParticipantSelectionAndChangesNothing(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, anID)
	group := s.startGroupSession(t, linhID)
	individual := s.startSession(t)

	for name, tc := range map[string]struct {
		session, body, pointer string
	}{
		"no one":                  {group, change(1, `"participantIds":[]`), "/participantIds"},
		"Linh and Bao":            {group, change(1, participantsJSON(linhID, baoID)), "/participantIds/1"},
		"Linh and An":             {group, change(1, participantsJSON(linhID, anID)), "/participantIds/1"},
		"Linh and Linh":           {group, change(1, participantsJSON(linhID, linhID)), "/participantIds/1"},
		"a budget on a group":     {group, change(1, `"individualBudgetVnd":500000`), "/individualBudgetVnd"},
		"participants individual": {individual, change(1, participantsJSON(linhID)), "/participantIds"},
	} {
		t.Run(name, func(t *testing.T) {
			response := s.patch(t, linhID, tc.session, tc.body)

			s.documentedAs(t, sessionItem, "patch", "422", response)
			if got := pointers(t, response); !slices.Equal(got, []string{tc.pointer}) {
				t.Errorf("pointers = %v, want %s", got, tc.pointer)
			}
			if input, draft := s.revisions(tc.session); input != 1 || draft != 1 {
				t.Errorf("revisions = %d / %d, want 1 / 1", input, draft)
			}
			if events := s.eventsOf(tc.session); len(events) != 1 || events[0].kind != "planning_started" {
				t.Errorf("events = %+v, want the start only", events)
			}
		})
	}
	if got := s.storedParticipants(group); !slices.Equal(got, []string{linhID, minhID}) {
		t.Errorf("stored participants = %v, want Linh and Minh", got)
	}
}

// FEAT-004-T04.9-AC-04: removing a participant removes their selections and
// advances the draft revision. Adding them again gives them none, so they are
// charged the default visit charge.
func TestPatchRemovingAParticipantDiscardsTheirSelections(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	id := s.startGroupSession(t, linhID)
	s.documentedAs(t, draftItem, "put", "200", s.put(t, linhID, id, edit(1, saturday, stopJSON("", "p002", 540, 630, minhSelection))))

	removed := s.patch(t, linhID, id, change(1, participantsJSON(linhID, anID)))

	s.documentedAs(t, sessionItem, "patch", "200", removed)
	body := decode(t, removed)
	if body["draft"].(map[string]any)["draftRevision"] != float64(3) || len(stopsOf(t, body)) != 1 || len(stopsOf(t, body)[0]["selections"].([]any)) != 0 {
		t.Fatalf("after the removal: %s, want draft revision 3 and the stop without selections", removed.Body.String())
	}
	if draft, revision := s.storedDraft(id); revision != 3 || strings.Contains(draft, "p002-m2") {
		t.Errorf("stored draft %s at revision %d, want no selection", draft, revision)
	}

	added := s.patch(t, linhID, id, change(2, participantsJSON(linhID, minhID, anID)))

	s.documentedAs(t, sessionItem, "patch", "200", added)
	body = decode(t, added)
	if body["draft"].(map[string]any)["draftRevision"] != float64(3) || len(stopsOf(t, body)[0]["selections"].([]any)) != 0 {
		t.Errorf("after the return: %s, want draft revision 3 and no selections", added.Body.String())
	}
	var found bool
	for _, cost := range body["evaluation"].(map[string]any)["stops"].([]any)[0].(map[string]any)["costs"].([]any) {
		if cost := cost.(map[string]any); cost["participantId"] == minhID {
			found = true
			if cost["visitChargeVnd"] != float64(60000) {
				t.Errorf("Minh's visit charge = %v, want the default 60,000", cost["visitChargeVnd"])
			}
		}
	}
	if !found {
		t.Errorf("no cost for Minh: %s", added.Body.String())
	}
}

// FEAT-004-T04.9-AC-05: a participant suspended during planning stays
// selected, is not rechecked by a change of the window, and is reported by the
// evaluation, with no cap, until removed.
func TestPatchReportsASuspendedParticipantUntilRemoved(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 345678 WHERE group_id = $1 AND account_id = $2`, groupID, anID)
	id := s.startGroupSession(t, linhID)
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, anID)

	response := s.patch(t, linhID, id, change(1, `"days":[{"date":"2026-12-12","opensAtMinute":540,"closesAtMinute":1200}]`))

	s.documentedAs(t, sessionItem, "patch", "200", response)
	body := decode(t, response)
	if got := participantIDsOf(body); !slices.Equal(got, []string{linhID, minhID, anID}) {
		t.Errorf("participants = %v, want An kept", got)
	}
	var unavailable []string
	for _, member := range body["participantChoices"].(map[string]any)["unavailableMembers"].([]any) {
		unavailable = append(unavailable, member.(map[string]any)["memberId"].(string))
	}
	if !slices.Equal(unavailable, []string{anID}) {
		t.Errorf("unavailable members = %v, want An", unavailable)
	}
	evaluation := body["evaluation"].(map[string]any)
	var found []map[string]any
	for _, violation := range evaluation["violations"].([]any) {
		if violation := violation.(map[string]any); violation["code"] == "participantIneligible" {
			found = append(found, violation)
		}
	}
	if len(found) != 1 || found[0]["participantId"] != anID || evaluation["saveable"] != false {
		t.Fatalf("violations = %v, saveable %v; want one participantIneligible naming An and no Save", evaluation["violations"], evaluation["saveable"])
	}
	for _, secret := range []string{"500000", "345678", "an@example.test", "linh@example.test"} {
		if strings.Contains(response.Body.String(), secret) {
			t.Errorf("the response holds %q", secret)
		}
	}

	removed := s.patch(t, linhID, id, change(2, participantsJSON(linhID, minhID)))

	s.documentedAs(t, sessionItem, "patch", "200", removed)
	if codes := violationCodesOf(decode(t, removed)); slices.Contains(codes, "participantIneligible") {
		t.Errorf("violations = %v after An was removed, want no participantIneligible", codes)
	}
}

// individualDays is the stored inputs of a trip that starts on the given date.
func individualFrom(first, second string) string {
	return `{"v":1,"days":[{"date":"` + first + `","opensAtMinute":480,"closesAtMinute":1260},{"date":"` + second + `","opensAtMinute":480,"closesAtMinute":1260}],` +
		`"startingPlaceId":"p017","individualBudgetVnd":1000000,"participantIds":["` + linhID + `"]}`
}

// FEAT-004-T04.9-AC-06: with the clock past the first date, resending that date
// with a new window is accepted and reported, while moving the first date to a
// day that has passed is refused.
func TestPatchAppliesTheDateBoundsOnlyToANewFirstDate(t *testing.T) {
	s := newServerAtClock(t, true, at(2026, time.December, 13, 10, 0))
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00"})
	s.insert(sessionRow{id: readTwo, updated: "2026-12-06 03:00:00+00", request: individualFrom("2026-12-14", "2026-12-15")})

	resent := s.patch(t, linhID, readOne, change(1, `"days":[{"date":"2026-12-12","opensAtMinute":540,"closesAtMinute":1200},{"date":"2026-12-13","opensAtMinute":480,"closesAtMinute":1260}]`))

	s.documentedAs(t, sessionItem, "patch", "200", resent)
	if codes := violationCodesOf(decode(t, resent)); !slices.Contains(codes, "tripDatePast") {
		t.Errorf("violations = %v, want tripDatePast", codes)
	}

	moved := s.patch(t, linhID, readTwo, change(1, `"days":[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260}]`))

	s.documentedAs(t, sessionItem, "patch", "422", moved)
	if got := pointers(t, moved); !slices.Equal(got, []string{"/days/0/date"}) {
		t.Errorf("pointers = %v, want /days/0/date", got)
	}
	if input, _ := s.revisions(readTwo); input != 1 {
		t.Errorf("input revision = %d, want 1: nothing changed", input)
	}
}

// FEAT-004-T04.9-AC-07: the refusals of the session come before the values, and
// nothing is written for any of them.
func TestPatchRefusalsWriteNothing(t *testing.T) {
	s := newStartServer(t)
	s.seedSaigonWeekend()
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", inputRevision: 3, draftRevision: 2, draft: stoppedDraft})
	s.insert(sessionRow{id: readTwo, updated: "2026-12-06 03:00:00+00", state: "cancelled"})

	stale := s.patch(t, linhID, readOne, change(2, oneDay))
	s.documentedAs(t, sessionItem, "patch", "409", stale)
	body := decode(t, stale)
	current := body["currentDraft"].(map[string]any)
	if problemType(t, stale) != "planning-revision-stale" || body["currentInputRevision"] != float64(3) || current["draftRevision"] != float64(2) || len(current["itinerary"].([]any)) != 1 {
		t.Errorf("stale = %s", stale.Body.String())
	}

	closed := s.patch(t, linhID, readTwo, change(9, `"days":[{"date":"2026-12-12","opensAtMinute":600,"closesAtMinute":600}]`))
	s.documentedAs(t, sessionItem, "patch", "409", closed)
	if problemType(t, closed) != "planning-session-closed" || decode(t, closed)["state"] != "cancelled" {
		t.Errorf("closed = %s", closed.Body.String())
	}

	for name, account := range map[string]string{"Minh": minhID, "Bao": baoID} {
		response := s.patch(t, account, readOne, change(3, oneDay))
		s.documentedAs(t, sessionItem, "patch", "404", response)
		if problemType(t, response) != "planning-session-not-found" {
			t.Errorf("%s: %s", name, response.Body.String())
		}
	}
	s.documentedAs(t, sessionItem, "patch", "404", s.patch(t, linhID, unknownID, change(1, oneDay)))
	s.documentedAs(t, sessionItem, "patch", "403", s.patch(t, adminID, readOne, change(3, oneDay)))
	s.documentedAs(t, sessionItem, "patch", "415", s.patchAs(t, linhID, readOne, "text/plain", change(3, oneDay)))
	s.documentedAs(t, sessionItem, "patch", "400", s.patchAs(t, linhID, readOne, "application/json", `{"inputRevision":`))
	s.documentedAs(t, sessionItem, "patch", "422", s.patch(t, linhID, readOne, `{"inputRevision":3}`))

	if input, draft := s.revisions(readOne); input != 3 || draft != 2 {
		t.Errorf("revisions = %d / %d, want 3 / 2: nothing changed", input, draft)
	}
	if events := s.eventsOf(readOne); len(events) != 0 {
		t.Errorf("events = %+v, want none", events)
	}
}

// FEAT-004-T04.9-AC-07: with no active release a change that sends the
// starting place is unavailable even when its dates are invalid, and any other
// change is accepted without an evaluation.
func TestPatchWithoutAnActiveRelease(t *testing.T) {
	s := newStartServer(t)
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00"})
	s.exec(`UPDATE checked_releases SET is_active = false`)

	unavailable := s.patch(t, linhID, readOne, change(1, `"startingPlaceId":"p001","days":[{"date":"2026-12-12","opensAtMinute":600,"closesAtMinute":600}]`))
	s.documentedAs(t, sessionItem, "patch", "503", unavailable)
	if input, _ := s.revisions(readOne); input != 1 {
		t.Errorf("input revision = %d, want 1: nothing changed", input)
	}

	window := s.patch(t, linhID, readOne, change(1, `"days":[{"date":"2026-12-12","opensAtMinute":540,"closesAtMinute":1200},{"date":"2026-12-13","opensAtMinute":480,"closesAtMinute":1260}]`))
	s.documentedAs(t, sessionItem, "patch", "200", window)
	body := decode(t, window)
	if body["evaluationStatus"] != "unavailable" || body["evaluation"] != nil || body["inputRevision"] != float64(2) {
		t.Errorf("session = %s, want unavailable, no evaluation and input revision 2", window.Body.String())
	}
}

// An input change that rewrites the draft is refused when the draft it was
// evaluated against is no longer the stored one, so a draft edit that landed
// between the read and the write is never lost. A change that does not pin the
// draft is not affected.
func TestEditSessionRefusesAnInputChangeBasedOnAnOlderDraft(t *testing.T) {
	s := newStartServer(t)
	s.insert(sessionRow{id: readOne, updated: "2026-12-06 03:00:00+00", inputRevision: 1, draftRevision: 5, draft: stoppedDraft})
	store := postgres.PlanningSessions{Pool: s.pool}
	request := planning.RequestDocument{V: 1, StartingPlaceID: "p017", ParticipantIDs: []string{linhID}, Days: []planning.DayDocument{{Date: saturday, OpensAtMinute: 480, ClosesAtMinute: 1260}}}
	draft := planning.DraftDocument{V: 1, Itinerary: []planning.DraftDate{}}
	edit := planning.SessionEdit{
		SessionID: readOne, CreatorID: linhID, Basis: planning.InputBasis, ExpectedRevision: 1, ExpectedDraftRevision: 4,
		Request: &request, Draft: &draft, AdvanceInput: true, AdvanceDraft: true, Event: planning.EventInputsChanged, At: time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC),
	}

	current, err := store.EditSession(context.Background(), edit)

	if !errors.Is(err, planning.ErrRevisionStale) || current.DraftRevision != 5 || current.InputRevision != 1 {
		t.Fatalf("err = %v, current revisions %d / %d; want ErrRevisionStale with the current 1 / 5", err, current.InputRevision, current.DraftRevision)
	}
	if stored, revision := s.storedDraft(readOne); revision != 5 || !strings.Contains(stored, stopP001) {
		t.Errorf("stored draft %s at revision %d, want it unchanged", stored, revision)
	}
	if input, _ := s.revisions(readOne); input != 1 || len(s.eventsOf(readOne)) != 0 {
		t.Errorf("input revision %d, events %+v; want nothing written", input, s.eventsOf(readOne))
	}

	edit.ExpectedDraftRevision = 5
	if _, err := store.EditSession(context.Background(), edit); err != nil {
		t.Fatalf("with the current draft revision: %v", err)
	}
	if input, draftRevision := s.revisions(readOne); input != 2 || draftRevision != 6 {
		t.Errorf("revisions = %d / %d, want 2 / 6", input, draftRevision)
	}

	edit.ExpectedRevision, edit.ExpectedDraftRevision, edit.AdvanceDraft, edit.Draft = 2, 0, false, nil
	if _, err := store.EditSession(context.Background(), edit); err != nil {
		t.Fatalf("with no draft revision pinned: %v", err)
	}
}

// A draft edit and the removal of a participant that run at the same time are
// each stored or refused whole, and the draft that is stored never loses what the
// other one wrote.
func TestConcurrentDraftEditAndParticipantRemovalLoseNothing(t *testing.T) {
	for round := range 6 {
		s := newStartServer(t)
		s.seedSaigonWeekend()
		id := s.startGroupSession(t, linhID)
		first := s.put(t, linhID, id, edit(1, saturday, stopJSON("", "p002", 540, 630, minhSelection)))
		s.documentedAs(t, draftItem, "put", "200", first)
		stopID := stopsOf(t, decode(t, first))[0]["stopId"].(string)

		var wg sync.WaitGroup
		var putResponse, patchResponse *httptest.ResponseRecorder
		start := make(chan struct{})
		wg.Go(func() {
			<-start
			putResponse = s.put(t, linhID, id, edit(2, saturday, stopJSON(stopID, "p002", 540, 630, minhSelection), stopJSON("", "p001", 660, 720, "")))
		})
		wg.Go(func() {
			<-start
			patchResponse = s.patch(t, linhID, id, change(1, participantsJSON(linhID, anID)))
		})
		close(start)
		wg.Wait()

		draft, _ := s.storedDraft(id)
		stops := strings.Count(draft, `"stopId"`)
		hasMinh := strings.Contains(draft, "p002-m2")
		switch {
		case putResponse.Code == http.StatusOK && patchResponse.Code == http.StatusOK:
			if stops != 2 || hasMinh {
				t.Errorf("round %d: both succeeded but the draft is %s: want both stops and no selection of Minh", round, draft)
			}
		case putResponse.Code == http.StatusOK && patchResponse.Code == http.StatusConflict:
			if stops != 2 || !hasMinh {
				t.Errorf("round %d: the edit won but the draft is %s", round, draft)
			}
		case putResponse.Code == http.StatusConflict && patchResponse.Code == http.StatusOK:
			if stops != 1 || hasMinh {
				t.Errorf("round %d: the removal won but the draft is %s", round, draft)
			}
		default:
			t.Errorf("round %d: edit %d %s, removal %d %s", round, putResponse.Code, putResponse.Body.String(), patchResponse.Code, patchResponse.Body.String())
		}
		if got := s.storedParticipants(id); patchResponse.Code == http.StatusOK && !slices.Equal(got, []string{linhID, anID}) {
			t.Errorf("round %d: participants = %v after the removal", round, got)
		}
	}
}
