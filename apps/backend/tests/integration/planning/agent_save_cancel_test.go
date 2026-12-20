//go:build integration

package planningintegration

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// savedRuns are the runs of the session with the columns that a cancellation
// writes, one line each and ordered by the state they started in.
const savedRuns = `SELECT string_agg(concat_ws(' ', regexp_replace(start_key, '^proposal-.*', 'claimed'), state,
		coalesce(outcome_code, '-'), num_nonnulls(claim_token, claim_expires_at, processing_accounted_at),
		finished_at IS NOT NULL, stage_revision, progress_revision), ', ' ORDER BY start_key)
	FROM agent_runs WHERE session_id = $1`

// An accepted Save closes the session, so its queued, processing and
// awaiting-confirmation runs are cancelled and leave the pending queue. A
// rejected Save and a replay change no run.
func TestAgentSaveCancelsThePendingRunsOfTheSession(t *testing.T) {
	ended := &cancelledRuns{}
	p := newPublishableDraft(t, func(cfg *serverConfig) { cfg.cancelled = ended.record })
	for _, state := range []string{"queued", "awaiting_confirmation", "completed"} {
		p.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision, input_snapshot,
			checked_release_id, model_profile_version, stage, state, stage_revision, progress_revision, queued_at, admitted_at, finished_at)
			SELECT gen_random_uuid(), session_id, actor_id, 'fixture-' || $2, start_digest, input_revision, input_snapshot,
				checked_release_id, model_profile_version, 'proposal', $2, 1, 1, queued_at, admitted_at,
				CASE WHEN $2 = 'completed' THEN admitted_at END FROM agent_runs WHERE id = $1`, p.runID, state)
	}
	p.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
		claim_expires_at = now() + interval '1 minute', processing_accounted_at = now(), processing_ms = 4321 WHERE id = $1`, p.runID)
	insertAgentWorkspace(p.startServer, sessionRow{id: readTwo, group: groupID, request: groupRequest})
	startElsewhere := func() error {
		_, err := newAgentAdmissions(p.startServer, 1).Start(p.ctx, agentMember(linhID), planning.AgentStartRequest{
			SessionID: readTwo, InputRevision: 1, IdempotencyKey: "after-the-save-01",
		})
		return err
	}
	review := p.review(t, readOne)
	before, events := p.scalar(savedRuns, readOne), p.count("agent_run_events")

	wrong := review
	wrong.digest = strings.Repeat("0", 64)
	if rejected := p.save(t, linhID, "save-key-rejected-1", wrong.body()); rejected.Code != http.StatusConflict {
		t.Fatalf("Save of another estimate = %d %s", rejected.Code, rejected.Body.String())
	}
	if got := p.scalar(savedRuns, readOne); got != before || p.count("agent_run_events") != events {
		t.Errorf("a rejected Save changed the runs:\n%s\nwas\n%s", got, before)
	}
	if err := startElsewhere(); !errors.Is(err, planning.ErrAgentQueueFull) {
		t.Errorf("Start while the session is open = %v, want a full queue", err)
	}

	p.documentedAs(t, schedulesItem, "post", "201", p.save(t, linhID, saveKey, review.body()))

	cancelled := "claimed cancelled cancelled 0 t"
	want := []string{
		"fixture-awaiting_confirmation cancelled cancelled 0 t 2 2",
		"fixture-completed completed - 0 t 1 1",
		"fixture-queued cancelled cancelled 0 t 2 2",
		cancelled,
	}
	got := p.scalar(savedRuns, readOne)
	if !strings.HasPrefix(got, strings.Join(want[:3], ", ")+", "+cancelled) {
		t.Errorf("runs after Save = %s\nwant %s", got, strings.Join(want, ", "))
	}
	if appended := p.count("agent_run_events") - events; appended != 3 {
		t.Errorf("events appended by the Save = %d, want 3", appended)
	}
	requireCancelledEvidence(t, p.store, ended, readOne, "cancelled", 3)

	if err := startElsewhere(); err != nil {
		t.Errorf("Start after the Save = %v, want a free place in the queue", err)
	}

	// No request leaves a pending run in a saved session. One is stored here so
	// that a replay has something it could wrongly cancel.
	p.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision, input_snapshot,
		checked_release_id, model_profile_version, stage, state, stage_revision, progress_revision, queued_at, admitted_at)
		SELECT gen_random_uuid(), session_id, actor_id, 'fixture-late', start_digest, input_revision, input_snapshot,
			checked_release_id, model_profile_version, 'proposal', 'queued', 1, 1, queued_at, admitted_at
		FROM agent_runs WHERE id = $1`, p.runID)
	got, events = p.scalar(savedRuns, readOne), p.count("agent_run_events")
	p.documentedAs(t, schedulesItem, "post", "200", p.save(t, linhID, saveKey, review.body()))
	if replayed := p.scalar(savedRuns, readOne); replayed != got || p.count("agent_run_events") != events {
		t.Errorf("a replay changed the runs:\n%s\nwas\n%s", replayed, got)
	}
	if reported := ended.snapshot(); len(reported) != 3 {
		t.Errorf("cancellations reported after the replay = %d, want the Save's 3", len(reported))
	}
}

// A claim that commits while the Save holds its locks is cancelled by that
// Save, and its late write is stale.
func TestAgentSaveCancelsARunClaimedWhileItRuns(t *testing.T) {
	probe := &saveProbe{}
	p := newPublishableDraft(t, func(config *serverConfig) { config.hook = probe.hook })
	review := p.review(t, readOne)
	probe.pause(postgres.SavePointAfterLocks)
	saved := make(chan *httptest.ResponseRecorder, 1)
	go func() { saved <- p.save(t, linhID, saveKey, review.body()) }()
	probe.waitFor(t, postgres.SavePointAfterLocks, 1)

	claim, found, err := p.work.Claim(p.ctx, 1, time.Minute)
	if err != nil || !found {
		t.Fatalf("claim while the Save holds its locks = %t, %v", found, err)
	}
	probe.resume()
	response := <-saved

	p.documentedAs(t, schedulesItem, "post", "201", response)
	if got := p.scalar(`SELECT concat_ws(' ', state, outcome_code, num_nonnulls(claim_token, claim_expires_at))
		FROM agent_runs WHERE id = $1`, p.runID); got != "cancelled cancelled 0" {
		t.Errorf("run = %s, want cancelled cancelled 0", got)
	}
	events := p.count("agent_run_events")
	err = p.work.PublishProgress(p.ctx, claim, planning.AgentProgress{Milestone: "checkingSchedule"})
	if !errors.Is(err, planning.ErrAgentClaimStale) || p.count("agent_run_events") != events {
		t.Errorf("late write = %v, want a stale claim that changes nothing", err)
	}
	// A deadlock would be retried and would reach the locks again.
	if got := probe.count(postgres.SavePointAfterLocks); got != 1 {
		t.Errorf("Save attempts = %d, want 1", got)
	}
}

// A confirmation that waits for the Save finds the session closed and queues
// nothing.
func TestAgentSaveCancelsARunThatAConfirmationWaitsFor(t *testing.T) {
	probe := &saveProbe{}
	p := newSelection(t, func(config *serverConfig) { config.hook = probe.hook })
	p.publishRelease(sellingRelease("hcm-r2", nil))
	// A draft that the creator wrote by hand names no run.
	p.exec(`UPDATE planning_sessions SET draft = $2::jsonb, draft_run_id = NULL WHERE id = $1`,
		readOne, strings.Replace(twoStopDraft(p.runID, 1, 1), agentHead(p.runID), `"v":2`, 1))
	review := p.review(t, readOne)
	probe.pause(postgres.SavePointAfterLocks)
	saved, confirmed := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
	go func() { saved <- p.save(t, linhID, saveKey, review.body()) }()
	probe.waitFor(t, postgres.SavePointAfterLocks, 1)
	go func() { confirmed <- p.postConfirmation(t, linhID, p.runID, revisionJSON(1)) }()
	// It waits for the group row that the Save holds.
	for deadline := time.Now().Add(gateTimeout); p.scalar(`SELECT count(*)::text FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock'`) == "0"; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the confirmation never waited for the Save")
		}
	}

	probe.resume()

	p.documentedAs(t, schedulesItem, "post", "201", <-saved)
	refused := <-confirmed
	p.documentedAs(t, confirmationItem, "post", "409", refused)
	if got := p.scalar(`SELECT concat_ws(' ', r.state, r.outcome_code, c.confirmed_at IS NOT NULL)
		FROM agent_runs r JOIN agent_candidate_selections c ON c.run_id = r.id WHERE r.id = $1`, p.runID); got != "cancelled cancelled f" {
		t.Errorf("run = %s, want cancelled cancelled f", got)
	}
	if got := probe.count(postgres.SavePointAfterLocks); got != 1 {
		t.Errorf("Save attempts = %d, want 1", got)
	}
}
