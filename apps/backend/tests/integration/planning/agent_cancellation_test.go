//go:build integration

package planningintegration

import (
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
	s.exec(`UPDATE checked_releases SET is_active = false WHERE is_active`)
	path := "/planning-sessions/" + readOne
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
}
