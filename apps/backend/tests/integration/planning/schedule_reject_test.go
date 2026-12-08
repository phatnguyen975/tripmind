//go:build integration

package planningintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
)

// rejectedSave is what a refused Save must leave behind: the session as it was.
type sessionSnapshot struct {
	updatedAt time.Time
	draft     string
	events    int
}

func (s *startServer) snapshot(session string) sessionSnapshot {
	s.t.Helper()
	draft, _ := s.storedDraft(session)
	return sessionSnapshot{
		updatedAt: s.updatedAt(session), draft: draft,
		events: s.countRows(`SELECT count(*) FROM planning_events WHERE session_id = $1`, session),
	}
}

// assertUntouched checks that a refused Save changed nothing of the session and
// stored no schedule or replay mapping. It does not look at the events: some
// rejections record one.
func (s *startServer) assertUntouched(t *testing.T, review reviewed, before sessionSnapshot) {
	t.Helper()
	s.assertNothingSaved(t, review)
	after := s.snapshot(review.session)
	if !after.updatedAt.Equal(before.updatedAt) || after.draft != before.draft {
		t.Errorf("the session changed: updated_at %s -> %s, draft %s -> %s", before.updatedAt, after.updatedAt, before.draft, after.draft)
	}
}

// assertNoNewEvent checks that a rejection recorded no event.
func (s *startServer) assertNoNewEvent(t *testing.T, review reviewed, before sessionSnapshot) {
	t.Helper()
	if after := s.snapshot(review.session); after.events != before.events {
		t.Errorf("events = %d, want the %d it had: this rejection records none", after.events, before.events)
	}
}

// eventsOfKind returns the session's events of a kind in order.
func (s *startServer) eventsOfKind(session, kind string) []eventRow {
	s.t.Helper()
	var found []eventRow
	for _, event := range s.eventsOf(session) {
		if event.kind == kind {
			found = append(found, event)
		}
	}
	return found
}

// detailOf decodes the detail of an event.
func detailOf(t *testing.T, event eventRow) map[string]any {
	t.Helper()
	var detail map[string]any
	if err := json.Unmarshal([]byte(event.detail), &detail); err != nil {
		t.Fatalf("event detail %q: %v", event.detail, err)
	}
	return detail
}

// assertNoPersonalData checks that no event of the session holds a name, an
// email address or a cap.
func (s *startServer) assertNoPersonalData(t *testing.T, session string) {
	t.Helper()
	for _, event := range s.eventsOf(session) {
		for _, leak := range []string{"Linh", "Minh", "An", "@", "800000", "500000"} {
			if strings.Contains(event.detail, leak) {
				t.Errorf("%s event detail %s holds %q", event.kind, event.detail, leak)
			}
		}
	}
}

func codesOf(t *testing.T, detail map[string]any) []string {
	t.Helper()
	list, ok := detail["codes"].([]any)
	if !ok {
		t.Fatalf("detail %v has no codes list", detail)
	}
	codes := []string{}
	for _, code := range list {
		codes = append(codes, code.(string))
	}
	return codes
}

// brokenDraft is a draft with a travel gap at p015 and a stop at p023 with no
// option, so its Save is refused for both.
func (s *startServer) brokenDraft(t *testing.T) string {
	t.Helper()
	session := s.startSession(t)
	response := s.put(t, linhID, session, edit(1, saturday,
		stopJSON("", "p001", 540, 600, selecting(linhID, optionP001D1)),
		stopJSON("", "p015", 603, 660, selecting(linhID, "p015-m2")),
		stopJSON("", "p023", 840, 900, "")))
	if response.Code != http.StatusOK {
		t.Fatalf("draft = %d %s", response.Code, response.Body.String())
	}
	return session
}

// FEAT-004-T05.4-AC-01: a Save is refused before it reads any session when the
// caller is not an active member or the request cannot be read, and nothing is
// recorded.
func TestSaveRefusesWhatItCannotReadBeforeLookingAtTheSession(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	before := s.snapshot(session)
	good := review.body()

	t.Run("access", func(t *testing.T) {
		signedOut := s.save(t, "", saveKey, good)
		s.documentedAs(t, schedulesItem, "post", "401", signedOut)
		if got := problemType(t, signedOut); got != "invalid-access-token" {
			t.Errorf("signed out: %s, want invalid-access-token", got)
		}
		invalid := s.save(t, "", saveKey, good, "Authorization: Bearer not-a-token")
		s.documentedAs(t, schedulesItem, "post", "401", invalid)
		for name, account := range map[string]string{"suspended": suspendedID, "pending": pendingID, "business": businessID, "administrator": adminID} {
			response := s.save(t, account, saveKey, good)
			s.documentedAs(t, schedulesItem, "post", "403", response)
			if got := problemType(t, response); got != "access-denied" {
				t.Errorf("%s: %s, want access-denied", name, got)
			}
		}
	})

	t.Run("media type and JSON", func(t *testing.T) {
		s.documentedAs(t, schedulesItem, "post", "415", s.save(t, linhID, saveKey, good, "Content-Type: text/plain"))
		malformed := s.save(t, linhID, saveKey, `{"sessionId":`)
		s.documentedAs(t, schedulesItem, "post", "400", malformed)
		if got := problemType(t, malformed); got != "invalid-json" {
			t.Errorf("malformed JSON: %s, want invalid-json", got)
		}
	})

	t.Run("Idempotency-Key", func(t *testing.T) {
		for name, key := range map[string]string{
			"missing": "", "15 characters": strings.Repeat("k", 15), "129 characters": strings.Repeat("k", 129), "a dot": "save-key.linh.0001",
		} {
			response := s.save(t, linhID, key, good)
			s.documentedAs(t, schedulesItem, "post", "400", response)
			if got := problemType(t, response); got != "invalid-idempotency-key" {
				t.Errorf("%s: %s, want invalid-idempotency-key", name, got)
			}
		}
	})

	s.assertUntouched(t, review, before)
	s.assertNoNewEvent(t, review, before)
}

// FEAT-004-T05.4-AC-01 (continued): a body that is not the documented one is a
// 422 with the field's pointer, not a 404.
func TestSaveRefusesAnInvalidBodyWithItsPointers(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	before := s.snapshot(session)
	body := func(sessionID, input, draft, digest string, extra string) string {
		return `{"sessionId":` + sessionID + `,"inputRevision":` + input + `,"draftRevision":` + draft + `,"estimateDigest":` + digest + extra + `}`
	}
	quoted := func(text string) string { raw, _ := json.Marshal(text); return string(raw) }
	valid := []string{quoted(session), itoa(review.input), itoa(review.draft), quoted(review.digest)}

	tests := []struct {
		name, body, pointer string
	}{
		{"a missing sessionId", `{"inputRevision":1,"draftRevision":2,"estimateDigest":"e1.x"}`, "/sessionId"},
		{"a malformed sessionId", body(quoted("not-a-session"), valid[1], valid[2], valid[3], ""), "/sessionId"},
		{"an inputRevision of 0", body(valid[0], "0", valid[2], valid[3], ""), "/inputRevision"},
		{"a draftRevision of 0", body(valid[0], valid[1], "0", valid[3], ""), "/draftRevision"},
		{"an empty estimateDigest", body(valid[0], valid[1], valid[2], `""`, ""), "/estimateDigest"},
		{"an unknown field", body(valid[0], valid[1], valid[2], valid[3], `,"scheduleId":"x"`), "/scheduleId"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			response := s.save(t, linhID, saveKey, tc.body)
			s.documentedAs(t, schedulesItem, "post", "422", response)
			if got := problemType(t, response); got != "invalid-input" || !reflect.DeepEqual(pointers(t, response), []string{tc.pointer}) {
				t.Errorf("problem %s with pointers %v, want invalid-input at %s", got, pointers(t, response), tc.pointer)
			}
		})
	}
	s.assertUntouched(t, review, before)
	s.assertNoNewEvent(t, review, before)
}

// FEAT-004-T05.4-AC-02: a session that does not exist and one that is not the
// caller's are one 404, including a group session saved by another member.
func TestSaveAnotherCreatorsOrMissingSessionIsOneNotFound(t *testing.T) {
	s := newGroupSaveServer(t)
	session := s.groupDraft(t, linhID, nil, "p015", "")
	review := s.reviewAs(t, linhID, session)
	before := s.snapshot(session)
	unknown := review
	unknown.session = "00000000-0000-4000-8000-00000000dead"

	missing := s.save(t, linhID, saveKey, unknown.body())
	s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'bao@example.test', 'Bao', 'member', 'active', 'hash', now())`, baoID)
	byBao := s.save(t, baoID, saveKey, review.body())
	byMinh := s.save(t, minhID, saveKey, review.body())

	for name, response := range map[string]*httptest.ResponseRecorder{"unknown": missing, "Bao": byBao, "Minh": byMinh} {
		s.documentedAs(t, schedulesItem, "post", "404", response)
		if got := problemType(t, response); got != "planning-session-not-found" {
			t.Errorf("%s: %s, want planning-session-not-found", name, got)
		}
		if response.Body.String() != missing.Body.String() {
			t.Errorf("%s body %s differs from the unknown session's %s", name, response.Body.String(), missing.Body.String())
		}
	}
	s.assertUntouched(t, review, before)
	s.assertNoNewEvent(t, review, before)
}

// FEAT-004-T05.4-AC-03: a cancelled session is closed whatever the release or
// the revisions say.
func TestSaveACancelledSessionIsClosedBeforeAnythingElse(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	if cancelled := s.send(t, http.MethodPost, "/planning-sessions/"+session+"/cancellation", linhID); cancelled.Code != http.StatusOK {
		t.Fatalf("cancel = %d %s", cancelled.Code, cancelled.Body.String())
	}
	s.exec(`UPDATE checked_releases SET is_active = false`)
	stale := review
	stale.draft--
	before := s.snapshot(session)

	for name, submission := range map[string]reviewed{"current revisions": review, "stale revisions": stale} {
		response := s.save(t, linhID, saveKey, submission.body())
		s.documentedAs(t, schedulesItem, "post", "409", response)
		body := decode(t, response)
		if problemType(t, response) != "planning-session-closed" || body["state"] != "cancelled" {
			t.Errorf("%s with no release: %s, state %v; want 409 planning-session-closed, cancelled", name, problemType(t, response), body["state"])
		}
	}
	if n := s.countRows(`SELECT count(*) FROM schedules`) + s.countRows(`SELECT count(*) FROM schedule_save_requests`); n != 0 {
		t.Errorf("stored rows = %d, want none", n)
	}
	after := s.snapshot(session)
	input, draft := s.revisions(session)
	if !after.updatedAt.Equal(before.updatedAt) || after.draft != before.draft || input != review.input || draft != review.draft || s.stateOf(session) != "cancelled" {
		t.Errorf("the cancelled session changed: updated_at %s -> %s, revisions %d and %d, state %s", before.updatedAt, after.updatedAt, input, draft, s.stateOf(session))
	}
	s.assertNoNewEvent(t, review, before)
}

// FEAT-004-T05.4-AC-04: with no active release a Save is unavailable, stale or
// not, and nothing changes.
func TestSaveWithoutAnActiveReleaseIsUnavailable(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	stale := review
	stale.draft--
	s.exec(`UPDATE checked_releases SET is_active = false`)
	before := s.snapshot(session)

	for name, submission := range map[string]reviewed{"valid": review, "stale": stale} {
		response := s.save(t, linhID, saveKey, submission.body())
		s.documentedAs(t, schedulesItem, "post", "503", response)
		if got := problemType(t, response); got != "places-unavailable" {
			t.Errorf("%s: %s, want places-unavailable", name, got)
		}
	}
	s.assertUntouched(t, review, before)
	s.assertNoNewEvent(t, review, before)
}

// FEAT-004-T05.4-AC-05: revisions that are no longer current are a 409 with the
// current values, and they come before the rules.
func TestSaveRefusesStaleRevisionsWithTheCurrentDraft(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	// A change of the trip inputs gives the session an input revision to fall behind.
	if changed := s.patch(t, linhID, session, change(1, `"individualBudgetVnd":900000`)); changed.Code != http.StatusOK {
		t.Fatalf("budget change = %d %s", changed.Code, changed.Body.String())
	}
	review := s.review(t, session)
	before := s.snapshot(session)

	staleDraft := review
	staleDraft.draft--
	staleInput := review
	staleInput.input--
	for name, submission := range map[string]reviewed{"draft": staleDraft, "input": staleInput} {
		response := s.save(t, linhID, saveKey, submission.body())
		s.documentedAs(t, schedulesItem, "post", "409", response)
		body := decode(t, response)
		current, _ := body["currentDraft"].(map[string]any)
		if problemType(t, response) != "planning-revision-stale" || body["currentInputRevision"] != float64(review.input) ||
			current == nil || current["draftRevision"] != float64(review.draft) {
			t.Errorf("stale %s: %s, %s; want planning-revision-stale with revisions %d and %d", name, problemType(t, response), response.Body.String(), review.input, review.draft)
		}
	}
	s.assertUntouched(t, review, before)

	// A stale Save of a draft that also breaks rules is stale, not invalid.
	broken := s.brokenDraft(t)
	brokenReview := s.review(t, broken)
	brokenBefore := s.snapshot(broken)
	staleBroken := brokenReview
	staleBroken.draft--
	response := s.save(t, linhID, saveKey, staleBroken.body())
	s.documentedAs(t, schedulesItem, "post", "409", response)
	if got := problemType(t, response); got != "planning-revision-stale" {
		t.Errorf("stale and invalid: %s, want planning-revision-stale", got)
	}
	s.assertUntouched(t, brokenReview, brokenBefore)
}

// FEAT-004-T05.4-AC-06: every violation is listed with the evaluation, in the
// language of the request, and the rules come before the estimate.
func TestSaveRefusesADraftThatBreaksRulesWithEveryViolation(t *testing.T) {
	s := newSaveServer(t)
	session := s.brokenDraft(t)
	review := s.review(t, session)
	before := s.snapshot(session)

	english := s.save(t, linhID, saveKey, review.body(), "Accept-Language: en")
	vietnamese := s.save(t, linhID, saveKey, review.body())
	other := review
	other.digest = "e1.not-the-reviewed-estimate"
	otherDigest := s.save(t, linhID, saveKey, other.body(), "Accept-Language: en")

	for name, response := range map[string]*httptest.ResponseRecorder{"English": english, "Vietnamese": vietnamese, "another digest": otherDigest} {
		s.documentedAs(t, schedulesItem, "post", "422", response)
		body := decode(t, response)
		if got := problemType(t, response); got != "schedule-invalid" || !reflect.DeepEqual(problemViolationCodes(body), []string{"travelGap", "visitChargeUnresolved"}) {
			t.Errorf("%s: %s with %v, want schedule-invalid with travelGap and visitChargeUnresolved", name, got, problemViolationCodes(body))
		}
		if body["evaluation"].(map[string]any)["saveable"] != false {
			t.Errorf("%s: the evaluation is saveable", name)
		}
	}
	first := func(response *httptest.ResponseRecorder) string {
		return decode(t, response)["violations"].([]any)[0].(map[string]any)["message"].(string)
	}
	if en, vi := first(english), first(vietnamese); !strings.HasPrefix(en, "There is not enough time") || !strings.HasPrefix(vi, "Không đủ thời gian") {
		t.Errorf("messages %q and %q, want English with en and Vietnamese without", en, vi)
	}
	s.assertUntouched(t, review, before)
}

// FEAT-004-T05.4-AC-07: a draft without stops reports scheduleEmpty and cannot
// be saved.
func TestSaveRefusesAnEmptyDraft(t *testing.T) {
	s := newSaveServer(t)
	session := s.startSession(t)
	review := s.review(t, session)
	if review.saveable {
		t.Fatalf("the evaluation of an empty draft is saveable, want scheduleEmpty")
	}
	evaluation := decode(t, s.send(t, http.MethodGet, "/planning-sessions/"+session+"/evaluation", linhID))
	if codes := problemViolationCodes(evaluation); !reflect.DeepEqual(codes, []string{"scheduleEmpty"}) {
		t.Errorf("evaluation violations = %v, want scheduleEmpty", codes)
	}
	before := s.snapshot(session)

	response := s.save(t, linhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "422", response)
	if got := problemViolationCodes(decode(t, response)); problemType(t, response) != "schedule-invalid" || !reflect.DeepEqual(got, []string{"scheduleEmpty"}) {
		t.Errorf("empty draft: %s with %v, want schedule-invalid with scheduleEmpty alone", problemType(t, response), got)
	}
	s.assertUntouched(t, review, before)
}

// r2 is hcm-r2 with the add-on p001-d1 repriced.
func releaseR2(price int64) *release {
	spec := saveRelease()
	spec.version = "hcm-r2"
	spec.edit = func(r *dataimport.Checked) {
		guide := price
		r.Options = append(r.Options, dataimport.Option{ID: optionP001D1, PlaceID: "p001", Name: "Hướng dẫn viên", Kind: "service", Price: &guide})
	}
	return spec
}

// FEAT-004-T05.4-AC-08: a price change after the review needs a new review, and
// the revised estimate saves.
func TestSaveAskForAnotherReviewAfterAPriceChange(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	if review.totalVnd != 90_000 {
		t.Fatalf("reviewed total = %v, want 90000", review.totalVnd)
	}
	s.publishRelease(*releaseR2(30_000))
	before := s.snapshot(session)

	response := s.save(t, linhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "409", response)
	body := decode(t, response)
	evaluation, _ := body["evaluation"].(map[string]any)
	if problemType(t, response) != "estimate-changed" || evaluation == nil || evaluation["totalVnd"] != float64(95_000) || evaluation["estimateDigest"] == review.digest {
		t.Fatalf("problem %s, evaluation %v; want estimate-changed with total 95000 and a new digest", problemType(t, response), evaluation)
	}
	if _, has := body["violations"]; has {
		t.Errorf("estimate-changed carries violations: %v", body["violations"])
	}
	s.assertUntouched(t, review, before)

	revised := review
	revised.digest = evaluation["estimateDigest"].(string)
	saved := s.save(t, linhID, saveKey, revised.body())
	s.documentedAs(t, schedulesItem, "post", "201", saved)
	schedule := decode(t, saved)
	if schedule["release"].(map[string]any)["version"] != "hcm-r2" || schedule["participants"].([]any)[0].(map[string]any)["estimateVnd"] != float64(95_000) {
		t.Errorf("schedule = %v, want Linh at 95000 on hcm-r2", schedule)
	}
}

// FEAT-004-T05.4-AC-10: the stale, invalid and changed-estimate rejections are
// recorded for the session's current revisions and carry only the reason and
// the codes.
func TestSaveRecordsItsRejectionsAsEvents(t *testing.T) {
	s := newSaveServer(t)

	t.Run("stale revisions", func(t *testing.T) {
		session, _, _ := s.linhsSpecDraft(t)
		review := s.review(t, session)
		stale := review
		stale.draft--
		before := s.snapshot(session)

		s.save(t, linhID, saveKey, stale.body())

		rejected := s.eventsOfKind(session, "save_rejected")
		if len(rejected) != 1 || rejected[0].input != review.input || rejected[0].draft != review.draft {
			t.Fatalf("save_rejected events = %+v, want one at revisions %d and %d", rejected, review.input, review.draft)
		}
		if detail := detailOf(t, rejected[0]); detail["reason"] != "planning-revision-stale" || detail["codes"] != nil {
			t.Errorf("detail = %v, want reason planning-revision-stale and no codes", detail)
		}
		if after := s.snapshot(session); after.events != before.events+1 {
			t.Errorf("events %d -> %d, want one more", before.events, after.events)
		}
		s.assertNoPersonalData(t, session)
	})

	t.Run("a draft that breaks rules", func(t *testing.T) {
		session := s.brokenDraft(t)
		review := s.review(t, session)
		if n := len(s.eventsOfKind(session, "violations_observed")); n != 1 {
			t.Fatalf("violations_observed after the edit = %d, want 1", n)
		}

		s.save(t, linhID, saveKey, review.body())
		s.save(t, linhID, saveKey, review.body())

		rejected := s.eventsOfKind(session, "save_rejected")
		if len(rejected) != 2 {
			t.Fatalf("save_rejected events = %d, want one per attempt", len(rejected))
		}
		for _, event := range rejected {
			detail := detailOf(t, event)
			if detail["reason"] != "schedule-invalid" || !reflect.DeepEqual(codesOf(t, detail), []string{"travelGap", "visitChargeUnresolved"}) {
				t.Errorf("detail = %v, want schedule-invalid with travelGap and visitChargeUnresolved", detail)
			}
		}
		if n := len(s.eventsOfKind(session, "violations_observed")); n != 1 {
			t.Errorf("violations_observed = %d after two attempts, want the one of the edit", n)
		}
		s.assertNoPersonalData(t, session)
	})

	t.Run("a draft without stops", func(t *testing.T) {
		session := s.startSession(t)
		review := s.review(t, session)

		s.save(t, linhID, saveKey, review.body())

		rejected := s.eventsOfKind(session, "save_rejected")
		if len(rejected) != 1 || !reflect.DeepEqual(codesOf(t, detailOf(t, rejected[0])), []string{}) {
			t.Fatalf("save_rejected = %+v, want one with empty codes", rejected)
		}
		if n := len(s.eventsOfKind(session, "violations_observed")); n != 0 {
			t.Errorf("violations_observed = %d, want none for scheduleEmpty alone", n)
		}
	})

	t.Run("a changed estimate", func(t *testing.T) {
		changing := newSaveServer(t)
		session, _, _ := changing.linhsSpecDraft(t)
		review := changing.review(t, session)
		changing.publishRelease(*releaseR2(30_000))

		changing.save(t, linhID, saveKey, review.body())

		rejected := changing.eventsOfKind(session, "save_rejected")
		if len(rejected) != 1 || detailOf(t, rejected[0])["reason"] != "estimate-changed" {
			t.Fatalf("save_rejected = %+v, want one with reason estimate-changed", rejected)
		}
		changing.assertNoPersonalData(t, session)
	})
}

// FEAT-004-T05.4-AC-10 (D-10): a violation that only appears at Save, with the
// revisions unchanged, is recorded for the revision pair by the Save attempt.
func TestSaveRecordsAViolationThatOnlyAppearsAtSave(t *testing.T) {
	s := newGroupSaveServer(t)
	session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p015", optionP015D9)
	review := s.reviewAs(t, minhID, session)
	if n := len(s.eventsOfKind(session, "violations_observed")); n != 0 {
		t.Fatalf("violations_observed before the budget cut = %d, want none", n)
	}
	s.exec(`UPDATE travel_groups SET budget_vnd = 2500000 WHERE id = $1`, groupID)

	s.save(t, minhID, groupSaveKey, review.body())

	observed := s.eventsOfKind(session, "violations_observed")
	if len(observed) != 1 || observed[0].input != review.input || observed[0].draft != review.draft ||
		!reflect.DeepEqual(codesOf(t, detailOf(t, observed[0])), []string{"groupBudgetExceeded"}) {
		t.Fatalf("violations_observed = %+v, want one for revisions %d and %d with groupBudgetExceeded", observed, review.input, review.draft)
	}
	rejected := s.eventsOfKind(session, "save_rejected")
	if len(rejected) != 1 || detailOf(t, rejected[0])["reason"] != "schedule-invalid" {
		t.Fatalf("save_rejected = %+v, want one schedule-invalid", rejected)
	}
	s.assertNoPersonalData(t, session)
}

// FEAT-004-T05.4-AC-11: the scripted journey of a Manual Mode plan leaves its
// events in order. A replay adding no event is proved with the replay, in
// FEAT-004-T05.5.
func TestSaveJourneyLeavesItsEventsInOrder(t *testing.T) {
	s := newSaveServer(t)
	session := s.startSession(t)
	first := s.put(t, linhID, session, edit(1, saturday, stopJSON("", "p001", 540, 600, "")))
	second := s.put(t, linhID, session, edit(2, saturday, stopJSON(stopsOf(t, decode(t, first))[0]["stopId"].(string), "p001", 540, 600, ""), stopJSON("", "p015", 610, 660, "")))
	ids := []string{}
	for _, stop := range stopsOf(t, decode(t, second)) {
		ids = append(ids, stop["stopId"].(string))
	}
	third := s.put(t, linhID, session, edit(3, saturday, stopJSON(ids[0], "p001", 540, 600, ""), stopJSON(ids[1], "p015", 601, 660, "")))
	if third.Code != http.StatusOK {
		t.Fatalf("third edit = %d %s", third.Code, third.Body.String())
	}
	fourth := s.put(t, linhID, session, edit(4, saturday, stopJSON(ids[0], "p001", 540, 600, ""), stopJSON(ids[1], "p015", 610, 660, "")))
	if fourth.Code != http.StatusOK {
		t.Fatalf("fourth edit = %d %s", fourth.Code, fourth.Body.String())
	}
	review := s.review(t, session)

	saved := s.save(t, linhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "201", saved)
	var kinds []string
	for _, event := range s.eventsOf(session) {
		kinds = append(kinds, event.kind)
	}
	want := []string{"planning_started", "draft_edited", "draft_edited", "draft_edited", "violations_observed", "draft_edited", "save_accepted"}
	if !slices.Equal(kinds, want) {
		t.Fatalf("events = %v, want %v", kinds, want)
	}
	observed := s.eventsOfKind(session, "violations_observed")
	if !reflect.DeepEqual(codesOf(t, detailOf(t, observed[0])), []string{"travelGap"}) || observed[0].draft != 4 {
		t.Errorf("violations_observed = %+v, want travelGap for the third edit", observed[0])
	}
	var ordered bool
	if err := s.conn.QueryRow(s.ctx, `SELECT bool_and(sequence_no > prev_no AND occurred_at >= prev_at)
		FROM (SELECT sequence_no, occurred_at, lag(sequence_no, 1, 0) OVER w AS prev_no, lag(occurred_at, 1, '-infinity'::timestamptz) OVER w AS prev_at
		      FROM planning_events WHERE session_id = $1 WINDOW w AS (ORDER BY sequence_no)) e`, session).Scan(&ordered); err != nil || !ordered {
		t.Errorf("events are in increasing order with server times: %t, %v", ordered, err)
	}
}
