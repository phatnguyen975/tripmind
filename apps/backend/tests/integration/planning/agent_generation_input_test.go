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
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// generationStage claims the next generation stage, records what it was given
// and ends it. It returns every claim's input and the reported confirmation wait.
func generationStage(t *testing.T, s *store, work postgres.PlanningAgentWork, during func()) (stages []planning.AgentStage, waits []time.Duration) {
	t.Helper()
	runner := proposalRunner(work, func(_ context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
		stages = append(stages, stage)
		if during != nil {
			during()
		}
		return planning.AgentStageOutput{Progress: planning.AgentProgress{Milestone: "finished", State: "failed",
			Outcome: "providerUnavailable"}}, nil
	})
	runner.Evidence = func(_ context.Context, event planning.AgentRunEvidence) {
		if event.Kind == "confirmation_wait" {
			waits = append(waits, event.Duration)
		}
	}
	for {
		found, err := runner.RunOne(s.ctx, 5, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			return stages, waits
		}
	}
}

// FEAT-006-T04.8-AC-01: a claimed generation stage receives the confirmed
// revision, which a later edit cannot reach.
func TestAgentGenerationReceivesTheConfirmedSelection(t *testing.T) {
	p := newSelection(t)
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, []string{"p002"}))
	p.confirm(t, "202", 2)

	stages, _ := generationStage(t, p.store, p.work, func() {
		p.refused(t, "409", "agent-selection-not-editable", selectionJSON(2, []string{"p003"}, nil))
	})
	if len(stages) != 1 || stages[0].Claim.Stage != "generation" {
		t.Fatalf("claimed stages = %+v", stages)
	}
	want := &planning.AgentConfirmedSelection{Revision: 2,
		CandidatePlaceIDs: []string{"p001", "p002", "p003", "p004", "p005", "p006", "p007", "p008", "p009", "p010"},
		PinnedPlaceIDs:    []string{"p001"}, RemovedPlaceIDs: []string{"p002"},
		AllowedPlaceIDs: []string{"p001", "p003", "p004", "p005", "p006", "p007", "p008", "p009", "p010"}}
	got := stages[0].Input.Selection
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stage selection = %+v", got)
	}
	// The creator reselects once the attempt has ended: the confirmed revision
	// that generation was given stays as it was.
	p.replace(t, "200", selectionJSON(2, []string{"p003"}, nil))
	if revisions := p.revisions(t); revisions != "1 {} {} f, 2 {p001} {p002} t, 3 {p003} {} f" {
		t.Errorf("revisions = %s", revisions)
	}
}

// FEAT-006-T04.8-AC-02: generation carries the proposal stage's charges, and
// the wait for confirmation is reported but not charged.
func TestAgentGenerationKeepsTheChargesAndReportsTheWait(t *testing.T) {
	p := newSelection(t)
	p.exec(`UPDATE agent_runs SET tool_attempt_count = 4, repair_rounds_used = 1, processing_ms = 12000 WHERE id = $1`, p.runID)
	p.exec(`UPDATE agent_run_events SET recorded_at = '2026-12-07T02:50:00Z'
		WHERE run_id = $1 AND details->>'state' = 'awaiting_confirmation'`, p.runID)
	// The server confirms at 03:00 UTC and the claim follows a minute later.
	p.confirm(t, "202", 1)

	stages, waits := generationStage(t, p.store, p.work, nil)
	want := planning.AgentUsage{ToolAttempts: 4, RepairRounds: 1, Processing: 12 * time.Second}
	if len(stages) != 1 || stages[0].Input.Usage != want || stages[0].Input.ConfirmationWait != 10*time.Minute {
		t.Fatalf("stages = %+v", stages)
	}
	if !slices.Equal(waits, []time.Duration{10 * time.Minute}) {
		t.Errorf("reported waits = %v", waits)
	}
	if got := p.scan(t, `SELECT concat_ws(' ', tool_attempt_count, repair_rounds_used, processing_ms)
		FROM agent_runs WHERE id = $1`); got != "4 1 12000" {
		t.Errorf("charges = %s", got)
	}
}

// FEAT-006-T04.8-AC-03: from the proposal of the composed server on a fake
// provider, through a pin, a removal and two racing confirmations, exactly one
// generation stage is claimed with that selection, and the draft stays.
func TestAgentProposalToGenerationClaim(t *testing.T) {
	s := newConfiguredServer(t, serverConfig{published: true, now: time.Now, agentMode: true})
	// The first release prices too few visits, so activate one that prices the
	// ten places the provider proposes.
	priced := release1()
	priced.version = "hcm-r2"
	for i := 1; i <= 10; i++ {
		priced.effects[fmt.Sprintf("p%03d-m1", i)] = "covers_visit"
	}
	s.publishRelease(priced)
	s.exec(`UPDATE checked_releases SET is_active = false`)
	s.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r2'`)
	// p009 is closed on Fridays, so a Friday trip date would drop it from the
	// proposal and make the candidate count depend on the day the test runs.
	trip := time.Now().AddDate(0, 0, 7)
	if trip.Weekday() == time.Friday {
		trip = trip.AddDate(0, 0, 1)
	}
	date := trip.Format(time.DateOnly)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft, request: `{"v":1,"days":[{"date":"` + date +
		`","opensAtMinute":480,"closesAtMinute":1260}],"startingPlaceId":"p017","individualBudgetVnd":1000000,` +
		`"participantIds":["` + linhID + `"]}`})

	var candidates []map[string]any
	for i := 1; i <= 10; i++ {
		candidates = append(candidates, map[string]any{"place": fmt.Sprintf("p%03d", i), "scores": []any{
			map[string]any{"member": "traveler-1", "score": 8, "rationale": "Fits the trip."}}})
	}
	answer, err := json.Marshal(map[string]any{"candidates": candidates, "dayFrame": []any{
		map[string]any{"date": date, "period": "morning", "placeIds": []string{"p001"}}}})
	if err != nil {
		t.Fatal(err)
	}
	provider := newFakeModel(t,
		completion("stop", map[string]any{"role": "assistant", "content": string(answer)}))

	p := proposalRead{startServer: s}
	// The composed server closes with the subtest, so no executor of its own
	// takes the generation work.
	t.Run("proposal", func(t *testing.T) {
		handler := composeAgentServer(t, s.store, modelSettings(provider.url, "fake-model"))
		token, err := s.tokens.Issue(linhID, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "/planning-sessions/"+readOne+"/agent-runs",
			strings.NewReader(`{"inputRevision":1}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Idempotency-Key", strings.Repeat("g", 16))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusAccepted {
			t.Fatalf("admission = %d: %s", response.Code, response.Body.String())
		}
		if err := s.conn.QueryRow(s.ctx, `SELECT id FROM agent_runs`).Scan(&p.runID); err != nil {
			t.Fatal(err)
		}
		if state, outcome := awaitOutcome(t, s.store, p.runID); state != "awaiting_confirmation" {
			t.Fatalf("run = %s/%s", state, outcome)
		}
	})
	if t.Failed() {
		return
	}
	workspace := p.workspace(t)
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, []string{"p002"}))
	// Both confirmations are under way before either can commit.
	gate, err := s.pool.Begin(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gate.Rollback(s.ctx) }()
	if _, err := gate.Exec(s.ctx, `SELECT 1 FROM planning_sessions WHERE id = $1 FOR UPDATE`, readOne); err != nil {
		t.Fatal(err)
	}
	answers := make(chan int, 2)
	for range 2 {
		go func() { answers <- p.postConfirmation(t, linhID, p.runID, revisionJSON(2)).Code }()
	}
	deadline := time.Now().Add(gateTimeout)
	for waiting := 0; waiting < 2; time.Sleep(5 * time.Millisecond) {
		if err := s.conn.QueryRow(s.ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) || len(answers) > 0 {
			t.Fatalf("%d confirmations wait, %d answered early", waiting, len(answers))
		}
	}
	if err := gate.Commit(s.ctx); err != nil {
		t.Fatal(err)
	}
	statuses := []int{<-answers, <-answers}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{http.StatusOK, http.StatusAccepted}) {
		t.Fatalf("confirmations = %v", statuses)
	}

	stages, _ := generationStage(t, s.store, postgres.PlanningAgentWork{Pool: s.pool, Now: time.Now}, nil)
	if len(stages) != 1 || stages[0].Claim.Stage != "generation" || stages[0].Claim.RunID != p.runID {
		t.Fatalf("claimed stages = %+v", stages)
	}
	selection := stages[0].Input.Selection
	if selection == nil || selection.Revision != 2 || len(selection.CandidatePlaceIDs) != 10 ||
		len(selection.AllowedPlaceIDs) != 9 || !slices.Equal(selection.PinnedPlaceIDs, []string{"p001"}) ||
		!slices.Equal(selection.RemovedPlaceIDs, []string{"p002"}) {
		t.Errorf("stage selection = %+v", selection)
	}
	if got := p.workspace(t); got != workspace {
		t.Errorf("the draft changed:\n%s\nwas\n%s", got, workspace)
	}
}
