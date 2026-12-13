//go:build integration

package planningintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const selectionItem = "paths/planning/agent-run-selection.yaml"

// newSelection is a run awaiting confirmation of revision 1 of ten candidates,
// in a workspace that holds an editable draft.
func newSelection(t *testing.T, configure ...func(*serverConfig)) proposalRead {
	t.Helper()
	p := newProposalRead(t, configure...)
	commitProposal(t, p.store, p.work, groupProposal(planning.AgentProposalComplete, 10))
	p.exec(`UPDATE planning_sessions SET draft = $2::jsonb, draft_revision = 3, draft_run_id = $3 WHERE id = $1`,
		readOne, stoppedDraft, p.runID)
	return p
}

// put sends PUT .../selection for the run as the account.
func (p proposalRead) put(t *testing.T, account, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPut,
		"/planning-sessions/"+readOne+"/agent-runs/"+path+"/selection", strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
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

// replace writes the sets as the creator and checks the answer against the
// contract.
func (p proposalRead) replace(t *testing.T, status, body string) *httptest.ResponseRecorder {
	t.Helper()
	response := p.put(t, linhID, p.runID, "application/json", body)
	p.documentedAs(t, selectionItem, "put", status, response)
	return response
}

func selectionJSON(revision int, pinned, removed []string) string {
	raw, _ := json.Marshal(map[string]any{"selectionRevision": revision,
		"pinnedPlaceIds": append([]string{}, pinned...), "removedPlaceIds": append([]string{}, removed...)})
	return string(raw)
}

func savedSelection(revision float64, pinned, removed []any) map[string]any {
	return map[string]any{"selectionRevision": revision, "pinnedPlaceIds": pinned,
		"removedPlaceIds": removed, "confirmed": false}
}

func (p proposalRead) scan(t *testing.T, query string) (value string) {
	t.Helper()
	if err := p.conn.QueryRow(p.ctx, query, p.runID).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

// workspace is the session with its editable draft and pointers.
func (p proposalRead) workspace(t *testing.T) string {
	t.Helper()
	return p.scan(t, `SELECT to_jsonb(s)::text FROM planning_sessions s
		JOIN agent_runs r ON r.session_id = s.id WHERE r.id = $1`)
}

func (p proposalRead) revisions(t *testing.T) string {
	t.Helper()
	return p.scan(t, `SELECT string_agg(concat_ws(' ', selection_revision, pinned_place_ids, removed_place_ids,
			confirmed_at IS NOT NULL), ', ' ORDER BY selection_revision)
		FROM agent_candidate_selections WHERE run_id = $1`)
}

// history is everything about a run that a selection write never changes.
func (p proposalRead) history(t *testing.T) string {
	t.Helper()
	return p.scan(t, `SELECT jsonb_build_object('admitted', admitted_at, 'firstProcessing', first_processing_at,
			'queued', queued_at, 'tools', tool_attempt_count, 'repairs', repair_rounds_used,
			'processing', processing_ms, 'inputs', input_snapshot, 'release', checked_release_id,
			'events', (SELECT jsonb_agg(to_jsonb(e) ORDER BY e.event_no) FROM agent_run_events e
				WHERE e.run_id = r.id AND e.event_no <= 3))::text
		FROM agent_runs r WHERE r.id = $1`)
}

// status is the part of a run that a selection write moves.
func (p proposalRead) status(t *testing.T) string {
	t.Helper()
	return p.scan(t, `SELECT concat_ws(' ', state, stage, progress_code, selection_revision, stage_revision,
			progress_revision, coalesce(outcome_code, '-'), finished_at IS NOT NULL,
			(SELECT count(*) FROM agent_run_events e WHERE e.run_id = r.id),
			(SELECT coalesce(e.details->>'state', '-') FROM agent_run_events e WHERE e.run_id = r.id
				ORDER BY e.event_no DESC LIMIT 1))
		FROM agent_runs r WHERE r.id = $1`)
}

// FEAT-006-T04.6-AC-01: a changed selection is the next unconfirmed revision
// with canonical sets, identical sets change nothing, and nothing is queued.
func TestAgentSelectionHTTPSavesTheNextRevision(t *testing.T) {
	p := newSelection(t)
	workspace, history := p.workspace(t), p.history(t)
	// The claim and the proposal outcome published three events.
	if got := p.status(t); got != "awaiting_confirmation proposal findingCandidates 1 2 3 - f 3 awaiting_confirmation" {
		t.Fatalf("seeded run = %s", got)
	}

	response := p.replace(t, "200", selectionJSON(1, []string{"p002", "p001"}, []string{"p010"}))
	want := savedSelection(2, []any{"p001", "p002"}, []any{"p010"})
	if got := decode(t, response); !reflect.DeepEqual(got, want) {
		t.Errorf("saved = %v", got)
	}
	if got := p.proposal(t, "200")["selection"]; !reflect.DeepEqual(got, want) {
		t.Errorf("read back = %v", got)
	}
	if got := p.revisions(t); got != "1 {} {} f, 2 {p001,p002} {p010} f" {
		t.Errorf("revisions = %s", got)
	}
	// Progress advances for the changed snapshot, without a new stage or wait.
	saved := "awaiting_confirmation proposal findingCandidates 2 2 4 - f 4 -"
	if got := p.status(t); got != saved {
		t.Errorf("run = %s", got)
	}

	before := p.kept(t)
	response = p.replace(t, "200", selectionJSON(2, []string{"p001", "p002"}, []string{"p010"}))
	if got := decode(t, response); !reflect.DeepEqual(got, want) {
		t.Errorf("identical sets = %v", got)
	}
	if got := p.kept(t); got != before {
		t.Errorf("identical sets changed the run:\n%s\nwas\n%s", got, before)
	}

	response = p.replace(t, "200", selectionJSON(2, nil, nil))
	if got := decode(t, response); !reflect.DeepEqual(got, savedSelection(3, []any{}, []any{})) {
		t.Errorf("cleared = %v", got)
	}
	if got := p.workspace(t); got != workspace {
		t.Errorf("the workspace changed:\n%s\nwas\n%s", got, workspace)
	}
	if got := p.history(t); got != history {
		t.Errorf("the run history changed:\n%s\nwas\n%s", got, history)
	}
	if claim, found, err := p.work.Claim(p.ctx, 5, time.Minute); found || err != nil {
		t.Errorf("work was queued: %+v, %v", claim, err)
	}
}

// refused checks one refusal and that it changed neither the run nor the draft.
func (p proposalRead) refused(t *testing.T, status, problem, body string) *httptest.ResponseRecorder {
	t.Helper()
	before, workspace := p.kept(t), p.workspace(t)
	response := p.replace(t, status, body)
	if got := problemType(t, response); got != problem {
		t.Errorf("%s: problem = %s, want %s", body, got, problem)
	}
	if got := p.kept(t); got != before {
		t.Errorf("%s changed the run:\n%s\nwas\n%s", body, got, before)
	}
	if got := p.workspace(t); got != workspace {
		t.Errorf("%s changed the workspace:\n%s\nwas\n%s", body, got, workspace)
	}
	return response
}

// FEAT-006-T04.6-AC-02: sets outside the rules, an older revision, and a run
// that cannot be edited keep the current revision.
func TestAgentSelectionHTTPRefusesAnUnacceptableWrite(t *testing.T) {
	p := newSelection(t)
	all := []string{"p001", "p002", "p003", "p004", "p005", "p006", "p007", "p008", "p009", "p010"}
	for body, want := range map[string][]string{
		selectionJSON(1, []string{"p001"}, []string{"p001"}): {"/removedPlaceIds/0"},
		selectionJSON(1, []string{"p011"}, nil):              {"/pinnedPlaceIds/0"},
		selectionJSON(1, nil, []string{"p002", "p002"}):      {"/removedPlaceIds/1"},
		selectionJSON(1, nil, all):                           {"/removedPlaceIds"},
		`{}`:                                                 {"/selectionRevision", "/pinnedPlaceIds", "/removedPlaceIds"},
		`{"selectionRevision":0,"pinnedPlaceIds":null,"removedPlaceIds":[1]}`: {"/selectionRevision",
			"/pinnedPlaceIds", "/removedPlaceIds/0"},
		`{"selectionRevision":1,"pinnedPlaceIds":[],"removedPlaceIds":[],"confirmed":true}`: {"/confirmed"},
		selectionJSON(1, append(slices.Clone(all), "p011", "p012", "p013"), nil):            {"/pinnedPlaceIds"},
	} {
		response := p.refused(t, "422", "invalid-input", body)
		if got := pointers(t, response); !slices.Equal(got, want) {
			t.Errorf("%s: pointers = %v, want %v", body, got, want)
		}
	}

	change := selectionJSON(1, nil, []string{"p001"})
	p.replace(t, "200", change)
	// The same request again names a revision that is no longer current.
	p.refused(t, "409", "agent-selection-stale", change)
	p.refused(t, "409", "agent-selection-stale", selectionJSON(3, nil, nil))

	p.exec(`UPDATE agent_runs SET state = 'queued' WHERE id = $1`, p.runID)
	p.refused(t, "409", "agent-selection-not-editable", selectionJSON(2, nil, nil))
	p.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
		claim_expires_at = '2026-12-07T04:00:00Z' WHERE id = $1`, p.runID)
	p.refused(t, "409", "agent-selection-not-editable", selectionJSON(2, nil, nil))

	t.Run("partial proposal", func(t *testing.T) {
		partial := newProposalRead(t)
		commitProposal(t, partial.store, partial.work, groupProposal(planning.AgentProposalPartial, 7,
			planning.AgentProposalInsufficientCandidates))
		partial.refused(t, "409", "agent-selection-not-editable", change)
	})
}

// FEAT-006-T04.6-AC-02: only the creator reaches the selection, and the body
// must be readable.
func TestAgentSelectionHTTPRefusesWithoutAccessOrABody(t *testing.T) {
	p := newSelection(t)
	before := p.kept(t)
	change := selectionJSON(1, nil, []string{"p001"})
	for _, tc := range []struct{ status, problem, account, path, contentType, body string }{
		{"400", "invalid-json", linhID, p.runID, "application/json", `{`},
		{"415", "unsupported-media-type", linhID, p.runID, "text/plain", change},
		{"401", "invalid-access-token", "", p.runID, "application/json", change},
		{"403", "access-denied", adminID, p.runID, "application/json", change},
		{"404", "planning-session-not-found", minhID, p.runID, "application/json", change},
		{"404", "agent-run-not-found", linhID, unknownID, "application/json", change},
		{"404", "agent-run-not-found", linhID, "bad-id", "application/json", change},
	} {
		response := p.put(t, tc.account, tc.path, tc.contentType, tc.body)
		p.documentedAs(t, selectionItem, "put", tc.status, response)
		if got := problemType(t, response); got != tc.problem {
			t.Errorf("%s: %s", tc.status, got)
		}
	}
	if got := p.kept(t); got != before {
		t.Errorf("a refused write changed the run:\n%s\nwas\n%s", got, before)
	}
}

// ended confirms revision 1 and leaves the run as a generation attempt would:
// finished, with a checked result and the given charges.
func (p proposalRead) ended(state, outcome string, tools, processingMs int) {
	p.exec(`UPDATE agent_candidate_selections SET confirmed_at = '2026-12-07T03:05:00Z',
		confirmation_digest = sha256('confirmation'::bytea) WHERE run_id = $1`, p.runID)
	p.exec(`UPDATE agent_runs SET state = $2, stage = 'generation', stage_revision = 4, progress_revision = 9,
		progress_code = 'finished', outcome_code = nullif($3, ''), finished_at = '2026-12-07T03:10:00Z',
		tool_attempt_count = $4, processing_ms = $5, repair_rounds_used = 1,
		checkpoint = '{"v":1,"stage":"generation","stageRevision":3,"data":{"checkedPlaceIds":["p001"],
			"result":{"selectionRevision":1,"value":{"validation":"valid","placeIds":["p001"]}}}}'
		WHERE id = $1`, p.runID, state, outcome, tools, processingMs)
}

// actions reads which selection actions the run snapshot offers.
func (p proposalRead) actions(t *testing.T) (edit, confirm bool) {
	t.Helper()
	response := p.get(t, p.runID, linhID)
	p.documentedAs(t, runItem, "get", "200", response)
	open := decode(t, response)["actions"].(map[string]any)
	return open["editSelection"] == true, open["confirmSelection"] == true
}

// FEAT-006-T04.6-AC-03: an ended run with allowance left returns to awaiting
// confirmation of the new revision, keeping its history and the draft.
func TestAgentSelectionHTTPReopensAnEndedRun(t *testing.T) {
	for _, tc := range []struct{ state, outcome string }{
		{"completed", ""}, {"limited", "repairLimit"}, {"failed", "providerUnavailable"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			p := newSelection(t)
			p.ended(tc.state, tc.outcome, 10, 89_999)
			workspace, history := p.workspace(t), p.history(t)
			// The ended run still offers the edit, and nothing to confirm yet.
			if edit, confirm := p.actions(t); !edit || confirm {
				t.Errorf("ended run offers edit %t, confirm %t", edit, confirm)
			}

			response := p.replace(t, "200", selectionJSON(1, []string{"p001"}, nil))
			if got := decode(t, response); !reflect.DeepEqual(got, savedSelection(2, []any{"p001"}, []any{})) {
				t.Errorf("saved = %v", got)
			}
			want := "awaiting_confirmation proposal findingCandidates 2 5 10 - f 4 awaiting_confirmation"
			if got := p.status(t); got != want {
				t.Errorf("run = %s", got)
			}
			// The old result projection is gone and the checked places stay.
			if got := p.scan(t, `SELECT (checkpoint->'data')::text FROM agent_runs WHERE id = $1`); got != `{"checkedPlaceIds": ["p001"]}` {
				t.Errorf("checkpoint data = %s", got)
			}
			if got := p.revisions(t); got != "1 {} {} t, 2 {p001} {} f" {
				t.Errorf("revisions = %s", got)
			}
			if got := p.workspace(t); got != workspace {
				t.Errorf("the workspace changed:\n%s\nwas\n%s", got, workspace)
			}
			if got := p.history(t); got != history {
				t.Errorf("the run history changed:\n%s\nwas\n%s", got, history)
			}
			if available, actions, outcome := p.snapshot(t); !available || !actions || outcome != "" {
				t.Errorf("snapshot offers proposal %t, actions %t, outcome %q", available, actions, outcome)
			}
			if claim, found, err := p.work.Claim(p.ctx, 5, time.Minute); found || err != nil {
				t.Errorf("work was queued: %+v, %v", claim, err)
			}
		})
	}
}

// FEAT-006-T04.6-AC-04: no allowance, changed inputs and a closed session each
// keep the selection and the draft.
func TestAgentSelectionHTTPRefusesToReopen(t *testing.T) {
	change := selectionJSON(1, []string{"p001"}, nil)
	for name, tc := range map[string]struct {
		tools, processingMs int
		arrange             string
		problem             string
	}{
		"no time left":      {2, 90_000, "", "agent-run-limit-reached"},
		"no tool room left": {11, 0, "", "agent-run-limit-reached"},
		"inputs changed": {2, 0, `UPDATE planning_sessions SET input_revision = 2 WHERE id = $1`,
			"agent-input-revision-stale"},
		"closed session": {2, 0, `UPDATE planning_sessions SET state = 'cancelled' WHERE id = $1`,
			"planning-session-closed"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newSelection(t)
			p.ended("completed", "", tc.tools, tc.processingMs)
			if tc.arrange != "" {
				p.exec(tc.arrange, readOne)
			}
			if edit, confirm := p.actions(t); edit || confirm {
				t.Errorf("snapshot offers edit %t, confirm %t", edit, confirm)
			}
			response := p.refused(t, "409", tc.problem, change)
			if name == "closed session" {
				if body := decode(t, response); body["state"] != "cancelled" {
					t.Errorf("closed = %v", body)
				}
			}
		})
	}
	t.Run("replaced run", func(t *testing.T) {
		p := newSelection(t)
		p.ended("completed", "", 2, 0)
		p.exec(`UPDATE planning_sessions SET current_run_id = NULL WHERE id = $1`, readOne)
		p.refused(t, "409", "agent-selection-not-editable", change)
	})
}

// FEAT-006-T04.6-AC-05: two writes for one revision that are both under way
// produce one new revision and one stale conflict.
func TestAgentSelectionHTTPConcurrentWritesMakeOneRevision(t *testing.T) {
	p := newSelection(t)
	gate, err := p.pool.Begin(p.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gate.Rollback(p.ctx) }()
	if _, err := gate.Exec(p.ctx, `SELECT 1 FROM planning_sessions WHERE id = $1 FOR UPDATE`, readOne); err != nil {
		t.Fatal(err)
	}

	change := selectionJSON(1, nil, []string{"p001"})
	answers := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { answers <- p.put(t, linhID, p.runID, "application/json", change) }()
	}
	deadline := time.Now().Add(gateTimeout)
	for waiting := 0; waiting < 2; time.Sleep(5 * time.Millisecond) {
		if err := p.conn.QueryRow(p.ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) || len(answers) > 0 {
			t.Fatalf("%d writes wait for the workspace, %d answered early", waiting, len(answers))
		}
	}
	if err := gate.Commit(p.ctx); err != nil {
		t.Fatal(err)
	}

	var statuses []int
	for range 2 {
		response := <-answers
		statuses = append(statuses, response.Code)
		if response.Code == http.StatusConflict {
			p.documentedAs(t, selectionItem, "put", "409", response)
			if got := problemType(t, response); got != "agent-selection-stale" {
				t.Errorf("conflict = %s", got)
			}
		}
	}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{http.StatusOK, http.StatusConflict}) {
		t.Errorf("statuses = %v", statuses)
	}
	if got := p.revisions(t); got != "1 {} {} f, 2 {} {p001} f" {
		t.Errorf("revisions = %s", got)
	}
}
