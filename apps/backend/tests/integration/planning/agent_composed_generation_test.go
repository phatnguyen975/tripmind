//go:build integration

package planningintegration

import (
	"encoding/json"
	"errors"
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

// noForecast keeps the composed server's forecast client off the network; every
// other request goes on.
type noForecast struct{ next http.RoundTripper }

func (f noForecast) RoundTrip(request *http.Request) (*http.Response, error) {
	if strings.HasSuffix(request.URL.Host, "open-meteo.com") {
		return nil, errors.New("no forecast in this test")
	}
	return f.next.RoundTrip(request)
}

func withoutForecast(t *testing.T) {
	t.Helper()
	next := http.DefaultTransport
	http.DefaultTransport = noForecast{next}
	t.Cleanup(func() { http.DefaultTransport = next })
}

func answer(t *testing.T, value any) string {
	t.Helper()
	content, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return completion("stop", map[string]any{"role": "assistant", "content": string(content)})
}

// scheduleOfPin is a generation answer visiting the pinned place once.
func scheduleOfPin(t *testing.T, date, start, end string) string {
	t.Helper()
	return answer(t, map[string]any{"stops": []any{map[string]any{"date": date, "place": "p001", "start": start, "end": end,
		"items": []any{map[string]any{"item": "p001-m1", "qty": 1, "for": []string{"traveler-1"}}}}}})
}

func (p proposalRead) charges(t *testing.T) (attempts, repairs, processing int) {
	t.Helper()
	if err := p.conn.QueryRow(p.ctx, `SELECT tool_attempt_count, repair_rounds_used, processing_ms
		FROM agent_runs WHERE id = $1`, p.runID).Scan(&attempts, &repairs, &processing); err != nil {
		t.Fatal(err)
	}
	return attempts, repairs, processing
}

func (p proposalRead) draft(t *testing.T) (draft planning.DraftDocument) {
	t.Helper()
	var raw []byte
	if err := p.conn.QueryRow(p.ctx, `SELECT draft FROM planning_sessions WHERE id = $1`, readOne).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &draft); err != nil {
		t.Fatal(err)
	}
	return draft
}

func (p proposalRead) completes(t *testing.T) {
	t.Helper()
	if state, outcome := awaitOutcome(t, p.store, p.runID); state != "completed" {
		t.Fatalf("run = %s/%s, want completed", state, outcome)
	}
}

// FEAT-006-T06.8-AC-01, AC-02 and AC-05: the composed server proposes and
// generates on one run across restarts, under one allowance.
func TestAgentComposedServerGeneratesAConfirmedRun(t *testing.T) {
	withoutForecast(t)
	s := newConfiguredServer(t, serverConfig{published: true, now: time.Now, agentMode: true})
	priced := release1()
	priced.version = "hcm-r2"
	for i := 1; i <= 10; i++ {
		priced.effects[fmt.Sprintf("p%03d-m1", i)] = "covers_visit"
	}
	s.publishRelease(priced)
	s.exec(`UPDATE checked_releases SET is_active = false`)
	s.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r2'`)
	date := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft, request: `{"v":1,"days":[{"date":"` + date +
		`","opensAtMinute":480,"closesAtMinute":1260}],"startingPlaceId":"p017","individualBudgetVnd":1000000,` +
		`"participantIds":["` + linhID + `"]}`})

	var candidates []map[string]any
	for i := 1; i <= 10; i++ {
		candidates = append(candidates, map[string]any{"place": fmt.Sprintf("p%03d", i), "scores": []any{
			map[string]any{"member": "traveler-1", "score": 8, "rationale": "Fits the trip."}}})
	}
	provider := newFakeModel(t,
		answer(t, map[string]any{"candidates": candidates, "dayFrame": []any{
			map[string]any{"date": date, "period": "morning", "placeIds": []string{"p001"}}}}),
		scheduleOfPin(t, date, "09:00", "10:30"),
		completion("stop", map[string]any{"role": "assistant", "content": "not a schedule"}),
		scheduleOfPin(t, date, "10:00", "11:00"))
	model := modelSettings(provider.url, "fake-model")
	p := proposalRead{startServer: s}

	// Each subtest is one server process: it closes with the subtest.
	t.Run("proposal", func(t *testing.T) {
		handler := composeAgentServer(t, s.store, model)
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
	// The proposal used four attempts and ten seconds, and the creator then
	// waited five minutes.
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, []string{"p002"}))
	p.exec(`UPDATE agent_runs SET tool_attempt_count = 4, processing_ms = 10000 WHERE id = $1`, p.runID)
	p.exec(`UPDATE agent_run_events SET recorded_at = now() - interval '5 minutes'
		WHERE run_id = $1 AND details->>'state' = 'awaiting_confirmation'`, p.runID)

	t.Run("generation after a restart", func(t *testing.T) {
		composeAgentServer(t, s.store, model)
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
		p.completes(t)

		_, bodies := provider.received()
		if len(bodies) != 2 || !strings.Contains(bodies[1], `pinnedPlaces\":[\"p001`) ||
			!strings.Contains(bodies[1], `removedPlaces\":[\"p002`) || strings.Count(bodies[1], "p002") != 1 {
			t.Errorf("model requests = %d, generation request = %s", len(bodies), bodies[len(bodies)-1])
		}
		draft := p.draft(t)
		if draft.Provenance == nil || draft.Provenance.RunID != p.runID || draft.Provenance.SelectionRevision != 2 ||
			len(draft.Itinerary) != 1 || len(draft.Itinerary[0].Stops) != 1 || draft.Itinerary[0].Stops[0].PlaceID != "p001" {
			t.Errorf("draft = %+v", draft)
		}
		// The two evidence reads and the two checks are added, and the wait is not charged.
		if attempts, repairs, processing := p.charges(t); attempts != 8 || repairs != 0 || processing < 10000 || processing >= 90000 {
			t.Errorf("charges = %d attempts, %d repairs, %d ms", attempts, repairs, processing)
		}
	})
	if t.Failed() {
		return
	}

	_, _, spent := p.charges(t)
	applied := p.workspace(t)
	p.replace(t, "200", selectionJSON(2, []string{"p001"}, []string{"p002", "p004"}))
	if response := p.postConfirmation(t, linhID, p.runID, revisionJSON(3)); response.Code != http.StatusAccepted {
		t.Fatalf("confirmation = %d: %s", response.Code, response.Body)
	}
	var state string
	var runs int
	if err := s.conn.QueryRow(s.ctx, `SELECT state, (SELECT count(*) FROM agent_runs) FROM agent_runs WHERE id = $1`,
		p.runID).Scan(&state, &runs); err != nil {
		t.Fatal(err)
	}
	if attempts, _, processing := p.charges(t); state != "queued" || runs != 1 || attempts != 8 || processing != spent {
		t.Errorf("reselected run = %s of %d runs, %d attempts, %d ms", state, runs, attempts, processing)
	}
	if got := p.workspace(t); got != applied {
		t.Errorf("the draft changed while generation is pending:\n%s\nwas\n%s", got, applied)
	}

	t.Run("resumed generation", func(t *testing.T) {
		composeAgentServer(t, s.store, model)
		p.completes(t)
		// The first answer is unusable, so one repair round is reserved. The
		// evidence read again and the checks of the repaired schedule take the
		// rest of the same allowance.
		draft := p.draft(t)
		if draft.Provenance == nil || draft.Provenance.SelectionRevision != 3 || len(draft.Itinerary) != 1 ||
			draft.Itinerary[0].Stops[0].StartMinute != 600 {
			t.Errorf("draft = %+v", draft)
		}
		if attempts, repairs, processing := p.charges(t); attempts != 12 || repairs != 1 || processing <= spent || processing >= 90000 {
			t.Errorf("charges = %d attempts, %d repairs, %d ms", attempts, repairs, processing)
		}
	})
}

// FEAT-006-T06.8-AC-03: a generation dispatch with an unknown outcome stays
// charged, the expired claim writes nothing, and the recovered claim completes
// with the result checked before the restart.
func TestAgentInterruptedGenerationStaysChargedAndFenced(t *testing.T) {
	p, _ := newGenerationRun(t)
	claim, data := claimedRun(t, p)
	saveChecked(t, p, claim, &data, "valid")
	window := planning.AgentDispatchRequest{Operation: planning.AgentModelAttempt, Window: 20 * time.Second}
	reserved, err := p.work.ReserveDispatch(p.ctx, claim, window)
	if err != nil {
		t.Fatal(err)
	}
	_, _, charged := p.charges(t)

	later := postgres.PlanningAgentWork{Pool: p.pool, Now: func() time.Time { return claim.ExpiresAt.Add(time.Second) }}
	recovered, ok, err := later.Claim(p.ctx, 1, time.Minute)
	if err != nil || !ok || recovered.RunID != p.runID || recovered.Token == claim.Token || recovered.Stage != "generation" {
		t.Fatalf("recovered claim = %+v, %t, %v", recovered, ok, err)
	}
	run, workspace := p.kept(t), p.workspace(t)
	completed := planning.AgentProgress{State: "completed", Milestone: "finished"}
	if _, err := later.CommitAgentStage(p.ctx, claim, &data, completed); !errors.Is(err, planning.ErrAgentClaimStale) {
		t.Errorf("commit of the expired claim = %v", err)
	}
	if err := later.SettleDispatch(p.ctx, claim, reserved, planning.AgentDispatchSettlement{
		CompletedAt: later.Now(), Outcomes: []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded},
	}); !errors.Is(err, planning.ErrAgentClaimStale) {
		t.Errorf("settlement of the expired claim = %v", err)
	}
	if p.kept(t) != run || p.workspace(t) != workspace {
		t.Error("the expired claim changed the run or the draft")
	}
	if _, _, processing := p.charges(t); processing != charged {
		t.Errorf("charged %d ms, was %d before recovery", processing, charged)
	}
	// A new attempt is cut to what is left of the allowance.
	p.exec(`UPDATE agent_runs SET processing_ms = 80000 WHERE id = $1`, p.runID)
	again, err := later.ReserveDispatch(p.ctx, recovered, window)
	if _, _, processing := p.charges(t); err != nil || processing > 90000 {
		t.Fatalf("new attempt = %d ms charged, %v", processing, err)
	}
	if err := later.SettleDispatch(p.ctx, recovered, again, planning.AgentDispatchSettlement{
		CompletedAt: later.Now(), Outcomes: []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := later.CommitAgentStage(p.ctx, recovered, &data, completed); err != nil {
		t.Fatalf("completion with the checks made before the restart: %v", err)
	}
	if draft := p.draft(t); draft.Provenance == nil || draft.Provenance.RunID != p.runID {
		t.Errorf("draft = %+v", draft)
	}
}

// FEAT-006-T06.8-AC-04: a change of trip dates stops queued generation, the
// draft stays and is evaluated against the new dates, and the run is done.
func TestAgentDateChangeStopsQueuedGeneration(t *testing.T) {
	p, _ := newGenerationRun(t)
	before := p.draft(t)
	patched := p.patch(t, linhID, readOne, change(1, `"days":[{"date":"2026-12-19","opensAtMinute":480,"closesAtMinute":1260}]`))
	if patched.Code != http.StatusOK {
		t.Fatalf("change = %d: %s", patched.Code, patched.Body)
	}
	body := decode(t, patched)
	if body["evaluation"].(map[string]any)["inputRevision"] != float64(2) || !reflect.DeepEqual(p.draft(t), before) {
		t.Errorf("evaluation after the change = %v, draft %+v", body["evaluation"], p.draft(t))
	}
	var state, outcome string
	if err := p.conn.QueryRow(p.ctx, `SELECT state, COALESCE(outcome_code, '') FROM agent_runs WHERE id = $1`,
		p.runID).Scan(&state, &outcome); err != nil || state != "cancelled" || outcome != "inputsChanged" {
		t.Errorf("run = %s/%s, %v", state, outcome, err)
	}
	if claim, ok, err := p.work.Claim(p.ctx, 1, time.Minute); err != nil || ok {
		t.Errorf("claim = %+v, %t, %v, want no work", claim, ok, err)
	}
	p.refused(t, "409", "agent-input-revision-stale", selectionJSON(1, []string{"p001"}, nil))
}
