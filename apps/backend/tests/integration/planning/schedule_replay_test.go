//go:build integration

package planningintegration

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
)

const (
	reusedKeyReason = "idempotency-key-reused"
	// gateTimeout bounds how long a held Save waits for the others, so a build
	// that never lets them meet fails the test and does not hang it.
	gateTimeout = 10 * time.Second
)

// saveProbe counts how often the Saves reached each point of their transaction
// and can hold a number of them at one point until they have all arrived.
type saveProbe struct {
	mu       sync.Mutex
	reached  map[postgres.SavePoint]int
	holdAt   postgres.SavePoint
	holdFor  int
	arrived  int
	released chan struct{}
}

// hold makes the next n Saves that reach the point wait there until all n have
// arrived.
func (p *saveProbe) hold(point postgres.SavePoint, n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.holdAt, p.holdFor, p.arrived, p.released = point, n, 0, make(chan struct{})
}

// pause holds every Save that reaches the point until resume.
func (p *saveProbe) pause(point postgres.SavePoint) { p.hold(point, 1<<30) }

// open lets the held Saves go. The caller holds the lock.
func (p *saveProbe) open() {
	select {
	case <-p.released:
	default:
		close(p.released)
	}
}

// resume lets the held Saves go, whether or not they have all arrived.
func (p *saveProbe) resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.released != nil {
		p.open()
	}
}

// waitFor blocks until n Saves have reached the point.
func (p *saveProbe) waitFor(t *testing.T, point postgres.SavePoint, n int) {
	t.Helper()
	deadline := time.Now().Add(gateTimeout)
	for p.count(point) < n {
		if time.Now().After(deadline) {
			t.Fatalf("%d Saves never reached %s", n, point)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (p *saveProbe) hook(ctx context.Context, point postgres.SavePoint) error {
	p.mu.Lock()
	if p.reached == nil {
		p.reached = map[postgres.SavePoint]int{}
	}
	p.reached[point]++
	var wait chan struct{}
	if p.holdFor > 0 && point == p.holdAt {
		if p.arrived++; p.arrived == p.holdFor {
			p.open()
		}
		wait = p.released
	}
	p.mu.Unlock()
	if wait == nil {
		return nil
	}
	select {
	case <-wait:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(gateTimeout):
		return errors.New("the Saves held at " + string(point) + " never all arrived")
	}
}

func (p *saveProbe) count(point postgres.SavePoint) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reached[point]
}

// newProbedSaveServer is the Save server whose transactions report to the probe.
func newProbedSaveServer(t *testing.T, probe *saveProbe) *startServer {
	t.Helper()
	return newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), release: saveRelease(),
		source: &forecasts{forecast: forecastOn(controlledNow)}, hook: probe.hook,
	})
}

// concurrently runs n requests at once and returns their responses in order.
func concurrently(n int, send func(i int) *httptest.ResponseRecorder) []*httptest.ResponseRecorder {
	responses := make([]*httptest.ResponseRecorder, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses[i] = send(i)
		}()
	}
	wg.Wait()
	return responses
}

func statusesOf(responses []*httptest.ResponseRecorder) []int {
	codes := make([]int, len(responses))
	for i, response := range responses {
		codes[i] = response.Code
	}
	slices.Sort(codes)
	return codes
}

// sameBody checks that two responses carry the same JSON document.
func sameBody(t *testing.T, what string, got, want *httptest.ResponseRecorder) {
	t.Helper()
	if !reflect.DeepEqual(decode(t, got), decode(t, want)) {
		t.Errorf("%s differs from the original:\n got %s\nwant %s", what, got.Body.String(), want.Body.String())
	}
}

// FEAT-004-T05.5-AC-01: repeating an accepted Save returns the original group
// schedule, stores nothing new, records no event and never shows a cap.
func TestSaveReplayReturnsTheOriginalGroupScheduleWithoutCaps(t *testing.T) {
	s := newGroupSaveServer(t)
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 800000 WHERE group_id = $1 AND account_id = $2`, groupID, linhID)
	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 400000 WHERE group_id = $1 AND account_id = $2`, groupID, anID)
	session := s.groupDraft(t, linhID, []string{linhID, minhID}, "p001", optionP001D1)
	review := s.reviewAs(t, linhID, session)
	first := s.save(t, linhID, saveKey, review.body())
	s.documentedAs(t, schedulesItem, "post", "201", first)

	replay := s.save(t, linhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "200", replay)
	if decode(t, replay)["scheduleId"] != decode(t, first)["scheduleId"] {
		t.Errorf("replay scheduleId = %v, want %v", decode(t, replay)["scheduleId"], decode(t, first)["scheduleId"])
	}
	sameBody(t, "the replay", replay, first)
	for _, leak := range []string{"800000", "400000"} {
		if strings.Contains(replay.Body.String(), leak) {
			t.Errorf("the replay contains %s: %s", leak, replay.Body.String())
		}
	}
	for table, want := range map[string]int{"schedules": 1, "schedule_save_requests": 1} {
		if n := s.countRows(`SELECT count(*) FROM ` + table); n != want {
			t.Errorf("%s holds %d rows, want %d", table, n, want)
		}
	}
	if n := len(s.eventsOfKind(session, "save_accepted")); n != 1 {
		t.Errorf("save_accepted events = %d, want 1", n)
	}
	if n := len(s.eventsOfKind(session, "save_rejected")); n != 0 {
		t.Errorf("save_rejected events = %d, want none: a replay is not a rejection", n)
	}
	s.assertNoPersonalData(t, session)
}

// FEAT-004-T05.5-AC-02: a replay is answered before the active release is
// looked at, so it still works when no release is active.
func TestSaveReplayStillAnswersWhenNoReleaseIsActive(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	first := s.save(t, linhID, saveKey, review.body())
	s.documentedAs(t, schedulesItem, "post", "201", first)
	s.exec(`UPDATE checked_releases SET is_active = false`)

	replay := s.save(t, linhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "200", replay)
	sameBody(t, "the replay", replay, first)
}

// FEAT-004-T05.5-AC-03 (probe P3 through the backend): two identical Saves that
// both passed the replay pre-check commit one schedule. One answers 201 and the
// other, which waits for the session lock, resolves to a 200 replay.
func TestSaveConcurrentIdenticalSavesCommitOneSchedule(t *testing.T) {
	probe := &saveProbe{}
	s := newGroupSaveServerWith(t, probe.hook)
	for run := range 10 {
		session := s.groupDraft(t, linhID, []string{linhID, minhID}, "p001", optionP001D1)
		review := s.reviewAs(t, linhID, session)
		key := fmt.Sprintf("save-key-linh-p3-%02d", run)
		probe.hold(postgres.SavePointAfterReplayCheck, 2)

		responses := concurrently(2, func(int) *httptest.ResponseRecorder { return s.save(t, linhID, key, review.body()) })

		if got := statusesOf(responses); !reflect.DeepEqual(got, []int{http.StatusOK, http.StatusCreated}) {
			t.Fatalf("run %d: statuses = %v (%s | %s), want one 200 and one 201", run, got, responses[0].Body.String(), responses[1].Body.String())
		}
		if decode(t, responses[0])["scheduleId"] != decode(t, responses[1])["scheduleId"] {
			t.Errorf("run %d: the two answers name different schedules", run)
		}
		if n := s.countRows(`SELECT count(*) FROM schedules WHERE session_id = $1`, session); n != 1 {
			t.Errorf("run %d: schedules of the session = %d, want 1", run, n)
		}
		if n := len(s.eventsOfKind(session, "save_accepted")); n != 1 {
			t.Errorf("run %d: save_accepted events = %d, want 1", run, n)
		}
	}
}

// savedAndOpen is Linh's saved spec session with its key K1 and her second open
// session with the same draft.
type savedAndOpen struct {
	saved, open reviewed
	scheduleID  string
	first       *httptest.ResponseRecorder
}

func (s *startServer) linhSavedOneAndOpenedAnother(t *testing.T) savedAndOpen {
	t.Helper()
	savedSession, _, _ := s.linhsSpecDraft(t)
	saved := s.review(t, savedSession)
	first := s.save(t, linhID, saveKey, saved.body())
	s.documentedAs(t, schedulesItem, "post", "201", first)
	openSession, _, _ := s.linhsSpecDraft(t)
	return savedAndOpen{saved: saved, open: s.review(t, openSession), scheduleID: decode(t, first)["scheduleId"].(string), first: first}
}

// FEAT-004-T05.5-AC-04: a key that belongs to another submission or session is
// refused, another key for the saved session is refused as closed, and the saved
// schedule does not change.
func TestSaveKeyBoundToAnotherSubmissionIsRefused(t *testing.T) {
	s := newSaveServer(t)
	both := s.linhSavedOneAndOpenedAnother(t)

	otherDigest := both.saved
	otherDigest.digest = "e1.another-estimate"
	changed := s.save(t, linhID, saveKey, otherDigest.body())
	s.documentedAs(t, schedulesItem, "post", "409", changed)
	if got := problemType(t, changed); got != reusedKeyReason {
		t.Errorf("same key, other estimate digest: %s, want %s", got, reusedKeyReason)
	}

	anotherKey := s.save(t, linhID, "save-key-linh-0002", both.saved.body())
	s.documentedAs(t, schedulesItem, "post", "409", anotherKey)
	closed := decode(t, anotherKey)
	if problemType(t, anotherKey) != "planning-session-closed" || closed["state"] != "saved" || closed["scheduleId"] != both.scheduleID {
		t.Errorf("another key for the saved session = %s, want planning-session-closed, saved, %s", anotherKey.Body.String(), both.scheduleID)
	}

	otherSession := s.save(t, linhID, saveKey, both.open.body())
	s.documentedAs(t, schedulesItem, "post", "409", otherSession)
	if got := problemType(t, otherSession); got != reusedKeyReason {
		t.Errorf("same key, other session: %s, want %s", got, reusedKeyReason)
	}
	if state := s.stateOf(both.open.session); state != "open" {
		t.Errorf("the other session is %s, want open", state)
	}

	if n := s.countRows(`SELECT count(*) FROM schedules`); n != 1 {
		t.Errorf("schedules = %d, want only the first", n)
	}
	sameBody(t, "the saved schedule", s.save(t, linhID, saveKey, both.saved.body()), both.first)
}

// FEAT-004-T05.5 (event rules of the approved plan): a reused key is recorded as
// a rejection of the open session it was used on, and as nothing on a saved
// session. A replay adds no event.
func TestSaveRecordsAReusedKeyOnlyForAnOpenSession(t *testing.T) {
	s := newSaveServer(t)
	both := s.linhSavedOneAndOpenedAnother(t)
	savedEvents := s.snapshot(both.saved.session).events

	otherDigest := both.saved
	otherDigest.digest = "e1.another-estimate"
	s.save(t, linhID, saveKey, otherDigest.body())
	s.save(t, linhID, saveKey, both.saved.body())
	if got := s.snapshot(both.saved.session).events; got != savedEvents {
		t.Errorf("the saved session has %d events, want the %d it had: nothing is recorded for it", got, savedEvents)
	}

	openBefore := s.snapshot(both.open.session)
	s.save(t, linhID, saveKey, both.open.body())

	rejections := s.eventsOfKind(both.open.session, "save_rejected")
	if len(rejections) != 1 {
		t.Fatalf("save_rejected events of the open session = %d, want 1", len(rejections))
	}
	detail := detailOf(t, rejections[0])
	if detail["reason"] != reusedKeyReason || len(detail) != 1 {
		t.Errorf("rejection detail = %v, want only the reason %s", detail, reusedKeyReason)
	}
	if got := s.snapshot(both.open.session).events; got != openBefore.events+1 {
		t.Errorf("events of the open session = %d, want %d", got, openBefore.events+1)
	}
	s.assertNoPersonalData(t, both.saved.session)
	s.assertNoPersonalData(t, both.open.session)
}

// FEAT-004-T05.5-AC-05 (probe P4b through the backend): the same key on two of
// Linh's sessions saves one of them and refuses the other.
func TestSaveSameKeyOnTwoSessionsSavesOnlyOne(t *testing.T) {
	s := newSaveServer(t)
	first, _, _ := s.linhsSpecDraft(t)
	second, _, _ := s.linhsSpecDraft(t)
	reviews := []reviewed{s.review(t, first), s.review(t, second)}

	responses := concurrently(2, func(i int) *httptest.ResponseRecorder { return s.save(t, linhID, saveKey, reviews[i].body()) })

	assertOneSavedOneKeyReused(t, s, reviews, responses)
}

// assertOneSavedOneKeyReused checks that exactly one of the sessions was saved
// with a 201 and the other was refused with a 409 key-reused and stayed open.
func assertOneSavedOneKeyReused(t *testing.T, s *startServer, reviews []reviewed, responses []*httptest.ResponseRecorder) {
	t.Helper()
	if got := statusesOf(responses); !reflect.DeepEqual(got, []int{http.StatusCreated, http.StatusConflict}) {
		t.Fatalf("statuses = %v (%s | %s), want one 201 and one 409", got, responses[0].Body.String(), responses[1].Body.String())
	}
	for i, response := range responses {
		if response.Code != http.StatusConflict {
			continue
		}
		if got := problemType(t, response); got != reusedKeyReason {
			t.Errorf("the refused Save answered %s, want %s", got, reusedKeyReason)
		}
		if state := s.stateOf(reviews[i].session); state != "open" {
			t.Errorf("the refused session is %s, want open", state)
		}
		if n := s.countRows(`SELECT count(*) FROM schedules WHERE session_id = $1`, reviews[i].session); n != 0 {
			t.Errorf("the refused session has %d schedules, want none", n)
		}
	}
	if n := s.countRows(`SELECT count(*) FROM schedules`); n != 1 {
		t.Errorf("schedules = %d, want 1", n)
	}
	if n := s.countRows(`SELECT count(*) FROM schedule_save_requests`); n != 1 {
		t.Errorf("replay rows = %d, want 1", n)
	}
}

// FEAT-004-T05.5-AC-05 (probe P4c through the backend): both Saves pass the
// replay pre-check and the in-transaction check and are held just before they
// write the mapping. The one that loses the insert rolls back and retries once,
// and the retry finds the key bound to the other session.
func TestSaveLostKeyInsertRollsBackAndRetriesOnce(t *testing.T) {
	probe := &saveProbe{}
	s := newProbedSaveServer(t, probe)
	first, _, _ := s.linhsSpecDraft(t)
	second, _, _ := s.linhsSpecDraft(t)
	reviews := []reviewed{s.review(t, first), s.review(t, second)}
	probe.hold(postgres.SavePointBeforeReplayMapping, 2)

	responses := concurrently(2, func(i int) *httptest.ResponseRecorder { return s.save(t, linhID, saveKey, reviews[i].body()) })

	assertOneSavedOneKeyReused(t, s, reviews, responses)
	if got := probe.count(postgres.SavePointAfterLocks); got != 3 {
		t.Errorf("transactions that took their locks = %d, want 3: two first attempts and one retry", got)
	}
	if got := probe.count(postgres.SavePointBeforeReplayMapping); got != 2 {
		t.Errorf("transactions that reached the replay mapping = %d, want 2: the retry stops at the bound key", got)
	}
}

// FEAT-004-T05.5-AC-06: a Save rejected for a rule binds no key, so the same key
// saves the corrected draft.
func TestSaveKeyOfARejectedSaveCanBeReused(t *testing.T) {
	s := newSaveServer(t)
	session := s.startSession(t)
	put := func(draft int, secondStart int) {
		t.Helper()
		response := s.put(t, linhID, session, edit(draft, saturday,
			stopJSON("", "p001", 540, 600, selecting(linhID, optionP001D1)),
			stopJSON("", "p015", secondStart, 660, selecting(linhID, "p015-m2"))))
		if response.Code != http.StatusOK {
			t.Fatalf("draft = %d %s", response.Code, response.Body.String())
		}
	}
	put(1, 603)
	gap := s.review(t, session)
	rejected := s.save(t, linhID, saveKey, gap.body())
	s.documentedAs(t, schedulesItem, "post", "422", rejected)
	if codes := problemViolationCodes(decode(t, rejected)); !slices.Contains(codes, "travelGap") {
		t.Fatalf("violations = %v, want travelGap", codes)
	}

	_, draft := s.revisions(session)
	put(draft, 610)
	fixed := s.review(t, session)
	saved := s.save(t, linhID, saveKey, fixed.body())

	s.documentedAs(t, schedulesItem, "post", "201", saved)
}

// FEAT-004-T05.5-AC-07: a key is scoped to its creator, so Minh may use the key
// Linh bound.
func TestSaveKeyBoundByOneCreatorIsFreeForAnother(t *testing.T) {
	s := newSaveServer(t)
	linhSession, _, _ := s.linhsSpecDraft(t)
	linh := s.save(t, linhID, saveKey, s.review(t, linhSession).body())
	s.documentedAs(t, schedulesItem, "post", "201", linh)
	started := s.post(t, minhID, "application/json", startBody(twoDays, budget))
	if started.Code != http.StatusCreated {
		t.Fatalf("Minh's start = %d %s", started.Code, started.Body.String())
	}
	minhSession := decode(t, started)["sessionId"].(string)
	if response := s.put(t, minhID, minhSession, edit(1, saturday, stopJSON("", "p015", 610, 660, ""))); response.Code != http.StatusOK {
		t.Fatalf("Minh's draft = %d %s", response.Code, response.Body.String())
	}
	review := s.reviewAs(t, minhID, minhSession)
	if !review.saveable {
		t.Fatalf("Minh's draft is not saveable")
	}

	response := s.save(t, minhID, saveKey, review.body())

	s.documentedAs(t, schedulesItem, "post", "201", response)
	if decode(t, response)["scheduleId"] == decode(t, linh)["scheduleId"] {
		t.Errorf("Minh's Save returned Linh's schedule")
	}
}

// FEAT-004-T05.5 (outcome: a different key for a saved session is closed): two
// Saves of one session with different keys both pass the pre-check. The one
// that waits for the session lock finds the session saved and is refused as
// closed, naming the schedule, and does not try to store a second one.
func TestSaveAnotherKeyRacingForTheSameSessionIsRefusedAsClosed(t *testing.T) {
	probe := &saveProbe{}
	s := newProbedSaveServer(t, probe)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	keys := []string{saveKey, "save-key-linh-0002"}
	probe.hold(postgres.SavePointAfterReplayCheck, 2)

	responses := concurrently(2, func(i int) *httptest.ResponseRecorder { return s.save(t, linhID, keys[i], review.body()) })

	if got := statusesOf(responses); !reflect.DeepEqual(got, []int{http.StatusCreated, http.StatusConflict}) {
		t.Fatalf("statuses = %v (%s | %s), want one 201 and one 409", got, responses[0].Body.String(), responses[1].Body.String())
	}
	created, refused := responses[0], responses[1]
	if created.Code != http.StatusCreated {
		created, refused = refused, created
	}
	closed := decode(t, refused)
	if problemType(t, refused) != "planning-session-closed" || closed["state"] != "saved" || closed["scheduleId"] != decode(t, created)["scheduleId"] {
		t.Errorf("the refused Save = %s, want planning-session-closed, saved, %v", refused.Body.String(), decode(t, created)["scheduleId"])
	}
	if n := s.countRows(`SELECT count(*) FROM schedules`); n != 1 {
		t.Errorf("schedules = %d, want 1", n)
	}
	if n := len(s.eventsOfKind(session, "save_rejected")); n != 0 {
		t.Errorf("save_rejected events = %d, want none: the session is not open", n)
	}
}
