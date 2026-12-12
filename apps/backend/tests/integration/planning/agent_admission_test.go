//go:build integration

package planningintegration

import (
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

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
}
