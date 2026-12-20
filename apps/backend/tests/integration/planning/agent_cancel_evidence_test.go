//go:build integration

package planningintegration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// cancelledRuns collects the evidence that stores report for cancelled runs.
type cancelledRuns struct {
	mu     sync.Mutex
	events []planning.AgentRunEvidence
}

func (c *cancelledRuns) record(_ context.Context, event planning.AgentRunEvidence) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, event)
}

func (c *cancelledRuns) snapshot() []planning.AgentRunEvidence {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]planning.AgentRunEvidence(nil), c.events...)
}

// requireCancelledEvidence checks that the reported evidence describes, once
// each, exactly the session's runs cancelled for the outcome, as stored.
func requireCancelledEvidence(t *testing.T, s *store, runs *cancelledRuns, session, outcome string, want int) {
	t.Helper()
	rows, err := s.conn.Query(s.ctx, `SELECT id::text, stage, stage_revision, processing_ms FROM agent_runs
		WHERE session_id = $1 AND state = 'cancelled' AND outcome_code = $2`, session, outcome)
	if err != nil {
		t.Fatal(err)
	}
	stored := map[string]planning.AgentRunEvidence{}
	for rows.Next() {
		var row planning.AgentRunEvidence
		var processing int64
		if err := rows.Scan(&row.RunID, &row.Stage, &row.StageRevision, &processing); err != nil {
			t.Fatal(err)
		}
		row.ActiveProcessing = time.Duration(processing) * time.Millisecond
		stored[row.RunID] = row
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	events := runs.snapshot()
	if len(stored) != want || len(events) != want {
		t.Fatalf("cancelled runs = %d stored, %d reported, want %d", len(stored), len(events), want)
	}
	for _, event := range events {
		row, ok := stored[event.RunID]
		if !ok || event.Kind != "terminal" || event.State != "cancelled" || event.Outcome != outcome || event.At.IsZero() ||
			event.Stage != row.Stage || event.StageRevision != row.StageRevision || event.ActiveProcessing != row.ActiveProcessing {
			t.Errorf("evidence = %+v, stored run %+v", event, row)
		}
		delete(stored, event.RunID)
	}
}

// BR-006: a superseded run reports its measured time once the start commits.
func TestAgentSupersededRunReportsItsCancellation(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	runs := &cancelledRuns{}
	service := newAgentAdmissions(s, 8)
	service.Store = postgres.PlanningAgentAdmissions{Pool: s.pool, OnAgentRunCancelled: runs.record}
	request := planning.AgentStartRequest{SessionID: readOne, InputRevision: 1, IdempotencyKey: "cancel-evidence-01"}
	original, err := service.Start(s.ctx, agentMember(linhID), request)
	if err != nil {
		t.Fatal(err)
	}
	if reported := runs.snapshot(); len(reported) != 0 {
		t.Fatalf("a first start reported cancellations: %+v", reported)
	}
	s.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
		claim_expires_at = now() + interval '1 minute', processing_ms = 2500 WHERE id = $1`, original)
	request.IdempotencyKey = "cancel-evidence-02"
	if _, err := service.Start(s.ctx, agentMember(linhID), request); err != nil {
		t.Fatal(err)
	}
	requireCancelledEvidence(t, s.store, runs, readOne, "superseded", 1)
}

// BR-006: a cancelled session reports the runs it ends.
func TestAgentSessionCancellationReportsItsRuns(t *testing.T) {
	s := newStartServer(t)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	run, err := newAgentAdmissions(s, 8).Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: readOne, InputRevision: 1, IdempotencyKey: "cancel-evidence-03",
	})
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE agent_runs SET processing_ms = 1200 WHERE id = $1`, run)
	runs := &cancelledRuns{}
	sessions := postgres.PlanningSessions{Pool: s.pool, AgentModeEnabled: true, OnAgentRunCancelled: runs.record}
	if _, err := sessions.CancelSession(s.ctx, minhID, readOne, time.Now()); err == nil {
		t.Fatal("another member cancelled the session")
	}
	if reported := runs.snapshot(); len(reported) != 0 {
		t.Fatalf("a refused cancellation reported runs: %+v", reported)
	}
	if _, err := sessions.CancelSession(s.ctx, linhID, readOne, time.Now()); err != nil {
		t.Fatal(err)
	}
	requireCancelledEvidence(t, s.store, runs, readOne, "cancelled", 1)
}
