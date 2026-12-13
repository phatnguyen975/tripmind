//go:build integration

package planningintegration

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const confirmationItem = "paths/planning/agent-run-confirmation.yaml"

// post sends POST .../confirmation for the run as the account.
func (p proposalRead) postConfirmation(t *testing.T, account, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost,
		"/planning-sessions/"+readOne+"/agent-runs/"+path+"/confirmation", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if account != "" {
		raw, err := p.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	request.Header.Set("Accept-Language", "en")
	response := httptest.NewRecorder()
	p.router.ServeHTTP(response, request)
	return response
}

func revisionJSON(revision int) string {
	return `{"selectionRevision":` + strconv.Itoa(revision) + `}`
}

// confirm confirms a revision as the creator and checks the contract.
func (p proposalRead) confirm(t *testing.T, status string, revision int) *httptest.ResponseRecorder {
	t.Helper()
	response := p.postConfirmation(t, linhID, p.runID, revisionJSON(revision))
	p.documentedAs(t, confirmationItem, "post", status, response)
	return response
}

// unconfirmed checks a refusal that seals, queues and changes nothing.
func (p proposalRead) unconfirmed(t *testing.T, status, problem string, revision int) *httptest.ResponseRecorder {
	t.Helper()
	before, workspace := p.kept(t), p.workspace(t)
	response := p.confirm(t, status, revision)
	if got := problemType(t, response); got != problem {
		t.Errorf("problem = %s, want %s", got, problem)
	}
	if got := p.kept(t); got != before {
		t.Errorf("the run changed:\n%s\nwas\n%s", got, before)
	}
	if got := p.workspace(t); got != workspace {
		t.Errorf("the workspace changed:\n%s\nwas\n%s", got, workspace)
	}
	return response
}

// FEAT-006-T04.7-AC-01 and AC-06: confirming seals exactly the current revision
// and queues its generation, which alone can then be claimed.
func TestAgentConfirmationHTTPQueuesGeneration(t *testing.T) {
	p := newSelection(t)
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, []string{"p002"}))
	charges := `SELECT concat_ws(' ', admitted_at, first_processing_at, tool_attempt_count, repair_rounds_used,
		processing_ms) FROM agent_runs WHERE id = $1`
	workspace, carried := p.workspace(t), p.scan(t, charges)

	response := p.confirm(t, "202", 2)
	if got := response.Header().Get("Location"); got != "/planning-sessions/"+readOne+"/agent-runs/"+p.runID {
		t.Errorf("Location = %q", got)
	}
	body := decode(t, response)
	if body["runId"] != p.runID || body["state"] != "queued" || body["phase"] != "generation" ||
		body["milestone"] != "queued" || body["selectionRevision"] != float64(2) {
		t.Errorf("snapshot = %v", body)
	}
	if got := p.status(t); got != "queued generation queued 2 3 5 - f 5 -" {
		t.Errorf("run = %s", got)
	}
	if got := p.revisions(t); got != "1 {} {} f, 2 {p001} {p002} t" {
		t.Errorf("revisions = %s", got)
	}
	if got := p.scan(t, `SELECT concat_ws(' ', octet_length(c.confirmation_digest), c.confirmed_at = r.queued_at)
		FROM agent_runs r JOIN agent_candidate_selections c
		ON c.run_id = r.id AND c.selection_revision = r.selection_revision WHERE r.id = $1`); got != "32 t" {
		t.Errorf("seal = %s", got)
	}
	if got := p.workspace(t); got != workspace {
		t.Errorf("the workspace changed:\n%s\nwas\n%s", got, workspace)
	}
	// Charges and admission are carried into generation.
	if got := p.scan(t, charges); got != carried {
		t.Errorf("charges = %s, was %s", got, carried)
	}
	claim, found, err := p.work.Claim(p.ctx, 5, time.Minute)
	if err != nil || !found || claim.RunID != p.runID || claim.Stage != "generation" ||
		claim.SelectionRevision == nil || *claim.SelectionRevision != 2 {
		t.Errorf("generation claim = %+v, %t, %v", claim, found, err)
	}
}

// FEAT-006-T04.7-AC-06: a generation stage whose current revision is not
// confirmed is never claimed, queued or after an expired lease.
func TestAgentConfirmationGuardsTheGenerationClaim(t *testing.T) {
	p := newSelection(t)
	p.exec(`UPDATE agent_runs SET stage = 'generation', state = 'queued', queued_at = '2026-12-07T03:00:00Z'
		WHERE id = $1`, p.runID)
	if claim, found, err := p.work.Claim(p.ctx, 5, time.Minute); found || err != nil {
		t.Errorf("unconfirmed queued claim = %+v, %v", claim, err)
	}
	p.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
		claim_expires_at = '2026-12-07T03:00:00Z' WHERE id = $1`, p.runID)
	if claim, found, err := p.work.Claim(p.ctx, 5, time.Minute); found || err != nil {
		t.Errorf("unconfirmed expired claim = %+v, %v", claim, err)
	}
}

// FEAT-006-T04.7-AC-02: identical confirmations queue one generation, and a
// later repeat replays the current snapshot.
func TestAgentConfirmationHTTPReplaysWithoutQueueingAgain(t *testing.T) {
	p := newSelection(t)
	gate, err := p.pool.Begin(p.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gate.Rollback(p.ctx) }()
	if _, err := gate.Exec(p.ctx, `SELECT 1 FROM planning_sessions WHERE id = $1 FOR UPDATE`, readOne); err != nil {
		t.Fatal(err)
	}
	answers := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { answers <- p.postConfirmation(t, linhID, p.runID, revisionJSON(1)) }()
	}
	deadline := time.Now().Add(gateTimeout)
	for waiting := 0; waiting < 2; time.Sleep(5 * time.Millisecond) {
		if err := p.conn.QueryRow(p.ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) || len(answers) > 0 {
			t.Fatalf("%d confirmations wait, %d answered early", waiting, len(answers))
		}
	}
	if err := gate.Commit(p.ctx); err != nil {
		t.Fatal(err)
	}
	var statuses []int
	var snapshots []map[string]any
	for range 2 {
		response := <-answers
		statuses = append(statuses, response.Code)
		p.documentedAs(t, confirmationItem, "post", strconv.Itoa(response.Code), response)
		snapshots = append(snapshots, decode(t, response))
	}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{http.StatusOK, http.StatusAccepted}) || !reflect.DeepEqual(snapshots[0], snapshots[1]) {
		t.Errorf("answers = %v, %v", statuses, snapshots)
	}
	queued := "queued generation queued 1 3 4 - f 4 -"
	if got := p.status(t); got != queued {
		t.Errorf("run = %s", got)
	}

	// The run has ended and the session is saved: the repeat still replays.
	p.exec(`UPDATE agent_runs SET state = 'completed', finished_at = now() WHERE id = $1`, p.runID)
	p.exec(`UPDATE planning_sessions SET state = 'saved' WHERE id = $1`, readOne)
	before := p.kept(t)
	if body := decode(t, p.confirm(t, "200", 1)); body["state"] != "completed" || body["phase"] != "generation" {
		t.Errorf("replay = %v", body)
	}
	if got := p.kept(t); got != before {
		t.Errorf("a replay changed the run:\n%s\nwas\n%s", got, before)
	}
}

// FEAT-006-T04.7-AC-03: a stale, unconfirmable or outdated confirmation and a
// closed session queue nothing.
func TestAgentConfirmationHTTPRefusesAndChangesNothing(t *testing.T) {
	p := newSelection(t)
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, nil))
	p.unconfirmed(t, "409", "agent-selection-stale", 1)
	p.exec(`UPDATE planning_sessions SET input_revision = 2 WHERE id = $1`, readOne)
	p.unconfirmed(t, "409", "agent-input-revision-stale", 2)
	p.exec(`UPDATE planning_sessions SET state = 'cancelled' WHERE id = $1`, readOne)
	if body := decode(t, p.unconfirmed(t, "409", "planning-session-closed", 2)); body["state"] != "cancelled" {
		t.Errorf("closed = %v", body)
	}
	for _, tc := range []struct{ status, problem, account, path, body string }{
		{"400", "invalid-json", linhID, p.runID, `{`},
		{"422", "invalid-input", linhID, p.runID, `{}`},
		{"422", "invalid-input", linhID, p.runID, `{"selectionRevision":2,"pinnedPlaceIds":[]}`},
		{"401", "invalid-access-token", "", p.runID, revisionJSON(2)},
		{"403", "access-denied", adminID, p.runID, revisionJSON(2)},
		{"404", "planning-session-not-found", minhID, p.runID, revisionJSON(2)},
		{"404", "agent-run-not-found", linhID, unknownID, revisionJSON(2)},
	} {
		response := p.postConfirmation(t, tc.account, tc.path, tc.body)
		p.documentedAs(t, confirmationItem, "post", tc.status, response)
		if got := problemType(t, response); got != tc.problem {
			t.Errorf("%s: %s", tc.status, got)
		}
	}

	t.Run("partial proposal", func(t *testing.T) {
		partial := newProposalRead(t)
		commitProposal(t, partial.store, partial.work, groupProposal(planning.AgentProposalPartial, 7,
			planning.AgentProposalInsufficientCandidates))
		partial.unconfirmed(t, "409", "agent-selection-not-confirmable", 1)
	})
}

// FEAT-006-T04.7-AC-04: a full queue leaves the revision unconfirmed, and the
// same request succeeds once there is room.
func TestAgentConfirmationHTTPWaitsForQueueCapacity(t *testing.T) {
	p := newSelection(t)
	insertAgentWorkspace(p.startServer, sessionRow{id: unknownID, group: groupID, request: groupRequest})
	other, err := newAgentAdmissions(p.startServer, 1).Start(p.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: unknownID, InputRevision: 1, IdempotencyKey: "queue-filler-0001",
	})
	if err != nil {
		t.Fatal(err)
	}
	p.unconfirmed(t, "503", "agent-queue-unavailable", 1)
	p.exec(`UPDATE agent_runs SET state = 'cancelled', finished_at = now() WHERE id = $1`, other)
	p.confirm(t, "202", 1)
	if got := p.status(t); got != "queued generation queued 1 3 4 - f 4 -" {
		t.Errorf("run = %s", got)
	}
}

// FEAT-006-T04.7-AC-05: a reselected revision confirms on the same run under
// its remaining counters; without allowance it does not.
func TestAgentConfirmationHTTPContinuesAReopenedRun(t *testing.T) {
	p := newSelection(t)
	p.ended("completed", "", 10, 1000)
	p.replace(t, "200", selectionJSON(1, nil, []string{"p001"}))
	p.confirm(t, "202", 2)
	if got := p.scan(t, `SELECT concat_ws(' ', state, stage, selection_revision, tool_attempt_count,
		repair_rounds_used, processing_ms, (SELECT count(*) FROM agent_runs)) FROM agent_runs WHERE id = $1`); got != "queued generation 2 10 1 1000 1" {
		t.Errorf("run = %s", got)
	}

	spent := newSelection(t)
	spent.exec(`UPDATE agent_runs SET tool_attempt_count = 11 WHERE id = $1`, spent.runID)
	spent.unconfirmed(t, "409", "agent-run-limit-reached", 1)
}
