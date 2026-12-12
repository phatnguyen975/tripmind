//go:build integration

package planningintegration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentInputChangeFencesRunAndPreservesDraft(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true})
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft})
	service := newAgentAdmissions(s, 1)
	run, err := service.Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: readOne, InputRevision: 1, IdempotencyKey: strings.Repeat("v", 16),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
		claim_expires_at = now() + interval '1 minute' WHERE id = $1`, run)
	s.exec(`UPDATE planning_sessions SET draft_run_id = $1 WHERE id = $2`, run, readOne)
	patched := s.patch(t, linhID, readOne, change(1, `"startingPlaceId":"p001"`))
	s.documentedAs(t, sessionItem, "patch", "200", patched)
	if patched.Code != http.StatusOK || decode(t, patched)["draftRunId"] != run {
		t.Fatalf("draft provenance: %s", patched.Body.String())
	}
	var fenced bool
	err = s.conn.QueryRow(s.ctx, `SELECT r.state = 'cancelled' AND r.stage_revision = 2
		AND r.progress_revision = 2 AND r.outcome_code = 'inputsChanged'
		AND r.claim_token IS NULL AND r.claim_expires_at IS NULL
		AND p.input_revision = 2 AND p.draft_revision = 1 AND p.draft = $2::jsonb
		FROM agent_runs r JOIN planning_sessions p ON p.id = r.session_id WHERE r.id = $1`,
		run, stoppedDraft).Scan(&fenced)
	if err != nil || !fenced {
		t.Fatalf("input change fenced old claim = %t, error %v", fenced, err)
	}
}
