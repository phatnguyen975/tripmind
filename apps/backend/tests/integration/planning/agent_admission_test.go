//go:build integration

package planningintegration

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentAdmissionHTTPWakesOnlyForNewCommit(t *testing.T) {
	wakes := 0
	s := newConfiguredServer(t, serverConfig{
		published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true,
		agentWake: func() { wakes++ },
	})
	insertAgentWorkspace(s, sessionRow{id: readOne})
	token, err := s.tokens.Issue(linhID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		key    string
		status int
	}{
		{strings.Repeat("w", 16), http.StatusAccepted},
		{strings.Repeat("w", 16), http.StatusOK},
		{strings.Repeat("q", 16), http.StatusServiceUnavailable},
		{"short", http.StatusBadRequest},
	} {
		request := httptest.NewRequest(http.MethodPost, "/planning-sessions/"+readOne+"/agent-runs",
			strings.NewReader(`{"inputRevision":1}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Idempotency-Key", tt.key)
		response := httptest.NewRecorder()
		s.router.ServeHTTP(response, request)
		if response.Code != tt.status || wakes != 1 {
			t.Fatalf("status %d, want %d, wake calls %d: %s", response.Code, tt.status, wakes, response.Body.String())
		}
	}
}

func newAgentAdmissions(s *startServer, limit int) planning.AgentAdmissions {
	return planning.AgentAdmissions{
		Store: postgres.PlanningAgentAdmissions{Pool: s.pool},
		Now:   at(2026, time.December, 7, 10, 0), ProfileVersion: "admission-test-v1", PendingLimit: limit,
	}
}

func agentMember(account string) planning.Actor {
	return planning.Actor{AccountID: account, Role: "member", Status: "active"}
}

func insertAgentWorkspace(s *startServer, row sessionRow) {
	row.updated = "2026-12-07T03:00:00Z"
	s.insert(row)
	s.exec(`UPDATE planning_sessions SET mode = 'agent' WHERE id = $1`, row.id)
}

func TestAgentAdmissionStartCommitsBeforeWake(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	service := newAgentAdmissions(s, 1)
	woken := false
	service.Wake = func() {
		woken = true
		if s.count("agent_runs") != 1 || s.count("agent_run_events") != 1 {
			t.Error("wake ran before run and progress were visible")
		}
	}
	id, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: readOne, InputRevision: 1, IdempotencyKey: "agent-start-first-001",
	})
	if err != nil || id == "" || !woken {
		t.Fatalf("Start got run %q, wake %t, error %v", id, woken, err)
	}
	var current, state, phase, milestone string
	var draftRetained bool
	err = s.conn.QueryRow(s.ctx, `SELECT p.current_run_id::text, r.state, r.stage, r.progress_code,
		p.draft = $2::jsonb AND p.draft_run_id IS NULL
		FROM planning_sessions p JOIN agent_runs r ON r.id = p.current_run_id WHERE p.id = $1`,
		readOne, stoppedDraft).Scan(&current, &state, &phase, &milestone, &draftRetained)
	if err != nil || current != id || state != "queued" || phase != "proposal" || milestone != "queued" || !draftRetained {
		t.Fatalf("stored state = %q/%q/%q/%q, draft retained %t, error %v", current, state, phase, milestone, draftRetained, err)
	}
	var calendarPins, digestBytes int
	var profile, language string
	err = s.conn.QueryRow(s.ctx, `SELECT
		(SELECT count(*) FROM planning_calendar_uses WHERE run_id = r.id), octet_length(r.start_digest),
		r.model_profile_version, r.input_snapshot->>'language'
		FROM agent_runs r WHERE r.id = $1`, id).Scan(&calendarPins, &digestBytes, &profile, &language)
	if err != nil || calendarPins != 1 || digestBytes != 32 || profile != "admission-test-v1" || language != "vi" {
		t.Fatalf("stored evidence = (%d calendars, %d digest bytes, %q, %q), error %v", calendarPins, digestBytes, profile, language, err)
	}
}

func TestAgentAdmissionCompetingStartsRespectPendingLimit(t *testing.T) {
	s := newStartServer(t)
	for _, id := range []string{readOne, readTwo} {
		insertAgentWorkspace(s, sessionRow{id: id})
	}
	service := newAgentAdmissions(s, 1)
	var wakes atomic.Int32
	service.Wake = func() { wakes.Add(1) }
	results := make(chan error, 2)
	startTogether := make(chan struct{})
	for i, session := range []string{readOne, readTwo} {
		key := []string{"competing-start-001", "competing-start-002"}[i]
		go func() {
			<-startTogether
			_, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
				SessionID: session, InputRevision: 1, IdempotencyKey: key,
			})
			results <- err
		}()
	}
	close(startTogether)
	started, full := 0, 0
	for range 2 {
		select {
		case err := <-results:
			switch {
			case err == nil:
				started++
			case errors.Is(err, planning.ErrAgentQueueFull):
				full++
			default:
				t.Fatal(err)
			}
		case <-s.ctx.Done():
			t.Fatal(s.ctx.Err())
		}
	}
	if started != 1 || full != 1 || wakes.Load() != 1 || s.count("agent_runs") != 1 || s.count("agent_run_events") != 1 {
		t.Fatalf("starts = %d, queue full = %d, wakes = %d", started, full, wakes.Load())
	}
	var loser, rejectedKey string
	err := s.conn.QueryRow(s.ctx, `SELECT id::text FROM planning_sessions WHERE current_run_id IS NULL`).Scan(&loser)
	if err != nil {
		t.Fatal(err)
	}
	if loser == readOne {
		rejectedKey = "competing-start-001"
	} else {
		rejectedKey = "competing-start-002"
	}
	// Processing does not occupy pending capacity. Retry the previously rejected key.
	s.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(), claim_expires_at = now() + interval '1 minute'`)
	run, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: loser, InputRevision: 1, IdempotencyKey: rejectedKey,
	})
	if err != nil || run == "" || wakes.Load() != 2 || s.count("agent_runs") != 2 {
		t.Fatalf("retry of unbound key returned %q, %v, wakes %d", run, err, wakes.Load())
	}
}

func TestAgentAdmissionRollbackKeepsPreviousWorkAndKeyReusable(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	service := newAgentAdmissions(s, 3)
	request := planning.AgentStartRequest{SessionID: readOne, InputRevision: 1, IdempotencyKey: "initial-admission-001"}
	first, err := service.Start(s.ctx, agentMember(linhID), request)
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE planning_sessions SET draft_run_id = $1 WHERE id = $2`, first, readOne)
	s.exec(`CREATE FUNCTION reject_agent_pointer() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'simulated pointer failure'; END; $$`)
	s.exec(`CREATE TRIGGER reject_agent_pointer BEFORE UPDATE OF current_run_id ON planning_sessions
		FOR EACH ROW EXECUTE FUNCTION reject_agent_pointer()`)
	request.IdempotencyKey = strings.Repeat("r", 16)
	wakes := 0
	service.Wake = func() { wakes++ }
	if _, err := service.Start(s.ctx, agentMember(linhID), request); err == nil {
		t.Fatal("accepted a run whose pointer update failed")
	}
	var unchanged bool
	err = s.conn.QueryRow(s.ctx, `SELECT r.state = 'queued' AND r.stage_revision = 1 AND r.progress_revision = 1
		AND p.current_run_id = r.id AND p.draft_run_id = r.id AND p.draft = $2::jsonb
		FROM agent_runs r JOIN planning_sessions p ON p.id = r.session_id WHERE r.id = $1`, first, stoppedDraft).Scan(&unchanged)
	if err != nil || !unchanged || wakes != 0 || s.count("agent_runs") != 1 ||
		s.count("agent_run_events") != 1 || s.count("planning_calendar_uses") != 1 {
		t.Fatalf("rollback changed persisted state: unchanged %t, wakes %d, error %v", unchanged, wakes, err)
	}
	s.exec(`DROP TRIGGER reject_agent_pointer ON planning_sessions`)
	second, err := service.Start(s.ctx, agentMember(linhID), request)
	if err != nil || second == "" || second == first || wakes != 1 {
		t.Fatalf("retry yielded %q, wakes %d, error %v", second, wakes, err)
	}
}

func TestAgentAdmissionSupersedesOnlyNonterminalWorkInItsSession(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	insertAgentWorkspace(s, sessionRow{id: readTwo})
	service := newAgentAdmissions(s, 8)
	request := planning.AgentStartRequest{SessionID: readOne, InputRevision: 1, IdempotencyKey: "supersede-first-001"}
	original, err := service.Start(s.ctx, agentMember(linhID), request)
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
		claim_expires_at = now() + interval '1 minute' WHERE id = $1`, original)
	type fixtureRun struct{ session, state, key string }
	for _, fixture := range []fixtureRun{
		{readOne, "awaiting_confirmation", "fixture-awaiting-001"}, {readOne, "queued", "fixture-queued-002"},
		{readOne, "completed", "fixture-terminal-003"}, {readTwo, "queued", "fixture-unrelated-004"},
	} {
		s.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision,
			input_snapshot, checked_release_id, model_profile_version, stage, state, stage_revision, progress_revision,
			queued_at, admitted_at, finished_at)
			SELECT gen_random_uuid(), $2, actor_id, $3, start_digest, input_revision, input_snapshot, checked_release_id,
				model_profile_version, stage, $4, 1, 1, queued_at, admitted_at, CASE WHEN $4 = 'completed' THEN admitted_at END
			FROM agent_runs WHERE id = $1`, original, fixture.session, fixture.key, fixture.state)
	}
	s.exec(`UPDATE planning_sessions SET draft_run_id = (SELECT id FROM agent_runs WHERE start_key = 'fixture-terminal-003')
		WHERE id = $1`, readOne)
	request.IdempotencyKey = "supersede-second-002"
	current, err := service.Start(s.ctx, agentMember(linhID), request)
	if err != nil {
		t.Fatal(err)
	}
	var fenced, kept int
	err = s.conn.QueryRow(s.ctx, `SELECT
		count(*) FILTER (WHERE session_id = $1 AND state = 'cancelled' AND stage_revision = 2 AND progress_revision = 2
			AND claim_token IS NULL AND claim_expires_at IS NULL AND progress_code = 'finished' AND outcome_code = 'superseded'),
		count(*) FILTER (WHERE (start_key = 'fixture-terminal-003' AND state = 'completed')
			OR (start_key = 'fixture-unrelated-004' AND state = 'queued'))
		FROM agent_runs`, readOne).Scan(&fenced, &kept)
	if err != nil || fenced != 3 || kept != 2 {
		t.Fatalf("fenced %d, kept %d, error %v", fenced, kept, err)
	}
	var preserved bool
	err = s.conn.QueryRow(s.ctx, `SELECT p.current_run_id = $1 AND p.draft = $2::jsonb
		AND d.state = 'completed' AND d.start_key = 'fixture-terminal-003'
		FROM planning_sessions p JOIN agent_runs d ON d.id = p.draft_run_id WHERE p.id = $3`,
		current, stoppedDraft, readOne).Scan(&preserved)
	if err != nil || !preserved {
		t.Fatalf("draft provenance preserved = %t, error %v", preserved, err)
	}
	if replay, err := service.Start(s.ctx, agentMember(linhID), request); err != nil || replay != current {
		t.Fatalf("matching replay = %q, %v; want %q", replay, err, current)
	}
	if s.count("agent_runs") != 6 || s.count("agent_run_events") != 5 {
		t.Fatal("a bound-key request changed runs or progress")
	}
}

func TestAgentAdmissionReplayAcrossMidnight(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne})
	service := newAgentAdmissions(s, 1)
	service.Now = at(2026, time.December, 7, 23, 59)
	wakes := 0
	service.Wake = func() { wakes++ }
	request := planning.AgentStartRequest{SessionID: readOne, InputRevision: 1, IdempotencyKey: strings.Repeat("n", 16)}
	id, err := service.Start(s.ctx, agentMember(linhID), request)
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE checked_releases SET is_active = false WHERE is_active`)
	s.exec(`UPDATE planning_sessions SET input_revision = 2 WHERE id = $1`, readOne)
	s.exec(`UPDATE agent_runs SET state = 'completed', finished_at = admitted_at,
		progress_code = 'finished', progress_revision = 2 WHERE id = $1`, id)
	service.Now = at(2026, time.December, 8, 0, 1)
	service.ProfileVersion = "another-profile"
	request.Language = planning.Vietnamese
	replayed, err := service.StartWithResult(s.ctx, agentMember(linhID), request)
	if err != nil || replayed.RunID != id || !replayed.Replayed || replayed.State != "completed" ||
		replayed.ProgressRevision != 2 || replayed.InputRevision != 1 ||
		wakes != 1 || s.count("agent_runs") != 1 || s.count("agent_run_events") != 1 {
		t.Fatalf("cross-day replay = %+v, %v, wakes %d; want original %q", replayed, err, wakes, id)
	}
	request.Language = planning.English
	if _, err := service.Start(s.ctx, agentMember(linhID), request); !errors.Is(err, planning.ErrAgentStartKeyBound) {
		t.Fatalf("changed request error = %v", err)
	}
}

func TestAgentAdmissionConcurrentReplay(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne})
	service := newAgentAdmissions(s, 1)
	var wakes atomic.Int32
	service.Wake = func() { wakes.Add(1) }
	type result struct {
		id  string
		err error
	}
	results := make(chan result, 3)
	start := make(chan struct{})
	for _, lang := range []planning.Language{planning.Vietnamese, "", planning.English} {
		go func() {
			<-start
			id, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
				SessionID: readOne, InputRevision: 1, Language: lang, IdempotencyKey: strings.Repeat("d", 16),
			})
			results <- result{id, err}
		}()
	}
	close(start)
	var run, language string
	var matches, conflicts int
	for range 3 {
		got := <-results
		if errors.Is(got.err, planning.ErrAgentStartKeyBound) {
			conflicts++
			continue
		}
		if got.err != nil || got.id == "" || (run != "" && run != got.id) {
			t.Fatalf("unexpected replay: %+v", got)
		}
		run = got.id
		matches++
	}
	if err := s.conn.QueryRow(s.ctx, `SELECT input_snapshot->>'language' FROM agent_runs WHERE id = $1`, run).Scan(&language); err != nil {
		t.Fatal(err)
	}
	if (language == "vi" && (matches != 2 || conflicts != 1)) ||
		(language == "en" && (matches != 1 || conflicts != 2)) ||
		wakes.Load() != 1 || s.count("agent_runs") != 1 || s.count("agent_run_events") != 1 {
		t.Fatalf("language %q, matches %d, conflicts %d, wakes %d", language, matches, conflicts, wakes.Load())
	}
}

func TestAgentAdmissionRecoversLostCommitAcknowledgement(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne})
	service := newAgentAdmissions(s, 1)
	commits := 0
	service.Store = postgres.PlanningAgentAdmissions{Pool: s.pool, AfterCommit: func() error {
		commits++
		return io.ErrUnexpectedEOF
	}}
	service.Wake = func() { t.Error("receipt recovery signalled another admission") }
	id, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: readOne, InputRevision: 1, IdempotencyKey: strings.Repeat("u", 16),
	})
	if err != nil || id == "" || commits != 1 || s.count("agent_runs") != 1 || s.count("agent_run_events") != 1 {
		t.Fatalf("recovered %q, error %v, commits %d", id, err, commits)
	}
}

func TestAgentAdmissionRetriesWholeTransaction(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne})
	s.exec(`CREATE SEQUENCE admission_attempt`)
	s.exec(`CREATE FUNCTION reject_first_admission() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF nextval('admission_attempt') = 1 THEN
				RAISE EXCEPTION USING ERRCODE = '40001', MESSAGE = 'retry test';
			END IF;
			RETURN NEW;
		END; $$`)
	s.exec(`CREATE TRIGGER reject_first_admission BEFORE UPDATE OF current_run_id ON planning_sessions
		FOR EACH ROW EXECUTE FUNCTION reject_first_admission()`)
	service := newAgentAdmissions(s, 1)
	id, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: readOne, InputRevision: 1, IdempotencyKey: strings.Repeat("t", 16),
	})
	if err != nil || id == "" || s.count("agent_runs") != 1 || s.count("agent_run_events") != 1 {
		t.Fatalf("retried admission = %q, %v", id, err)
	}
}

func TestAgentAdmissionRejectsStaleInputsAndChecksCurrentAuthority(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne, group: groupID, request: groupRequest})
	s.insert(sessionRow{id: readTwo, updated: "2026-12-07T03:00:00Z"})
	service := newAgentAdmissions(s, 6)
	request := planning.AgentStartRequest{SessionID: readOne, InputRevision: 1, IdempotencyKey: "checked-admission-001"}
	assertError := func(actor, session string, revision int64, want error) {
		t.Helper()
		submission := request
		submission.SessionID, submission.InputRevision = session, revision
		id, err := service.Start(s.ctx, agentMember(actor), submission)
		if id != "" || !errors.Is(err, want) {
			t.Fatalf("run %q, error %v, want %v", id, err, want)
		}
	}
	assertError(minhID, readOne, 1, planning.ErrSessionNotFound)
	assertError(linhID, readTwo, 1, planning.ErrAgentModeRequired)
	assertError(linhID, readOne, 2, planning.ErrRevisionStale)
	s.exec(`UPDATE planning_sessions SET state = 'cancelled' WHERE id = $1`, readOne)
	_, err := service.Start(s.ctx, agentMember(linhID), request)
	var closed *planning.SessionClosedError
	if !errors.As(err, &closed) || closed.State != "cancelled" {
		t.Fatalf("closed workspace error = %v", err)
	}
	s.exec(`UPDATE planning_sessions SET state = 'open' WHERE id = $1`, readOne)
	s.exec(`UPDATE travel_groups SET budget_vnd = NULL WHERE id = $1`, groupID)
	assertError(linhID, readOne, 1, planning.ErrGroupBudgetRequired)
	s.exec(`UPDATE travel_groups SET budget_vnd = 3000000 WHERE id = $1`, groupID)
	s.exec(`UPDATE planning_sessions SET request = jsonb_set(request, '{participantIds}', '[]') WHERE id = $1`, readOne)
	assertError(linhID, readOne, 1, planning.ErrAgentTripInputs)
	s.exec(`UPDATE planning_sessions SET request = $2::jsonb WHERE id = $1`, readOne, groupRequest)
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)
	assertError(linhID, readOne, 1, planning.ErrAgentTripInputs)
	s.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, minhID)
	s.exec(`UPDATE checked_releases SET is_active = false WHERE is_active`)
	assertError(linhID, readOne, 1, planning.ErrReleaseUnavailable)
	if s.count("agent_runs") != 0 || s.count("agent_run_events") != 0 {
		t.Fatal("a rejected admission wrote a run or progress entry")
	}
	s.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r1'`)
	run, err := service.Start(s.ctx, agentMember(linhID), request)
	if err != nil || run == "" {
		t.Fatalf("unbound key admission: %q, %v", run, err)
	}
	insertAgentWorkspace(s, sessionRow{id: readTwoB, creator: minhID, group: groupID, request: groupRequest})
	other := request
	other.SessionID = readTwoB
	if id, err := service.Start(s.ctx, agentMember(minhID), other); err != nil || id == "" || id == run {
		t.Fatalf("another creator's independent start: %q, %v", id, err)
	}
	s.exec(`DELETE FROM group_memberships WHERE account_id = $1 AND group_id = $2`, minhID, groupID)
	assertError(minhID, readTwoB, 1, planning.ErrGroupNotFound)
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, linhID)
	assertError(linhID, readOne, 1, planning.ErrAccessDenied)
	if s.count("agent_runs") != 2 || s.count("agent_run_events") != 2 {
		t.Fatal("loss of access changed the admitted runs")
	}
}
