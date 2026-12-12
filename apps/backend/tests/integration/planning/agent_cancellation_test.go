//go:build integration

package planningintegration

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentCancellationClosesWorkspaceAndFencesRun(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true})
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	service := newAgentAdmissions(s, 1)
	run, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: readOne, InputRevision: 1, IdempotencyKey: strings.Repeat("c", 16),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
		claim_expires_at = now() + interval '1 minute' WHERE id = $1`, run)
	s.exec(`UPDATE planning_sessions SET draft_run_id = $1 WHERE id = $2`, run, readOne)
	for _, state := range []string{"queued", "awaiting_confirmation", "completed"} {
		s.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision, input_snapshot,
			checked_release_id, model_profile_version, stage, state, stage_revision, progress_revision, queued_at, admitted_at, finished_at)
			SELECT gen_random_uuid(), session_id, actor_id, 'fixture-' || $2, start_digest, input_revision, input_snapshot,
				checked_release_id, model_profile_version, stage, $2, 1, 1, queued_at, admitted_at,
				CASE WHEN $2 = 'completed' THEN admitted_at END FROM agent_runs WHERE id = $1`, run, state)
	}
	var claim string
	if err := s.conn.QueryRow(s.ctx, `SELECT claim_token::text FROM agent_runs WHERE id = $1`, run).Scan(&claim); err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE checked_releases SET is_active = false WHERE is_active`)
	path := "/planning-sessions/" + readOne
	s.documentedAs(t, cancelItem, "post", "404", s.send(t, http.MethodPost, path+"/cancellation", minhID))
	if s.stateOf(readOne) != "open" || s.count("agent_run_events") != 1 {
		t.Fatal("denied cancellation changed persisted state")
	}
	response := s.send(t, http.MethodPost, path+"/cancellation", linhID)
	s.documentedAs(t, cancelItem, "post", "200", response)
	if body := decode(t, response); body["state"] != "cancelled" || body["draftRunId"] != run {
		t.Fatalf("cancelled workspace: %s", response.Body.String())
	}
	var fenced bool
	err = s.conn.QueryRow(s.ctx, `SELECT r.state = 'cancelled' AND r.stage_revision = 2
		AND r.progress_revision = 2 AND r.claim_token IS NULL AND r.claim_expires_at IS NULL
		AND p.state = 'cancelled' AND p.draft = $2::jsonb AND p.draft_run_id = r.id
		FROM agent_runs r JOIN planning_sessions p ON p.id = r.session_id WHERE r.id = $1`,
		run, stoppedDraft).Scan(&fenced)
	if err != nil || !fenced {
		t.Fatalf("cancellation fenced work and preserved draft = %t, error %v", fenced, err)
	}
	var cancelled, completed int
	err = s.conn.QueryRow(s.ctx, `SELECT count(*) FILTER (WHERE state = 'cancelled' AND outcome_code = 'cancelled'
			AND stage_revision = 2 AND progress_revision = 2),
		count(*) FILTER (WHERE state = 'completed' AND stage_revision = 1 AND progress_revision = 1)
		FROM agent_runs WHERE session_id = $1`, readOne).Scan(&cancelled, &completed)
	if err != nil || cancelled != 3 || completed != 1 || s.count("agent_run_events") != 4 {
		t.Fatalf("cancellation states = %d cancelled, %d completed, error %v", cancelled, completed, err)
	}
	// A late write with the obsolete claim and input revision cannot replace the draft.
	late, err := s.conn.Exec(s.ctx, `UPDATE planning_sessions p SET draft = '{}'::jsonb
		FROM agent_runs r WHERE p.id = r.session_id AND p.state = 'open'
		AND r.id = $1 AND r.claim_token = $2 AND r.stage_revision = 1 AND p.input_revision = r.input_revision`, run, claim)
	if err != nil || late.RowsAffected() != 0 {
		t.Fatalf("late claim write = %v, error %v", late, err)
	}
	got := s.send(t, http.MethodGet, path, linhID)
	s.documentedAs(t, sessionItem, "get", "200", got)
	if body := decode(t, got); body["state"] != "cancelled" || body["draftRunId"] != run {
		t.Fatalf("closed workspace could not be reloaded: %s", got.Body.String())
	}
	s.documentedAs(t, cancelItem, "post", "409", s.send(t, http.MethodPost, path+"/cancellation", linhID))
	saved := s.save(t, linhID, strings.Repeat("s", 16), reviewed{session: readOne, input: 1, draft: 1, digest: strings.Repeat("0", 64)}.body())
	s.documentedAs(t, schedulesItem, "post", "409", saved)
	if problemType(t, saved) != "planning-session-closed" {
		t.Fatalf("closed Agent workspace gave wrong Save problem: %s", saved.Body.String())
	}
}

func TestAgentCancellationWinsOverWaitingStart(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true})
	insertAgentWorkspace(s, sessionRow{id: readOne})
	gate := s.holdPublicationLock(t, 0)
	t.Cleanup(func() { _ = gate.tx.Rollback(s.ctx); gate.conn.Release() })
	service := newAgentAdmissions(s, 1)
	started := make(chan error, 1)
	go func() {
		_, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
			SessionID: readOne, InputRevision: 1, IdempotencyKey: strings.Repeat("r", 16),
		})
		started <- err
	}()
	s.waitForLockWaiter(t)
	response := s.send(t, http.MethodPost, "/planning-sessions/"+readOne+"/cancellation", linhID)
	s.documentedAs(t, cancelItem, "post", "200", response)
	gate.release(t, s.ctx)
	var closed *planning.SessionClosedError
	if err := <-started; !errors.As(err, &closed) || closed.State != "cancelled" || s.count("agent_runs") != 0 {
		t.Fatalf("competing Start: %v", err)
	}
}
