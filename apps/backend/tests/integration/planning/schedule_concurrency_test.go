//go:build integration

package planningintegration

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
)

const (
	// blockedFor is how long a write must stay blocked behind a Save's lock to
	// count as waiting for it.
	blockedFor = 500 * time.Millisecond
	// publicationLockClass is the first key of the publication advisory locks.
	publicationLockClass = 1414547780
)

// asyncSave sends a Save in the background and returns its response when done.
func asyncSave(send func() *httptest.ResponseRecorder) <-chan *httptest.ResponseRecorder {
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- send() }()
	return done
}

// asyncExec runs a statement on a connection of its own and reports its error
// when it ends.
func (s *startServer) asyncExec(query string, args ...any) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := s.pool.Exec(s.ctx, query, args...)
		done <- err
	}()
	return done
}

// assertBlocked fails when the write ends within blockedFor.
func assertBlocked(t *testing.T, write <-chan error, what string) {
	t.Helper()
	select {
	case err := <-write:
		t.Fatalf("%s ended (%v) while the Save held its locks, want it to wait", what, err)
	case <-time.After(blockedFor):
	}
}

func awaitWrite(t *testing.T, write <-chan error, what string) {
	t.Helper()
	select {
	case err := <-write:
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case <-time.After(gateTimeout):
		t.Fatalf("%s never ended", what)
	}
}

func awaitSave(t *testing.T, done <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case response := <-done:
		return response
	case <-time.After(gateTimeout):
		t.Fatalf("the Save never answered")
		return nil
	}
}

// evaluationOf is the evaluation a problem carries.
func evaluationOf(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	evaluation, _ := decode(t, response)["evaluation"].(map[string]any)
	if evaluation == nil {
		t.Fatalf("no evaluation in %s", response.Body.String())
	}
	return evaluation
}

// FEAT-004-T05.6-AC-01 (probe P6): a group budget cut that commits after the
// Save validated, and before its transaction took the group lock, is applied.
func TestSaveAppliesABudgetCutCommittedAfterValidation(t *testing.T) {
	probe := &saveProbe{}
	s := newGroupSaveServerWith(t, probe.hook)
	session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p015", optionP015D9)
	review := s.reviewAs(t, minhID, session)
	if !review.saveable || review.totalVnd != 2_800_000 {
		t.Fatalf("the draft is saveable %t and totals %v, want saveable at 2800000", review.saveable, review.totalVnd)
	}
	probe.pause(postgres.SavePointAfterValidation)
	saved := asyncSave(func() *httptest.ResponseRecorder { return s.save(t, minhID, groupSaveKey, review.body()) })
	probe.waitFor(t, postgres.SavePointAfterValidation, 1)

	s.exec(`UPDATE travel_groups SET budget_vnd = 2500000 WHERE id = $1`, groupID)
	probe.resume()

	response := awaitSave(t, saved)
	s.documentedAs(t, schedulesItem, "post", "422", response)
	if codes := problemViolationCodes(decode(t, response)); !slices.Contains(codes, "groupBudgetExceeded") {
		t.Errorf("violations = %v, want groupBudgetExceeded", codes)
	}
	s.assertNothingSaved(t, review)
}

// FEAT-004-T05.6-AC-02: a budget change waits for a Save that holds the group
// lock, and the Save keeps the budget it was accepted under.
func TestSaveHoldsTheGroupLockAgainstABudgetChange(t *testing.T) {
	probe := &saveProbe{}
	s := newGroupSaveServerWith(t, probe.hook)
	session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p015", optionP015D9)
	review := s.reviewAs(t, minhID, session)
	probe.pause(postgres.SavePointAfterLocks)
	saved := asyncSave(func() *httptest.ResponseRecorder { return s.save(t, minhID, groupSaveKey, review.body()) })
	probe.waitFor(t, postgres.SavePointAfterLocks, 1)

	cut := s.asyncExec(`UPDATE travel_groups SET budget_vnd = 2500000 WHERE id = $1`, groupID)
	assertBlocked(t, cut, "the budget change")
	probe.resume()

	response := awaitSave(t, saved)
	s.documentedAs(t, schedulesItem, "post", "201", response)
	if decode(t, response)["budgetAtAcceptanceVnd"] != float64(3_000_000) {
		t.Errorf("budgetAtAcceptanceVnd = %v, want 3000000", decode(t, response)["budgetAtAcceptanceVnd"])
	}
	awaitWrite(t, cut, "the budget change")
	var current int64
	if err := s.conn.QueryRow(s.ctx, `SELECT budget_vnd FROM travel_groups WHERE id = $1`, groupID).Scan(&current); err != nil || current != 2_500_000 {
		t.Errorf("group budget afterwards = %d (%v), want 2500000", current, err)
	}
}

// FEAT-004-T05.6-AC-02: without a hook, a Save racing a budget cut ends one of
// two ways and never in a third.
func TestSaveRacingABudgetCutEndsInOneOfTwoStates(t *testing.T) {
	s := newGroupSaveServer(t)
	saves, refusals := 0, 0
	for run := range 20 {
		s.exec(`UPDATE travel_groups SET budget_vnd = 3000000 WHERE id = $1`, groupID)
		session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p015", optionP015D9)
		review := s.reviewAs(t, minhID, session)
		key := fmt.Sprintf("save-key-race-%02d", run)
		var response *httptest.ResponseRecorder
		var cut error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); response = s.save(t, minhID, key, review.body()) }()
		go func() {
			defer wg.Done()
			// The cut starts a little later in each run, so the Save is ahead of it
			// in some runs and behind it in others.
			time.Sleep(time.Duration(run) * 400 * time.Microsecond)
			_, cut = s.pool.Exec(s.ctx, `UPDATE travel_groups SET budget_vnd = 2500000 WHERE id = $1`, groupID)
		}()
		wg.Wait()
		if cut != nil {
			t.Fatalf("run %d: budget change: %v", run, cut)
		}

		switch response.Code {
		case http.StatusCreated:
			saves++
			var accepted int64
			if err := s.conn.QueryRow(s.ctx, `SELECT budget_vnd FROM schedule_revisions r JOIN schedules s ON s.id = r.schedule_id WHERE s.session_id = $1`, session).Scan(&accepted); err != nil || accepted != 3_000_000 {
				t.Errorf("run %d: budget at acceptance = %d (%v), want 3000000", run, accepted, err)
			}
		case http.StatusUnprocessableEntity:
			refusals++
			if codes := problemViolationCodes(decode(t, response)); !slices.Contains(codes, "groupBudgetExceeded") {
				t.Errorf("run %d: violations = %v, want groupBudgetExceeded", run, codes)
			}
			if n := s.countRows(`SELECT count(*) FROM schedules WHERE session_id = $1`, session); n != 0 {
				t.Errorf("run %d: a refused Save left %d schedules", run, n)
			}
		default:
			t.Fatalf("run %d: %d %s, want 201 within the old budget or 422 groupBudgetExceeded", run, response.Code, response.Body.String())
		}
	}
	t.Logf("20 runs: %d saved before the cut, %d refused after it", saves, refusals)
}

// FEAT-004-T05.6-AC-03: a personal cap set after the Save validated is applied,
// and neither the problem nor its evaluation shows the cap.
func TestSaveAppliesACapSetAfterValidationWithoutShowingIt(t *testing.T) {
	probe := &saveProbe{}
	s := newGroupSaveServerWith(t, probe.hook)
	session := s.groupDraft(t, minhID, []string{linhID, minhID}, "p015", optionP015D9)
	review := s.reviewAs(t, minhID, session)
	if review.estimates[linhID] != 1_400_000 {
		t.Fatalf("Linh's estimate = %v, want 1400000", review.estimates[linhID])
	}
	probe.pause(postgres.SavePointAfterValidation)
	saved := asyncSave(func() *httptest.ResponseRecorder { return s.save(t, minhID, groupSaveKey, review.body()) })
	probe.waitFor(t, postgres.SavePointAfterValidation, 1)

	s.exec(`UPDATE group_memberships SET personal_cap_vnd = 1000000 WHERE group_id = $1 AND account_id = $2`, groupID, linhID)
	probe.resume()

	response := awaitSave(t, saved)
	s.documentedAs(t, schedulesItem, "post", "422", response)
	if codes := problemViolationCodes(decode(t, response)); !slices.Contains(codes, "participantCapExceeded") {
		t.Errorf("violations = %v, want participantCapExceeded", codes)
	}
	flagged := false
	for _, participant := range evaluationOf(t, response)["participants"].([]any) {
		row := participant.(map[string]any)
		if row["participantId"] == linhID && row["exceedsApplicableCap"] == true {
			flagged = true
		}
	}
	if !flagged {
		t.Errorf("Linh is not marked exceedsApplicableCap: %s", response.Body.String())
	}
	if strings.Contains(response.Body.String(), "1000000") {
		t.Errorf("the problem contains the cap: %s", response.Body.String())
	}
	s.assertNothingSaved(t, review)
}

// FEAT-004-T05.6-AC-04 (probe P5): a suspension waits for a Save that holds the
// participant's account row.
func TestSaveHoldsAParticipantsAccountAgainstASuspension(t *testing.T) {
	probe := &saveProbe{}
	s := newGroupSaveServerWith(t, probe.hook)
	session := s.groupDraft(t, linhID, []string{linhID, anID}, "p015", "")
	review := s.reviewAs(t, linhID, session)
	probe.pause(postgres.SavePointAfterLocks)
	saved := asyncSave(func() *httptest.ResponseRecorder { return s.save(t, linhID, groupSaveKey, review.body()) })
	probe.waitFor(t, postgres.SavePointAfterLocks, 1)

	suspension := s.asyncExec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, anID)
	assertBlocked(t, suspension, "An's suspension")
	probe.resume()

	s.documentedAs(t, schedulesItem, "post", "201", awaitSave(t, saved))
	awaitWrite(t, suspension, "An's suspension")
}

// FEAT-004-T05.6-AC-04 (probe P5): a suspension that commits after validation
// and before the locks is applied by the Save.
func TestSaveRefusesAParticipantSuspendedAfterValidation(t *testing.T) {
	probe := &saveProbe{}
	s := newGroupSaveServerWith(t, probe.hook)
	session := s.groupDraft(t, linhID, []string{linhID, anID}, "p015", "")
	review := s.reviewAs(t, linhID, session)
	probe.pause(postgres.SavePointAfterValidation)
	saved := asyncSave(func() *httptest.ResponseRecorder { return s.save(t, linhID, groupSaveKey, review.body()) })
	probe.waitFor(t, postgres.SavePointAfterValidation, 1)

	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, anID)
	probe.resume()

	response := awaitSave(t, saved)
	s.documentedAs(t, schedulesItem, "post", "422", response)
	body := decode(t, response)
	if !reflect.DeepEqual(problemViolationCodes(body), []string{"participantIneligible"}) {
		t.Errorf("violations = %v, want participantIneligible", problemViolationCodes(body))
	}
	if who := body["violations"].([]any)[0].(map[string]any)["participantId"]; who != anID {
		t.Errorf("the violation names %v, want An", who)
	}
	s.assertNothingSaved(t, review)
}

// publicationLock holds the exclusive publication lock of a scope, as an import
// does, until released.
type publicationLock struct {
	tx   pgx.Tx
	conn interface{ Release() }
}

func (s *startServer) holdPublicationLock(t *testing.T, scope int) *publicationLock {
	t.Helper()
	conn, err := s.pool.Acquire(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := conn.Begin(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(s.ctx, `SELECT pg_advisory_xact_lock($1, $2)`, publicationLockClass, scope); err != nil {
		t.Fatal(err)
	}
	return &publicationLock{tx: tx, conn: conn}
}

// release commits what the holder wrote and gives the lock up.
func (l *publicationLock) release(t *testing.T, ctx context.Context) {
	t.Helper()
	if err := l.tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	l.conn.Release()
}

// waitForLockWaiter blocks until a session waits for an advisory lock.
func (s *startServer) waitForLockWaiter(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(gateTimeout)
	for {
		var waiting int
		if err := s.conn.QueryRow(s.ctx, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no Save waits for a publication lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// FEAT-004-T05.6-AC-05 (probe P10): a Save waits for an import that holds the
// checked-data lock and then rereads the release the import activated.
func TestSaveWaitsForAnImportAndAppliesTheNewRelease(t *testing.T) {
	s := newSaveServer(t)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	// R2 is published, which activates it, and then R1 is made the active one
	// again, so the Save validates on R1 and the "import" only flips the release.
	s.publishRelease(*releaseR2(30_000))
	s.exec(`UPDATE checked_releases SET is_active = false WHERE version = 'hcm-r2'`)
	s.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r1'`)
	lock := s.holdPublicationLock(t, 0)
	saved := asyncSave(func() *httptest.ResponseRecorder { return s.save(t, linhID, saveKey, review.body()) })
	s.waitForLockWaiter(t)
	select {
	case response := <-saved:
		t.Fatalf("the Save answered %d while the import held the lock", response.Code)
	case <-time.After(blockedFor):
	}
	if _, err := lock.tx.Exec(s.ctx, `UPDATE checked_releases SET is_active = false WHERE version = 'hcm-r1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := lock.tx.Exec(s.ctx, `UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r2'`); err != nil {
		t.Fatal(err)
	}
	lock.release(t, s.ctx)

	response := awaitSave(t, saved)
	s.documentedAs(t, schedulesItem, "post", "409", response)
	if problemType(t, response) != "estimate-changed" || evaluationOf(t, response)["totalVnd"] != float64(95_000) {
		t.Errorf("answer = %s, want estimate-changed with total 95000", response.Body.String())
	}
	s.assertNothingSaved(t, review)
}

// startSessionOn2027 starts Linh's individual session on 2027-01-02 with one
// stop, in a database whose 2027 calendar release is not active.
func (s *startServer) linhsSessionOn2027(t *testing.T) reviewed {
	t.Helper()
	days := `[{"date":"2027-01-02","opensAtMinute":480,"closesAtMinute":1260}]`
	started := s.post(t, linhID, "application/json", startBody(days, budget))
	if started.Code != http.StatusCreated {
		t.Fatalf("start = %d %s", started.Code, started.Body.String())
	}
	session := decode(t, started)["sessionId"].(string)
	if put := s.put(t, linhID, session, edit(1, "2027-01-02", stopJSON("", "p001", 540, 600, ""))); put.Code != http.StatusOK {
		t.Fatalf("draft = %d %s", put.Code, put.Body.String())
	}
	review := s.review(t, session)
	if !review.saveable {
		t.Fatalf("the draft of 2027-01-02 is not saveable")
	}
	return review
}

// FEAT-004-T05.6-AC-05: a trip in a year takes that year's publication lock
// even when no calendar release exists for it, and only that year's.
func TestSaveWaitsForTheLockOfAYearWithoutACalendarRelease(t *testing.T) {
	s := newSaveServer(t)
	s.exec(`UPDATE holiday_calendar_releases SET is_active = false WHERE calendar_year = 2027`)
	review2027 := s.linhsSessionOn2027(t)
	session2026, _, _ := s.linhsSpecDraft(t)
	review2026 := s.review(t, session2026)
	lock := s.holdPublicationLock(t, 2027)

	// A trip of 2026 takes the scopes 0 and 2026 and does not wait.
	s.documentedAs(t, schedulesItem, "post", "201", s.save(t, linhID, saveKey, review2026.body()))

	saved := asyncSave(func() *httptest.ResponseRecorder { return s.save(t, linhID, "save-key-linh-2027", review2027.body()) })
	s.waitForLockWaiter(t)
	select {
	case response := <-saved:
		t.Fatalf("the Save of 2027-01-02 answered %d while the lock of 2027 was held", response.Code)
	case <-time.After(blockedFor):
	}
	lock.release(t, s.ctx)

	s.documentedAs(t, schedulesItem, "post", "201", awaitSave(t, saved))
}

// FEAT-004-T05.6-AC-05: two Saves of different sessions hold the shared
// publication locks and the account rows together, so neither waits for the
// other.
func TestSaveTwoSessionsDoNotBlockEachOther(t *testing.T) {
	probe := &saveProbe{}
	s := newProbedSaveServer(t, probe)
	first, _, _ := s.linhsSpecDraft(t)
	second, _, _ := s.linhsSpecDraft(t)
	reviews := []reviewed{s.review(t, first), s.review(t, second)}
	keys := []string{saveKey, "save-key-linh-0002"}
	probe.hold(postgres.SavePointAfterLocks, 2)

	responses := concurrently(2, func(i int) *httptest.ResponseRecorder { return s.save(t, linhID, keys[i], reviews[i].body()) })

	if got := statusesOf(responses); !reflect.DeepEqual(got, []int{http.StatusCreated, http.StatusCreated}) {
		t.Errorf("statuses = %v (%s | %s), want two 201 with both Saves holding their locks at once", got, responses[0].Body.String(), responses[1].Body.String())
	}
}

// faultAtLocks is a Save hook that fails the first transactions with an error
// of the given SQLSTATE once they hold their locks.
type faultAtLocks struct {
	code    string
	failing int64
	reached atomic.Int64
}

func (f *faultAtLocks) hook(_ context.Context, point postgres.SavePoint) error {
	if point != postgres.SavePointAfterLocks {
		return nil
	}
	if f.reached.Add(1) <= f.failing {
		return &pgconn.PgError{Code: f.code, Message: "injected"}
	}
	return nil
}

func newFaultedSaveServer(t *testing.T, fault *faultAtLocks) *startServer {
	t.Helper()
	return newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), release: saveRelease(),
		source: &forecasts{forecast: forecastOn(controlledNow)}, hook: fault.hook,
	})
}

// FEAT-004-T05.6-AC-06: a deadlock or a serialization failure runs the whole
// transaction again.
func TestSaveRetriesAfterADeadlockOrASerializationFailure(t *testing.T) {
	for _, code := range []string{"40P01", "40001"} {
		t.Run(code, func(t *testing.T) {
			fault := &faultAtLocks{code: code, failing: 1}
			s := newFaultedSaveServer(t, fault)
			session, _, _ := s.linhsSpecDraft(t)
			review := s.review(t, session)

			response := s.save(t, linhID, saveKey, review.body())

			s.documentedAs(t, schedulesItem, "post", "201", response)
			if n := s.countRows(`SELECT count(*) FROM schedules`); n != 1 {
				t.Errorf("schedules = %d, want 1", n)
			}
			if got := fault.reached.Load(); got != 2 {
				t.Errorf("transactions that took their locks = %d, want 2: the failed one and its retry", got)
			}
		})
	}
}

// FEAT-004-T05.6-AC-06: a failure that never goes away ends the Save as a 500,
// after a bounded number of attempts and with nothing saved.
func TestSaveGivesUpWhenEveryAttemptFails(t *testing.T) {
	fault := &faultAtLocks{code: "40P01", failing: 1 << 30}
	s := newFaultedSaveServer(t, fault)
	session, _, _ := s.linhsSpecDraft(t)
	review := s.review(t, session)
	started := time.Now()

	response := s.save(t, linhID, saveKey, review.body())

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("save = %d %s, want 500", response.Code, response.Body.String())
	}
	if took := time.Since(started); took > gateTimeout {
		t.Errorf("the Save took %s to give up", took)
	}
	if got := fault.reached.Load(); got != 4 {
		t.Errorf("attempts = %d, want 4: the first run and three retries", got)
	}
	s.assertNothingSaved(t, review)
}
