//go:build integration

package planningintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	proposalItem = "paths/planning/agent-run-proposal.yaml"
	runItem      = "paths/planning/agent-run.yaml"
)

// proposalRead is a group run of Linh and Minh, admitted under hcm-r1.
type proposalRead struct {
	*startServer
	runID string
	work  postgres.PlanningAgentWork
}

func newProposalRead(t *testing.T, configure ...func(*serverConfig)) proposalRead {
	t.Helper()
	config := serverConfig{published: true, now: at(2026, time.December, 7, 10, 0), agentMode: true}
	for _, change := range configure {
		change(&config)
	}
	s := newConfiguredServer(t, config)
	insertAgentWorkspace(s, sessionRow{id: readOne, group: groupID, request: groupRequest})
	runID, err := newAgentAdmissions(s, 5).Start(s.ctx, agentMember(linhID), planning.AgentStartRequest{
		SessionID: readOne, InputRevision: 1, IdempotencyKey: "proposal-read-0001",
	})
	if err != nil {
		t.Fatal(err)
	}
	return proposalRead{startServer: s, runID: runID,
		work: postgres.PlanningAgentWork{Pool: s.pool, Now: at(2026, time.December, 7, 10, 1)}}
}

// groupProposal proposes the first places of the release, each scored for both
// travelers, with its day frame out of order.
func groupProposal(kind planning.AgentProposalKind, places int, reasons ...planning.AgentProposalReason) planning.AgentCheckedProposal {
	checked := planning.AgentCheckedProposal{Kind: kind, Reasons: reasons}
	for i := 1; i <= places; i++ {
		checked.Candidates = append(checked.Candidates, planning.AgentProposalCandidate{
			Place: fmt.Sprintf("p%03d", i), Scores: []planning.AgentProposalScore{
				{Member: "traveler-1", Score: 8, Rationale: "Fits the first traveler."},
				{Member: "traveler-2", Score: 6.5, Rationale: "Fits the second traveler."},
			},
		})
	}
	checked.DayFrame = []planning.AgentDayFrameEntry{
		{Date: "2026-12-12", Period: "evening", PlaceIDs: []string{"p002"}},
		{Date: "2026-12-12", Period: "morning", PlaceIDs: []string{"p001"}},
	}
	return checked
}

func (p proposalRead) get(t *testing.T, path, account string) *httptest.ResponseRecorder {
	t.Helper()
	return p.send(t, http.MethodGet, "/planning-sessions/"+readOne+"/agent-runs/"+path, account)
}

// proposal reads the proposal and checks it against the contract.
func (p proposalRead) proposal(t *testing.T, status string) map[string]any {
	t.Helper()
	response := p.get(t, p.runID+"/proposal", linhID)
	p.documentedAs(t, proposalItem, "get", status, response)
	return decode(t, response)
}

// snapshot reads the run and returns whether it offers a proposal, whether any
// selection action is open and its outcome code.
func (p proposalRead) snapshot(t *testing.T) (available, actions bool, outcome string) {
	t.Helper()
	response := p.get(t, p.runID, linhID)
	p.documentedAs(t, runItem, "get", "200", response)
	body := decode(t, response)
	open := body["actions"].(map[string]any)
	if failure, ok := body["outcome"].(map[string]any); ok {
		outcome = failure["code"].(string)
	}
	return body["proposalAvailable"] == true, open["editSelection"] == true || open["confirmSelection"] == true, outcome
}

func candidatesOf(body map[string]any) []map[string]any {
	var out []map[string]any
	for _, candidate := range body["candidates"].([]any) {
		out = append(out, candidate.(map[string]any))
	}
	return out
}

func placeOf(candidate map[string]any) map[string]any { return candidate["place"].(map[string]any) }

// kept is everything a read must leave as it was.
func (p proposalRead) kept(t *testing.T) (value string) {
	t.Helper()
	err := p.conn.QueryRow(p.ctx, `SELECT jsonb_build_object('run', to_jsonb(r),
		'selections', (SELECT jsonb_agg(to_jsonb(c)) FROM agent_candidate_selections c WHERE c.run_id = r.id),
		'events', (SELECT count(*) FROM agent_run_events e WHERE e.run_id = r.id))::text
		FROM agent_runs r WHERE r.id = $1`, p.runID).Scan(&value)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// FEAT-006-T04.5-AC-01 and AC-04: the creator reads ten candidates with facts
// of the pinned release and a score for each participant, and reading changes
// nothing.
func TestAgentProposalHTTPReadsACompleteProposal(t *testing.T) {
	p := newProposalRead(t)
	commitProposal(t, p.store, p.work, groupProposal(planning.AgentProposalComplete, 10))
	names := map[string]string{}
	for _, place := range loadBase(t).Places {
		names[place.ID] = place.NameVI
	}
	before := p.kept(t)

	body := p.proposal(t, "200")
	// The request asks for English; the run was admitted in Vietnamese.
	if body["runId"] != p.runID || body["inputRevision"] != float64(1) || body["language"] != "vi" ||
		body["kind"] != "complete" || body["release"].(map[string]any)["version"] != "hcm-r1" {
		t.Fatalf("proposal = %v", body)
	}
	wantSelection := map[string]any{"selectionRevision": float64(1), "pinnedPlaceIds": []any{},
		"removedPlaceIds": []any{}, "confirmed": false}
	if !reflect.DeepEqual(body["selection"], wantSelection) {
		t.Errorf("selection = %v", body["selection"])
	}
	candidates := candidatesOf(body)
	if len(candidates) != 10 {
		t.Fatalf("candidates = %d", len(candidates))
	}
	for i, candidate := range candidates {
		id := fmt.Sprintf("p%03d", i+1)
		place := placeOf(candidate)
		if place["placeId"] != id || place["nameVi"] != names[id] || place["available"] != true {
			t.Errorf("candidate %d = %v", i, place)
		}
		var scored []string
		for _, score := range candidate["scores"].([]any) {
			entry := score.(map[string]any)
			scored = append(scored, fmt.Sprint(entry["participantId"], " ", entry["score"], " ", entry["rationale"]))
		}
		want := []string{linhID + " 8 Fits the first traveler.", minhID + " 6.5 Fits the second traveler."}
		if !slices.Equal(scored, want) {
			t.Errorf("scores of %s = %v", id, scored)
		}
	}
	frame, _ := json.Marshal(body["dayFrame"])
	wantFrame := `[{"date":"2026-12-12","period":"morning","placeIds":["p001"]},` +
		`{"date":"2026-12-12","period":"evening","placeIds":["p002"]}]`
	if string(frame) != wantFrame {
		t.Errorf("day frame = %s", frame)
	}
	if again := p.proposal(t, "200"); !reflect.DeepEqual(again, body) {
		t.Errorf("a second read differs: %v", again)
	}
	if got := p.kept(t); got != before {
		t.Errorf("reading changed the run:\n%s\nwas\n%s", got, before)
	}
	if available, actions, _ := p.snapshot(t); !available || !actions {
		t.Errorf("snapshot offers proposal %t, actions %t", available, actions)
	}

	// A later release renames the first place: the run keeps its own facts.
	later := release1()
	later.version = "hcm-r2"
	later.edit = func(r *dataimport.Checked) {
		index := slices.IndexFunc(r.Places, func(place dataimport.Place) bool { return place.ID == "p001" })
		r.Places[index].NameVI = "Tên mới"
	}
	p.publishRelease(later)
	p.exec(`UPDATE checked_releases SET is_active = false`)
	p.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r2'`)
	current := p.proposal(t, "200")
	first := placeOf(candidatesOf(current)[0])
	if first["nameVi"] != names["p001"] || first["available"] != true ||
		current["release"].(map[string]any)["version"] != "hcm-r1" {
		t.Errorf("after a later release, first place = %v of %v", first, current["release"])
	}
	// With no active release, nothing is currently available.
	p.exec(`UPDATE checked_releases SET is_active = false`)
	for _, candidate := range candidatesOf(p.proposal(t, "200")) {
		if place := placeOf(candidate); place["available"] != false || place["nameVi"] != names[place["placeId"].(string)] {
			t.Errorf("without an active release, place = %v", place)
		}
	}
}

// FEAT-006-T04.5-AC-02 and AC-03: a shortfall and a scoring defect are read as
// partial, offer no selection and no confirmation.
func TestAgentProposalHTTPReadsAnUnconfirmableProposal(t *testing.T) {
	missing := groupProposal(planning.AgentProposalInvalid, 10, planning.AgentProposalMissingScore)
	missing.Candidates[0].Scores = missing.Candidates[0].Scores[:1]
	for name, tc := range map[string]struct {
		checked    planning.AgentCheckedProposal
		candidates int
		outcome    string
	}{
		"shortfall": {groupProposal(planning.AgentProposalPartial, 7, planning.AgentProposalInsufficientCandidates),
			7, "candidateShortfall"},
		"scoring defect": {missing, 10, "invalidModelOutput"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProposalRead(t)
			commitProposal(t, p.store, p.work, tc.checked)
			before := p.kept(t)
			body := p.proposal(t, "200")
			if body["kind"] != "partial" || body["selection"] != nil || len(candidatesOf(body)) != tc.candidates {
				t.Fatalf("proposal = %v", body)
			}
			if got := len(candidatesOf(body)[0]["scores"].([]any)); got != len(tc.checked.Candidates[0].Scores) {
				t.Errorf("first candidate has %d scores", got)
			}
			if available, actions, outcome := p.snapshot(t); !available || actions || outcome != tc.outcome {
				t.Errorf("snapshot offers proposal %t, actions %t, outcome %q", available, actions, outcome)
			}
			if got := p.kept(t); got != before {
				t.Errorf("reading changed the run:\n%s\nwas\n%s", got, before)
			}
		})
	}
}

// FEAT-006-T04.5-AC-04: a run without a proposal has none to read, and only its
// creator reaches it.
func TestAgentProposalHTTPRefusesWithoutAProposalOrAccess(t *testing.T) {
	p := newProposalRead(t)
	unavailable := func(when string) {
		t.Helper()
		body := p.proposal(t, "409")
		if body["type"] != "urn:tripmind:problem:agent-proposal-unavailable" || body["candidates"] != nil {
			t.Errorf("%s: %v", when, body)
		}
		if available, _, _ := p.snapshot(t); available {
			t.Errorf("%s: the snapshot offers a proposal", when)
		}
	}
	unavailable("queued")
	// The model's answer broke its schema, so no proposal is kept.
	runner := proposalRunner(p.work, func(context.Context, planning.AgentStage) (planning.AgentStageOutput, error) {
		unavailable("processing")
		return planning.AgentStageOutput{Progress: planning.AgentProgress{Milestone: "finished", State: "failed",
			Outcome: "invalidModelOutput"}}, nil
	})
	if found, err := runner.RunOne(p.ctx, 1, time.Minute); !found || err != nil {
		t.Fatalf("proposal stage = %t, %v", found, err)
	}
	unavailable("unusable output")

	refused := func(status, problem, path, account string) {
		t.Helper()
		response := p.get(t, path, account)
		p.documentedAs(t, proposalItem, "get", status, response)
		if got := problemType(t, response); got != problem {
			t.Errorf("%s as %q: %s", path, account, got)
		}
	}
	refused("401", "invalid-access-token", p.runID+"/proposal", "")
	refused("403", "access-denied", p.runID+"/proposal", adminID)
	refused("404", "planning-session-not-found", p.runID+"/proposal", minhID)
	refused("404", "agent-run-not-found", unknownID+"/proposal", linhID)
	refused("404", "agent-run-not-found", "bad-id/proposal", linhID)
}
