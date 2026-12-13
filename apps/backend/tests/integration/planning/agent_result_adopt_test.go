//go:build integration

package planningintegration

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const adoptionItem = "paths/planning/agent-run-result-adoption.yaml"

func adoptionJSON(input, draft, result int64) string {
	return fmt.Sprintf(`{"inputRevision":%d,"draftRevision":%d,"resultRevision":%d}`, input, draft, result)
}

// adopt submits an adoption as the account and checks the documented response.
func (p proposalRead) adopt(t *testing.T, status, account, run, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/planning-sessions/"+readOne+"/agent-runs/"+run+"/result/adoption", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept-Language", "en")
	raw, err := p.tokens.Issue(account, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+raw)
	response := httptest.NewRecorder()
	p.router.ServeHTTP(response, request)
	p.documentedAs(t, adoptionItem, "post", status, response)
	return response
}

// offeredRun ends a generation and returns the revision of its result.
func offeredRun(t *testing.T, validation string, outcome planning.AgentProgress) (proposalRead, int64) {
	t.Helper()
	p, _ := newGenerationRun(t)
	endGeneration(t, p, validation, outcome)
	return p, outcomeOf(t, p).ProgressRevision
}

// rejected checks a refused adoption and that it changed nothing.
func (p proposalRead) rejected(t *testing.T, status, problem, account, run, body string) map[string]any {
	t.Helper()
	before, workspace := p.kept(t), p.workspace(t)
	response := p.adopt(t, status, account, run, body)
	if got := problemType(t, response); got != problem {
		t.Errorf("%s as %s: problem %s, want %s", body, account, got, problem)
	}
	if p.kept(t) != before || p.workspace(t) != workspace {
		t.Errorf("%s: the rejection changed the run or the workspace", problem)
	}
	return decode(t, response)
}

// FEAT-006-T06.7-AC-01 and AC-02: adoption replaces the draft with the result
// and its provenance once, and a repeat is stale.
func TestAgentAdoptHTTPReplacesTheDraft(t *testing.T) {
	p, revision := offeredRun(t, "invalid", planning.AgentRepairLimitReached.Progress())
	body := decode(t, p.adopt(t, "200", linhID, p.runID, adoptionJSON(1, 3, revision)))
	draft, evaluation := body["draft"].(map[string]any), body["evaluation"].(map[string]any)
	if draft["draftRevision"] != float64(4) || len(resultStops(draft)) != 2 ||
		evaluation["draftRevision"] != float64(4) || len(evaluation["violations"].([]any)) == 0 {
		t.Errorf("session = %v", body)
	}

	var raw []byte
	var runID string
	if err := p.conn.QueryRow(p.ctx, `SELECT draft, draft_run_id FROM planning_sessions WHERE id = $1`, readOne).Scan(&raw, &runID); err != nil {
		t.Fatal(err)
	}
	var stored planning.DraftDocument
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	for _, date := range stored.Itinerary {
		for i := range date.Stops {
			date.Stops[i].StopID = ""
		}
	}
	got, want := fmt.Sprintf("%+v %+v", *stored.Provenance, stored.Itinerary),
		fmt.Sprintf("%+v %+v", *appliedDraft(p, 1, revision).Provenance, appliedDraft(p, 1, revision).Itinerary)
	if runID != p.runID || got != want {
		t.Errorf("draft of run %s:\n%s\nwant\n%s", runID, got, want)
	}
	outcome := outcomeOf(t, p)
	published := planning.AgentResultPublication{SelectionRevision: 1, ResultRevision: revision, AppliedDraftRevision: revisionOf(4)}
	if outcome.ProgressRevision != revision+1 || !reflect.DeepEqual(outcome.Published, &published) {
		t.Errorf("progress revision %d, published %+v", outcome.ProgressRevision, outcome.Published)
	}
	p.offers(t, true, false)
	if result := decode(t, p.result(t, "200")); result["resultRevision"] != float64(revision) || result["appliedDraftRevision"] != float64(4) {
		t.Errorf("result after adoption = %v", result)
	}

	stale := p.rejected(t, "409", "planning-revision-stale", linhID, p.runID, adoptionJSON(1, 3, revision))
	if current := stale["currentDraft"].(map[string]any); current["draftRevision"] != float64(4) || len(resultStops(current)) != 2 {
		t.Errorf("current draft = %v", current)
	}
	p.rejected(t, "409", "agent-result-not-editable", linhID, p.runID, adoptionJSON(1, 4, revision))
}

// FEAT-006-T06.7-AC-02 and AC-03: a refused adoption leaves the draft and the
// run as they were.
func TestAgentAdoptHTTPRejectsWithoutChange(t *testing.T) {
	p, revision := offeredRun(t, "invalid", planning.AgentRepairLimitReached.Progress())
	current := adoptionJSON(1, 3, revision)
	p.rejected(t, "409", "planning-revision-stale", linhID, p.runID, adoptionJSON(2, 3, revision))
	p.rejected(t, "409", "planning-revision-stale", linhID, p.runID, adoptionJSON(1, 2, revision))
	p.rejected(t, "409", "agent-result-stale", linhID, p.runID, adoptionJSON(1, 3, revision-1))
	p.rejected(t, "404", "planning-session-not-found", minhID, p.runID, current)
	p.rejected(t, "404", "agent-run-not-found", linhID, unknownID, current)
	p.rejected(t, "422", "invalid-input", linhID, p.runID, `{"inputRevision":1,"draftRevision":3}`)
	if cancel := p.send(t, http.MethodPost, "/planning-sessions/"+readOne+"/cancellation", linhID); cancel.Code != http.StatusOK {
		t.Fatalf("cancel = %d %s", cancel.Code, cancel.Body)
	}
	p.rejected(t, "409", "planning-session-closed", linhID, p.runID, current)

	for validation, outcome := range map[string]planning.AgentProgress{
		"valid":     {State: "completed", Milestone: "finished"},
		"unchecked": planning.AgentToolLimitReached.Progress(),
	} {
		t.Run(validation, func(t *testing.T) {
			p, revision := offeredRun(t, validation, outcome)
			draft := int64(3)
			if validation == "valid" {
				draft = 4
			}
			p.rejected(t, "409", "agent-result-not-editable", linhID, p.runID, adoptionJSON(1, draft, revision))
		})
	}
	t.Run("no result", func(t *testing.T) {
		p, _ := newGenerationRun(t)
		p.rejected(t, "409", "agent-result-not-editable", linhID, p.runID, adoptionJSON(1, 3, 1))
	})
}

// FEAT-006-T06.7-AC-03: the write decides again under its locks, so a result
// replaced after the request was checked cannot become the draft.
func TestAgentAdoptStoreDecidesUnderItsLocks(t *testing.T) {
	p, revision := offeredRun(t, "invalid", planning.AgentRepairLimitReached.Progress())
	before, workspace := p.kept(t), p.workspace(t)
	draft := appliedDraft(p, 1, revision-1)
	_, err := postgres.PlanningAgentAdoptions{Pool: p.pool}.AdoptAgentResult(p.ctx, planning.AgentAdoptionCommand{
		RunID: p.runID, ResultRevision: revision - 1,
		Edit: planning.SessionEdit{
			SessionID: readOne, CreatorID: linhID, Basis: planning.DraftBasis, ExpectedRevision: 3, ExpectedInputRevision: 1,
			Draft: &draft, AdvanceDraft: true, Event: planning.EventDraftEdited, At: time.Now(),
		},
	})
	if !errors.Is(err, planning.ErrAgentResultStale) {
		t.Errorf("error = %v, want %v", err, planning.ErrAgentResultStale)
	}
	if p.kept(t) != before || p.workspace(t) != workspace {
		t.Error("the refused write changed the run or the workspace")
	}
}
