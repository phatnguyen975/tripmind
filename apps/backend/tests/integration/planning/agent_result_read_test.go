//go:build integration

package planningintegration

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const resultItem = "paths/planning/agent-run-result.yaml"

// readProjection is a checked draft of the run with its costs and, when it is
// invalid, the rules it breaks.
func readProjection(p proposalRead, validation string) planning.AgentResultProjection {
	projection := checkedProjection(p, validation)
	if validation == "unchecked" {
		return projection
	}
	amount := func(value planning.Vnd) *planning.Vnd { return &value }
	cost := func(ref string, value planning.Vnd) planning.AgentResultCost {
		return planning.AgentResultCost{Ref: ref, VisitChargeVnd: amount(value), TotalVnd: amount(value)}
	}
	projection.Spending = &planning.AgentResultSpending{TotalVnd: 120_000,
		Participants: []planning.AgentResultEstimate{
			{Ref: "traveler-1", EstimateVnd: 30_000, Complete: true},
			{Ref: "traveler-2", EstimateVnd: 90_000, Complete: true, ExceedsApplicableCap: true},
		},
		Stops: []planning.AgentResultStopCost{
			{StopIndex: 0, Costs: []planning.AgentResultCost{cost("traveler-1", 30_000), cost("traveler-2", 30_000)}},
			{StopIndex: 1, Costs: []planning.AgentResultCost{cost("traveler-2", 60_000)}},
		},
	}
	stop := 0
	projection.Warnings = []planning.AgentResultWarning{{Code: "forecastUnavailable", StopIndex: &stop, Date: "2026-12-12"}}
	if validation == "invalid" {
		projection.Violations = []planning.AgentResultViolation{
			{Code: "optionWrongPlace", StopIndex: &stop, Ref: "traveler-2", Item: "p002-m2", Date: "2026-12-12"},
		}
	}
	return projection
}

// endGeneration claims the generation, checkpoints a checked draft or preview
// and ends the run with the outcome.
func endGeneration(t *testing.T, p proposalRead, validation string, outcome planning.AgentProgress) {
	t.Helper()
	claim, data := claimedRun(t, p)
	saveResult(t, p, claim, &data, validation, readProjection(p, validation))
	if _, err := p.work.CommitAgentStage(p.ctx, claim, &data, outcome); err != nil {
		t.Fatal(err)
	}
}

// result reads the result of the run in English as the creator.
func (p proposalRead) result(t *testing.T, status string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/planning-sessions/"+readOne+"/agent-runs/"+p.runID+"/result", nil)
	raw, err := p.tokens.Issue(linhID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+raw)
	request.Header.Set("Accept-Language", "en")
	response := httptest.NewRecorder()
	p.router.ServeHTTP(response, request)
	p.documentedAs(t, resultItem, "get", status, response)
	return response
}

// offers checks what the run snapshot says about the result.
func (p proposalRead) offers(t *testing.T, available, adopt bool) {
	t.Helper()
	response := p.get(t, p.runID, linhID)
	p.documentedAs(t, runItem, "get", "200", response)
	body := decode(t, response)
	if body["resultAvailable"] != available || body["actions"].(map[string]any)["adoptResult"] != adopt {
		t.Errorf("snapshot offers result %v, adoption %v; want %t, %t",
			body["resultAvailable"], body["actions"].(map[string]any)["adoptResult"], available, adopt)
	}
}

func validationOf(body map[string]any) map[string]any { return body["validation"].(map[string]any) }

func resultStops(body map[string]any) (stops []map[string]any) {
	for _, day := range body["itinerary"].([]any) {
		for _, stop := range day.(map[string]any)["stops"].([]any) {
			stops = append(stops, stop.(map[string]any))
		}
	}
	return stops
}

// FEAT-006-T06.6-AC-01: a limited run offers its checked invalid draft with
// violations, costs and warnings, and its adoption.
func TestAgentResultHTTPReadsAnInvalidResult(t *testing.T) {
	p, _ := newGenerationRun(t)
	endGeneration(t, p, "invalid", planning.AgentRepairLimitReached.Progress())
	p.offers(t, true, true)
	before, workspace := p.kept(t), p.workspace(t)

	response := p.result(t, "200")
	body := decode(t, response)
	stored := outcomeOf(t, p)
	applied, present := body["appliedDraftRevision"]
	if body["runId"] != p.runID || body["resultRevision"] != float64(stored.ProgressRevision) || body["inputRevision"] != float64(1) ||
		body["selectionRevision"] != float64(1) || !present || applied != nil ||
		body["release"].(map[string]any)["version"] != "hcm-r1" || validationOf(body)["state"] != "invalid" {
		t.Errorf("result = %v", body)
	}
	stops := resultStops(body)
	if len(stops) != 2 || stops[0]["place"].(map[string]any)["placeId"] != "p001" || stops[0]["startMinute"] != float64(540) {
		t.Fatalf("itinerary = %v", body["itinerary"])
	}
	violations, warnings := validationOf(body)["violations"].([]any), validationOf(body)["warnings"].([]any)
	if len(violations) != 1 || len(warnings) != 1 {
		t.Fatalf("validation = %v", validationOf(body))
	}
	violation := violations[0].(map[string]any)
	if violation["code"] != "optionWrongPlace" || violation["stopId"] != stops[0]["stopId"] ||
		violation["participantId"] != minhID || violation["optionId"] != "p002-m2" || violation["message"] == "" {
		t.Errorf("violation = %v", violation)
	}
	spending := validationOf(body)["spending"].(map[string]any)
	costs := spending["stops"].([]any)
	people := spending["participants"].([]any)
	if spending["totalVnd"] != float64(120_000) || len(costs) != 2 || costs[1].(map[string]any)["stopId"] != stops[1]["stopId"] ||
		len(people) != 2 || people[1].(map[string]any)["participantId"] != minhID ||
		people[1].(map[string]any)["displayName"] == "" || people[1].(map[string]any)["exceedsApplicableCap"] != true {
		t.Errorf("spending = %v", spending)
	}
	for _, private := range []string{"traveler-", "accountId", "personalCap", "checkOrder", "stopIndex", "releaseId"} {
		if strings.Contains(response.Body.String(), private) {
			t.Errorf("the response holds %q: %s", private, response.Body)
		}
	}
	if again := p.result(t, "200"); again.Body.String() != response.Body.String() {
		t.Errorf("a second read differs:\n%s\nwas %s", again.Body, response.Body)
	}
	if p.kept(t) != before || p.workspace(t) != workspace {
		t.Error("reading changed the run or the workspace")
	}

	// A change of inputs keeps the result readable and closes its adoption.
	p.exec(`UPDATE planning_sessions SET input_revision = 2 WHERE id = $1`, readOne)
	p.offers(t, true, false)
	if again := p.result(t, "200"); again.Body.String() != response.Body.String() {
		t.Errorf("after an input change:\n%s\nwas %s", again.Body, response.Body)
	}
}

// FEAT-006-T06.6-AC-02: a preview has no spending and cannot be adopted, and an
// applied result shows the draft revision it was written as.
func TestAgentResultHTTPReadsAPreviewAndAnAppliedResult(t *testing.T) {
	t.Run("unchecked preview", func(t *testing.T) {
		p, _ := newGenerationRun(t)
		endGeneration(t, p, "unchecked", planning.AgentToolLimitReached.Progress())
		p.offers(t, true, false)
		body := decode(t, p.result(t, "200"))
		spending, present := validationOf(body)["spending"]
		if validationOf(body)["state"] != "unchecked" || !present || spending != nil ||
			body["appliedDraftRevision"] != nil || len(resultStops(body)) != 2 {
			t.Errorf("preview = %v", body)
		}
	})
	t.Run("applied valid result", func(t *testing.T) {
		p, _ := newGenerationRun(t)
		endGeneration(t, p, "valid", planning.AgentProgress{State: "completed", Milestone: "finished"})
		p.offers(t, true, false)
		body := decode(t, p.result(t, "200"))
		if validationOf(body)["state"] != "valid" || body["appliedDraftRevision"] != float64(4) ||
			len(validationOf(body)["violations"].([]any)) != 0 {
			t.Errorf("applied result = %v", body)
		}
	})
}

// FEAT-006-T06.6-AC-03: a run without a generation result has nothing to read,
// a cancelled session keeps its result, and nobody else learns of the run.
func TestAgentResultHTTPRefusesWithoutAResultOrAccess(t *testing.T) {
	p, _ := newGenerationRun(t)
	unavailable := func(when string) {
		t.Helper()
		if got := problemType(t, p.result(t, "409")); got != "agent-result-unavailable" {
			t.Errorf("%s: %s", when, got)
		}
		p.offers(t, false, false)
	}
	unavailable("queued")
	claim, data := claimedRun(t, p)
	saveResult(t, p, claim, &data, "invalid", readProjection(p, "invalid"))
	unavailable("processing with a checkpoint")
	if _, err := p.work.CommitAgentStage(p.ctx, claim, &data, planning.AgentRepairLimitReached.Progress()); err != nil {
		t.Fatal(err)
	}
	kept := p.result(t, "200").Body.String()

	refused := func(status, problem, session, run, account string) {
		t.Helper()
		response := p.send(t, http.MethodGet, "/planning-sessions/"+session+"/agent-runs/"+run+"/result", account)
		p.documentedAs(t, resultItem, "get", status, response)
		if got := problemType(t, response); got != problem {
			t.Errorf("%s/%s as %q: %s", session, run, account, got)
		}
	}
	refused("401", "invalid-access-token", readOne, p.runID, "")
	refused("403", "access-denied", readOne, p.runID, adminID)
	refused("404", "planning-session-not-found", readOne, p.runID, minhID)
	refused("404", "planning-session-not-found", unknownID, p.runID, linhID)
	refused("404", "agent-run-not-found", readOne, unknownID, linhID)
	refused("404", "agent-run-not-found", readOne, "bad-id", linhID)

	cancel := p.send(t, http.MethodPost, "/planning-sessions/"+readOne+"/cancellation", linhID)
	if cancel.Code != http.StatusOK {
		t.Fatalf("cancel = %d %s", cancel.Code, cancel.Body)
	}
	if now := p.result(t, "200").Body.String(); now != kept {
		t.Errorf("after cancellation:\n%s\nwas %s", now, kept)
	}
	p.offers(t, true, false)
}

// FEAT-006-T06.6-AC-03: reopening the selection drops the result it replaces.
func TestAgentResultHTTPDropsTheResultOfAReopenedSelection(t *testing.T) {
	p, _ := newGenerationRun(t)
	endGeneration(t, p, "invalid", planning.AgentRepairLimitReached.Progress())
	p.offers(t, true, true)
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, nil))
	if got := problemType(t, p.result(t, "409")); got != "agent-result-unavailable" {
		t.Errorf("reopened selection: %s", got)
	}
	p.offers(t, false, false)

	// The proposal stage of an unconfirmed run has no generation result either.
	unconfirmed := newProposalRead(t)
	commitProposal(t, unconfirmed.store, unconfirmed.work, groupProposal(planning.AgentProposalComplete, 10))
	if got := problemType(t, unconfirmed.result(t, "409")); got != "agent-result-unavailable" {
		t.Errorf("awaiting confirmation: %s", got)
	}
}
