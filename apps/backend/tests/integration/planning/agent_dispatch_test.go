//go:build integration

package planningintegration

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func dispatchFixture(t *testing.T) (*store, postgres.PlanningAgentWork, planning.AgentClaim, *time.Time) {
	t.Helper()
	s := newStore(t)
	seedAgentWork(t, s)
	now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: func() time.Time { return now }}
	claim, found, err := work.Claim(s.ctx, 1, time.Minute)
	if err != nil || !found || claim.RunID != workOne {
		t.Fatalf("initial claim = %+v, %t, %v", claim, found, err)
	}
	return s, work, claim, &now
}

func requireDispatchCounters(t *testing.T, s *store, run string, calls, rounds, milliseconds int) {
	t.Helper()
	var actual [3]int
	err := s.conn.QueryRow(s.ctx, `SELECT tool_attempt_count, repair_rounds_used, processing_ms
		FROM agent_runs WHERE id = $1`, run).Scan(&actual[0], &actual[1], &actual[2])
	if want := [3]int{calls, rounds, milliseconds}; err != nil || actual != want {
		t.Fatalf("run counters = %v, %v, want %v", actual, err, want)
	}
}

func requireDispatchEvents(t *testing.T, s *store, reservation planning.AgentDispatchReservation, want ...string) {
	t.Helper()
	rows, err := s.conn.Query(s.ctx, `SELECT outcome FROM agent_run_events
		WHERE run_id = $1 AND event_no >= $2 AND event_no < $2 + $3 ORDER BY event_no`,
		reservation.RunID, reservation.FirstEventNo, len(want))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var outcome string
		if err := rows.Scan(&outcome); err != nil {
			t.Fatal(err)
		}
		got = append(got, outcome)
	}
	if err := rows.Err(); err != nil || !slices.Equal(got, want) {
		t.Fatalf("dispatch event outcomes = %v, %v, want %v", got, err, want)
	}
}

func TestAgentDispatchReservesBatchAndSettlesOnce(t *testing.T) {
	s, work, claim, now := dispatchFixture(t)
	*now = now.Add(2 * time.Second)
	request := planning.AgentDispatchRequest{Operation: planning.AgentOptionalToolBatch, BatchSize: 2, Window: 10 * time.Second}
	reserved, err := work.ReserveDispatch(s.ctx, claim, request)
	if err != nil || reserved.RunID != claim.RunID || reserved.FirstEventNo <= 0 ||
		reserved.AttemptCount != 2 || !reserved.Deadline.Equal(now.Add(10*time.Second)) {
		t.Fatalf("reservation = %+v, %v", reserved, err)
	}
	requireDispatchCounters(t, s, claim.RunID, 6, 1, 22_000)
	requireDispatchEvents(t, s, reserved, "reserved", "reserved")
	if next, err := work.ReserveDispatch(s.ctx, claim, request); err == nil || next.FirstEventNo != 0 {
		t.Fatalf("second reservation during unresolved batch = %+v, %v", next, err)
	}
	if err := work.PublishProgress(s.ctx, claim, planning.AgentProgress{Milestone: "findingCandidates", State: "awaiting_confirmation"}); err == nil {
		t.Fatal("stage released its slot with unresolved work")
	}

	// The observed result arrived three seconds after dispatch. Two further
	// seconds pass before its settlement reaches the store.
	settled := planning.AgentDispatchSettlement{
		CompletedAt: now.Add(3 * time.Second),
		Outcomes:    []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded, planning.AgentAttemptRejected},
		Evidence:    []planning.AgentAttemptEvidence{{Tool: "search_places", Origin: "model"}, {Tool: "private@example.test", Origin: "model"}},
	}
	*now = now.Add(5 * time.Second)
	settlements := make(chan error, 2)
	for range 2 {
		go func() { settlements <- work.SettleDispatch(s.ctx, claim, reserved, settled) }()
	}
	for range 2 {
		if err := <-settlements; err != nil {
			t.Fatalf("settle or replay: %v", err)
		}
	}
	// Replaying an acknowledgement cannot refund a second time. A changed
	// result for the same event identity is rejected.
	changed := settled
	changed.Outcomes = []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded, planning.AgentAttemptSucceeded}
	if err := work.SettleDispatch(s.ctx, claim, reserved, changed); err == nil {
		t.Fatal("conflicting settlement was accepted")
	}
	requireDispatchCounters(t, s, claim.RunID, 6, 1, 15_000)
	requireDispatchEvents(t, s, reserved, "succeeded", "rejected")
	var safe bool
	err = s.conn.QueryRow(s.ctx, `SELECT count(*) = 2 AND
		count(*) FILTER (WHERE details->>'tool' = 'search_places') = 1 AND
		count(*) FILTER (WHERE details::text LIKE '%private@example.test%') = 0
		FROM agent_run_events WHERE run_id = $1 AND event_no BETWEEN $2 AND $2 + 1`,
		claim.RunID, reserved.FirstEventNo).Scan(&safe)
	if err != nil || !safe {
		t.Fatalf("durable attempt metadata was not sanitized: %t, %v", safe, err)
	}

	*now = now.Add(time.Second)
	next, err := work.ReserveDispatch(s.ctx, claim, planning.AgentDispatchRequest{Operation: planning.AgentModelAttempt, Window: time.Second})
	if err != nil || next.FirstEventNo != reserved.FirstEventNo+2 {
		t.Fatalf("next reservation = %+v, %v", next, err)
	}
	requireDispatchCounters(t, s, claim.RunID, 6, 1, 19_000)
	requireDispatchEvents(t, s, next, "reserved")
}

func TestAgentDispatchRejectsBatchAndRollsBackFailedEventWrite(t *testing.T) {
	s, work, claim, _ := dispatchFixture(t)
	s.exec("UPDATE agent_runs SET tool_attempt_count = 9 WHERE id = $1", claim.RunID)
	before := s.count("agent_run_events")
	request := planning.AgentDispatchRequest{Operation: planning.AgentOptionalToolBatch, BatchSize: 2, Window: time.Second}
	if got, err := work.ReserveDispatch(s.ctx, claim, request); !errors.Is(err, planning.AgentToolLimitReached) || got.FirstEventNo != 0 {
		t.Fatalf("denied batch = %+v, %v", got, err)
	}
	s.exec(`ALTER TABLE agent_run_events ADD CHECK (event_type <> 'tool_attempt')`)
	request.BatchSize = 1
	if got, err := work.ReserveDispatch(s.ctx, claim, request); err == nil || got.FirstEventNo != 0 {
		t.Fatalf("batch with failed event insert = %+v, %v", got, err)
	}
	requireDispatchCounters(t, s, claim.RunID, 9, 1, 10_000)
	if s.count("agent_run_events") != before {
		t.Fatal("denied dispatch changed event history")
	}
}

func TestAgentDispatchInterruptedReservationStaysCharged(t *testing.T) {
	s, work, claim, now := dispatchFixture(t)
	s.exec("UPDATE agent_runs SET tool_attempt_count = 8 WHERE id = $1", claim.RunID)
	request := planning.AgentDispatchRequest{Operation: planning.AgentOptionalToolBatch, BatchSize: 1, Window: 15 * time.Second}
	reserved, err := work.ReserveDispatch(s.ctx, claim, request)
	if err != nil {
		t.Fatal(err)
	}
	requireDispatchCounters(t, s, claim.RunID, 9, 1, 25_000)
	done := planning.AgentDispatchSettlement{CompletedAt: now.Add(time.Second), Outcomes: []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded}}
	*now = claim.ExpiresAt
	if err := work.SettleDispatch(s.ctx, claim, reserved, done); !errors.Is(err, planning.ErrAgentClaimStale) {
		t.Fatalf("expired owner settled work: %v", err)
	}
	recovered, ok, err := work.Claim(s.ctx, 1, time.Minute)
	if err != nil || !ok || recovered.RunID != claim.RunID || recovered.Token == claim.Token {
		t.Fatalf("recovered claim = %+v, %t, %v", recovered, ok, err)
	}
	// The queued claim waited in the queue; the takeover of its lease did not.
	if !claim.Queued || recovered.Queued || recovered.QueueWait != 0 {
		t.Errorf("queued = %t, recovered queued = %t with wait %v; want true, false and 0", claim.Queued, recovered.Queued, recovered.QueueWait)
	}
	requireDispatchEvents(t, s, reserved, "interrupted")
	requireDispatchCounters(t, s, claim.RunID, 9, 1, 25_000)
	if err := work.SettleDispatch(s.ctx, recovered, reserved, done); err == nil {
		t.Fatal("replacement owner settled prior interrupted work")
	}
	var checkpoint string
	if err := s.conn.QueryRow(s.ctx, "SELECT checkpoint::text FROM agent_runs WHERE id = $1", claim.RunID).Scan(&checkpoint); err != nil ||
		checkpoint != `{"v": 1}` {
		t.Fatalf("recovered checkpoint = %q, %v", checkpoint, err)
	}
	request.Window = 5 * time.Second
	replacement, err := work.ReserveDispatch(s.ctx, recovered, request)
	if err != nil || replacement.FirstEventNo <= reserved.FirstEventNo {
		t.Fatalf("replacement reservation = %+v, %v", replacement, err)
	}
	requireDispatchCounters(t, s, claim.RunID, 10, 1, 30_000)
}

func TestAgentDispatchCancellationPreservesReservation(t *testing.T) {
	s, work, claim, now := dispatchFixture(t)
	request := planning.AgentDispatchRequest{Operation: planning.AgentModelAttempt, Window: 10 * time.Second}
	reserved, err := work.ReserveDispatch(s.ctx, claim, request)
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Second)
	sessions := postgres.PlanningSessions{Pool: s.pool, AgentModeEnabled: true}
	if _, err := sessions.CancelSession(s.ctx, claim.ActorID, claim.SessionID, *now); err != nil {
		t.Fatal(err)
	}
	settlement := planning.AgentDispatchSettlement{CompletedAt: *now, Outcomes: []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded}}
	if err := work.SettleDispatch(s.ctx, claim, reserved, settlement); !errors.Is(err, planning.ErrAgentClaimStale) {
		t.Fatalf("cancelled owner settled its attempt: %v", err)
	}
	requireDispatchCounters(t, s, claim.RunID, 4, 1, 20_000)
	requireDispatchEvents(t, s, reserved, "interrupted")
}

func TestAgentDispatchConfirmationWaitAndFinalChecks(t *testing.T) {
	s, work, claim, now := dispatchFixture(t)
	*now = now.Add(2 * time.Second)
	if err := work.PublishProgress(s.ctx, claim, planning.AgentProgress{Milestone: "findingCandidates", State: "awaiting_confirmation"}); err != nil {
		t.Fatal(err)
	}
	requireDispatchCounters(t, s, claim.RunID, 4, 1, 12_000)
	*now = now.Add(5 * time.Minute)
	busy, ok, err := work.Claim(s.ctx, 1, 2*time.Minute)
	if err != nil || !ok || busy.RunID != workTwo {
		t.Fatalf("competing claim = %+v, %t, %v", busy, ok, err)
	}
	// Confirmation belongs to the proposal ticket. Simulate its committed
	// generation handoff, then leave the run queued for one more minute.
	s.exec(`INSERT INTO agent_candidate_selections (run_id, selection_revision, proposal, pinned_place_ids,
		removed_place_ids, confirmed_at, confirmation_digest)
		VALUES ($1, 1, '{}', '{}', '{}', $2, sha256('confirmation'::bytea))`, claim.RunID, *now)
	s.exec(`UPDATE agent_runs SET stage = 'generation', state = 'queued', queued_at = $2,
		selection_revision = 1, tool_attempt_count = 10 WHERE id = $1`, claim.RunID, *now)
	*now = now.Add(time.Minute)
	if _, ok, err := work.Claim(s.ctx, 1, time.Minute); err != nil || ok {
		t.Fatalf("generation claimed with full capacity: %t, %v", ok, err)
	}
	if err := work.PublishProgress(s.ctx, busy, planning.AgentProgress{Milestone: "findingCandidates", State: "awaiting_confirmation"}); err != nil {
		t.Fatal(err)
	}
	claim, ok, err = work.Claim(s.ctx, 1, time.Minute)
	if err != nil || !ok || claim.Stage != "generation" {
		t.Fatalf("generation claim = %+v, %t, %v", claim, ok, err)
	}
	for _, operation := range []planning.AgentOperation{planning.AgentCostCheck, planning.AgentValidationCheck} {
		err := work.PublishProgress(s.ctx, claim, planning.AgentProgress{Milestone: "finished", State: "completed"})
		if !errors.Is(err, planning.ErrAgentChecksIncomplete) {
			t.Fatalf("completion before operation %d = %v", operation, err)
		}
		reserved, err := work.ReserveDispatch(s.ctx, claim, planning.AgentDispatchRequest{Operation: operation, Window: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		*now = now.Add(500 * time.Millisecond)
		if err := work.SettleDispatch(s.ctx, claim, reserved, planning.AgentDispatchSettlement{
			CompletedAt: *now, Outcomes: []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := work.PublishProgress(s.ctx, claim, planning.AgentProgress{Milestone: "finished", State: "completed"}); err != nil {
		t.Fatal(err)
	}
	requireDispatchCounters(t, s, claim.RunID, 12, 1, 13_000)
}

func TestAgentDispatchRejectsSuccessfulResultsPastTheDeadline(t *testing.T) {
	s, work, claim, now := dispatchFixture(t)
	reserved, err := work.ReserveDispatch(s.ctx, claim,
		planning.AgentDispatchRequest{Operation: planning.AgentModelAttempt, Window: 500 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(800 * time.Millisecond)
	settlement := planning.AgentDispatchSettlement{CompletedAt: *now, Outcomes: []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded}}
	if err := work.SettleDispatch(s.ctx, claim, reserved, settlement); err == nil {
		t.Fatal("late success settled")
	}
	requireDispatchEvents(t, s, reserved, "reserved")
	settlement.Outcomes[0] = planning.AgentAttemptFailed
	if err := work.SettleDispatch(s.ctx, claim, reserved, settlement); err != nil {
		t.Fatal(err)
	}
	requireDispatchEvents(t, s, reserved, "failed")
	requireDispatchCounters(t, s, claim.RunID, 4, 1, 10_800)
}

func TestAgentDispatchUsesCurrentLeaseAndProcessingDeadline(t *testing.T) {
	s, work, claim, now := dispatchFixture(t)
	*now = claim.ExpiresAt.Add(-500 * time.Millisecond)
	s.exec(`UPDATE agent_runs SET processing_ms = 89500, processing_accounted_at = $2 WHERE id = $1`, claim.RunID, *now)
	// The stored expiry is authoritative even if the caller has a different copy.
	claim.ExpiresAt = now.Add(time.Hour)
	reserved, err := work.ReserveDispatch(s.ctx, claim,
		planning.AgentDispatchRequest{Operation: planning.AgentModelAttempt, Window: time.Hour})
	if err != nil || !reserved.Deadline.Equal(now.Add(500*time.Millisecond)) {
		t.Fatalf("reservation at remaining lease and budget = %+v, %v", reserved, err)
	}
	requireDispatchCounters(t, s, claim.RunID, 4, 1, 90_000)
}

func TestAgentDispatchChargesRepairOnlyOnce(t *testing.T) {
	s, work, claim, now := dispatchFixture(t)
	request := planning.AgentDispatchRequest{Operation: planning.AgentRepairRound, Window: time.Second}
	reserved, err := work.ReserveDispatch(s.ctx, claim, request)
	if err != nil {
		t.Fatal(err)
	}
	requireDispatchCounters(t, s, claim.RunID, 4, 2, 11_000)
	*now = now.Add(100 * time.Millisecond)
	settlement := planning.AgentDispatchSettlement{CompletedAt: *now, Outcomes: []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded}}
	if err := work.SettleDispatch(s.ctx, claim, reserved, settlement); err != nil {
		t.Fatal(err)
	}
	requireDispatchCounters(t, s, claim.RunID, 4, 2, 10_100)
	if _, err := work.ReserveDispatch(s.ctx, claim, request); !errors.Is(err, planning.AgentRepairLimitReached) {
		t.Fatalf("third repair reservation = %v", err)
	}
}

func TestAgentDispatchUpgradesExistingClaimForRecovery(t *testing.T) {
	s := newStoreAt(t, 14)
	seedAgentWork(t, s)
	startedAt := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	now := startedAt.Add(time.Minute)
	s.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(),
		first_processing_at = $2, claim_expires_at = $3 WHERE id = $1`, workOne, startedAt, now)
	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}
	requireDispatchCounters(t, s, workOne, 4, 1, 10_000)
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: func() time.Time { return now }}
	claim, found, err := work.Claim(s.ctx, 1, time.Minute)
	if err != nil || !found || claim.RunID != workOne {
		t.Fatalf("claim after upgrade = %+v, %t, %v", claim, found, err)
	}
	var first, accounted time.Time
	if err := s.conn.QueryRow(s.ctx, `SELECT first_processing_at, processing_accounted_at
		FROM agent_runs WHERE id = $1`, workOne).Scan(&first, &accounted); err != nil ||
		!first.Equal(startedAt) || !accounted.Equal(now) {
		t.Fatalf("timing after upgrade and reclaim = %v, %v, %v", first, accounted, err)
	}
}

// FEAT-011-T02.1-AC-02: validation settlement persists sanitized violations in agent_run_events.details.
func TestAgentValidationDispatchPersistsSanitizedViolations(t *testing.T) {
	s, work, claim, now := dispatchFixture(t)
	reserved, err := work.ReserveDispatch(s.ctx, claim, planning.AgentDispatchRequest{
		Operation: planning.AgentValidationCheck, Window: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(200 * time.Millisecond)
	settled := planning.AgentDispatchSettlement{
		CompletedAt: *now,
		Outcomes:    []planning.AgentAttemptOutcome{planning.AgentAttemptSucceeded},
		Evidence: []planning.AgentAttemptEvidence{{
			Tool:   "validate_plan",
			Origin: "backend",
			Violations: []planning.AgentEvidenceViolation{
				{Code: "outdoorRain", Date: "2027-01-01", PlaceID: "p015", StopID: "not-a-uuid"},
				{Code: "bad@example.test", Date: "invalid", PlaceID: "p016"},
			},
		}},
	}
	if err := work.SettleDispatch(s.ctx, claim, reserved, settled); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = s.conn.QueryRow(s.ctx, `SELECT
		event_type = 'validation' AND
		outcome = 'succeeded' AND
		details->>'tool' = 'validate_plan' AND
		jsonb_array_length(details->'violations') = 1 AND
		details->'violations'->0->>'code' = 'outdoorRain' AND
		details->'violations'->0->>'date' = '2027-01-01' AND
		details->'violations'->0->>'placeId' = 'p015' AND
		NOT (details->'violations'->0 ? 'stopId') AND
		details::text NOT LIKE '%bad@example.test%'
		FROM agent_run_events WHERE run_id = $1 AND event_no = $2`,
		claim.RunID, reserved.FirstEventNo).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("persisted validation violations check = %t, %v", ok, err)
	}
}
