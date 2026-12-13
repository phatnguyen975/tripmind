//go:build integration

package planningintegration

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const (
	workOne = "00000000-0000-0000-0000-0000000000b1"
	workTwo = "00000000-0000-0000-0000-0000000000b2"
)

type agentClaimTrace map[string]pgx.TraceQueryStartData

func (tr agentClaimTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	for _, name := range []string{"LockExpiredAgentWork", "LockQueuedAgentWork"} {
		if strings.HasPrefix(data.SQL, "-- name: "+name+" ") {
			tr[name] = data
		}
	}
	return ctx
}

func (agentClaimTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestAgentWorkClaimIndexPaths(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	s.exec(`INSERT INTO planning_sessions (id, creator_id, mode, state, input_revision, draft_revision,
		request, draft, created_at, updated_at)
		SELECT gen_random_uuid(), $1, 'agent', 'open', 1, 1, '{"v":1}', '{"v":1,"itinerary":[]}', now(), now()
		FROM generate_series(1, 2000)`, linhID)
	s.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision,
		input_snapshot, checked_release_id, model_profile_version, stage, state, stage_revision,
		progress_revision, queued_at, admitted_at, finished_at)
		SELECT gen_random_uuid(), s.id, s.creator_id, s.id::text, r.start_digest, s.input_revision,
		r.input_snapshot, r.checked_release_id, r.model_profile_version, r.stage, 'limited', r.stage_revision,
		r.progress_revision, r.queued_at, r.admitted_at, r.admitted_at
		FROM planning_sessions s CROSS JOIN agent_runs r WHERE s.current_run_id IS NULL AND r.id = $1`, workOne)
	s.exec(`UPDATE planning_sessions s SET current_run_id = r.id FROM agent_runs r
		WHERE r.session_id = s.id AND s.current_run_id IS NULL`)
	s.exec("ANALYZE planning_sessions, agent_runs")

	config := s.pool.Config()
	trace := make(agentClaimTrace)
	config.ConnConfig.Tracer = trace
	pool, err := pgxpool.NewWithConfig(s.ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	now := time.Date(2026, 12, 7, 4, 5, 0, 0, time.UTC)
	work := postgres.PlanningAgentWork{Pool: pool, Now: func() time.Time { return now }}
	if got, ok, err := work.Claim(s.ctx, 1, time.Minute); err != nil || !ok || got.RunID != workOne {
		t.Fatalf("first queued claim = %s, %t, %v, want %s", got.RunID, ok, err, workOne)
	}
	assertAgentClaimIndex(t, s, trace["LockQueuedAgentWork"], "agent_runs_queued_idx")

	s.exec(`UPDATE agent_runs SET state = 'processing', claim_token = gen_random_uuid(), claim_expires_at = $1
		WHERE id IN ($2, $3)`, now, workOne, workTwo)
	s.exec("ANALYZE agent_runs")
	if got, ok, err := work.Claim(s.ctx, 1, time.Minute); err != nil || !ok || got.RunID != workOne {
		t.Fatalf("first expired claim = %s, %t, %v, want %s", got.RunID, ok, err, workOne)
	}
	assertAgentClaimIndex(t, s, trace["LockExpiredAgentWork"], "agent_runs_expired_idx")
}

func assertAgentClaimIndex(t *testing.T, s *store, query pgx.TraceQueryStartData, index string) {
	t.Helper()
	if query.SQL == "" {
		t.Fatalf("claim query for %s was not executed", index)
	}
	rows, err := s.conn.Query(s.ctx, "EXPLAIN (COSTS OFF) "+query.SQL, query.Args...)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(plan, "\n")
	if !strings.Contains(joined, index) {
		t.Fatalf("expected claim plan to use %s:\n%s", index, joined)
	}
}

func seedAgentWork(t *testing.T, s *store) {
	t.Helper()
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	for _, item := range []struct{ session, run string }{{sessionOne, workOne}, {sessionTwo, workTwo}} {
		if err := s.session(item.session, "agent", "open", 1, 1); err != nil {
			t.Fatal(err)
		}
		s.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest,
			input_revision, input_snapshot, checked_release_id, model_profile_version,
			stage, state, stage_revision, progress_revision, queued_at, admitted_at,
			tool_attempt_count, repair_rounds_used, processing_ms, checkpoint)
			VALUES ($1, $2, $3, $1::uuid::text, sha256('work'::bytea), 1, '{}', $4,
			'work-profile-v1', 'proposal', 'queued', 1, 1, '2026-12-07T03:00:00Z',
			'2026-12-07T03:00:00Z', 4, 1, 10000, '{"v":1}')`,
			item.run, item.session, linhID, s.releaseID("hcm-r1"))
		s.exec(`UPDATE planning_sessions SET current_run_id = $1 WHERE id = $2`, item.run, item.session)
	}
}

func TestAgentWorkClaimAndRecover(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	firstAt := now
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: func() time.Time { return now }}
	const lease = time.Minute
	first, ok, err := work.Claim(s.ctx, 1, lease)
	if err != nil || !ok || first.RunID != workOne || first.Token == "" || !first.ExpiresAt.Equal(now.Add(lease)) {
		t.Fatalf("first claim = %+v, %t, %v", first, ok, err)
	}
	if _, ok, err := work.Claim(s.ctx, 1, lease); err != nil || ok {
		t.Fatalf("claim with occupied capacity: found %t, error %v", ok, err)
	}
	now = now.Add(lease)
	if err := work.PublishProgress(s.ctx, first, planning.AgentProgress{Milestone: "findingCandidates"}); !errors.Is(err, planning.ErrAgentClaimStale) {
		t.Fatalf("owner published at expiry before any replacement: %v", err)
	}
	recovered, ok, err := work.Claim(s.ctx, 1, lease)
	if err != nil || !ok || recovered.RunID != first.RunID || recovered.Token == first.Token ||
		recovered.ProfileVersion != "work-profile-v1" || recovered.StageRevision != first.StageRevision {
		t.Fatalf("recovered claim = %+v, %t, %v", recovered, ok, err)
	}
	var started time.Time
	var preserved bool
	err = s.conn.QueryRow(s.ctx, `SELECT first_processing_at,
		tool_attempt_count = 4 AND repair_rounds_used = 1 AND processing_ms = 10000 AND checkpoint = '{"v":1}'::jsonb
		FROM agent_runs WHERE id = $1`, workOne).Scan(&started, &preserved)
	if err != nil || !started.Equal(firstAt) || !preserved {
		t.Fatalf("recovered counters and first processing: %t, %v, %v", preserved, started, err)
	}
	if err := work.PublishProgress(s.ctx, first, planning.AgentProgress{Milestone: "findingCandidates"}); !errors.Is(err, planning.ErrAgentClaimStale) {
		t.Fatalf("expired owner published progress: %v", err)
	}
	if err := work.PublishProgress(s.ctx, recovered, planning.AgentProgress{Milestone: "findingCandidates", State: "awaiting_confirmation"}); err != nil {
		t.Fatal(err)
	}
	var committed bool
	err = s.conn.QueryRow(s.ctx, `SELECT r.state = 'awaiting_confirmation' AND r.claim_token IS NULL
		AND r.progress_revision > 1 AND EXISTS (SELECT 1 FROM agent_run_events e WHERE e.run_id = r.id AND e.event_type = 'progress')
		FROM agent_runs r WHERE r.id = $1`, workOne).Scan(&committed)
	if err != nil || !committed {
		t.Fatalf("awaiting confirmation and event persisted: %t, %v", committed, err)
	}
	if next, ok, err := work.Claim(s.ctx, 1, lease); err != nil || !ok || next.RunID != workTwo {
		t.Fatalf("claim after release = %+v, %t, %v", next, ok, err)
	}
}

func TestAgentWorkSkipsLockedCandidate(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	tx, err := s.conn.Begin(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(s.ctx) }()
	if _, err := tx.Exec(s.ctx, "SELECT id FROM agent_runs WHERE id = $1 FOR UPDATE", workOne); err != nil {
		t.Fatal(err)
	}
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: time.Now}
	if got, ok, err := work.Claim(s.ctx, 1, time.Minute); err != nil || !ok || got.RunID != workTwo {
		t.Fatalf("claim while first row is locked = %+v, %t, %v", got, ok, err)
	}
}

func TestAgentWorkRejectsLostGroupAccess(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	s.exec("UPDATE planning_sessions SET group_id = $1 WHERE id = $2", groupID, sessionOne)
	now := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: func() time.Time { return now }}
	claim, ok, err := work.Claim(s.ctx, 1, time.Minute)
	if err != nil || !ok || claim.RunID != workOne {
		t.Fatalf("group claim = %+v, %t, %v", claim, ok, err)
	}

	s.exec("UPDATE travel_groups SET organizer_account_id = $1 WHERE id = $2", minhID, groupID)
	s.exec("DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2", groupID, linhID)
	if err := work.PublishProgress(s.ctx, claim, planning.AgentProgress{Milestone: "findingCandidates"}); !errors.Is(err, planning.ErrAgentClaimStale) {
		t.Fatalf("creator without group access published progress: %v", err)
	}
	now = now.Add(time.Minute)
	if next, ok, err := work.Claim(s.ctx, 1, time.Minute); err != nil || !ok || next.RunID != workTwo {
		t.Fatalf("claim after loss of group access = %+v, %t, %v", next, ok, err)
	}
}

func TestAgentWorkCompetingClaimsAndFences(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	work := postgres.PlanningAgentWork{Pool: s.pool, Now: time.Now}
	type result struct {
		claim planning.AgentClaim
		ok    bool
		err   error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			claim, ok, err := work.Claim(s.ctx, 1, time.Minute)
			results <- result{claim, ok, err}
		})
	}
	wg.Wait()
	close(results)
	var winner planning.AgentClaim
	for got := range results {
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.ok {
			if winner.Token != "" {
				t.Fatal("two workers occupied one processing slot")
			}
			winner = got.claim
		}
	}
	if winner.RunID != workOne {
		t.Fatalf("winner = %+v, want first queued run", winner)
	}
	progress := planning.AgentProgress{Milestone: "findingCandidates"}
	for _, tc := range []struct {
		name, change, restore string
	}{
		{"draft revision", "UPDATE planning_sessions SET draft_revision = 2 WHERE id = $1", "UPDATE planning_sessions SET draft_revision = 1 WHERE id = $1"},
		{"input revision", "UPDATE planning_sessions SET input_revision = 2 WHERE id = $1", "UPDATE planning_sessions SET input_revision = 1 WHERE id = $1"},
		{"stage revision", "UPDATE agent_runs SET stage_revision = 2 WHERE session_id = $1", "UPDATE agent_runs SET stage_revision = 1 WHERE session_id = $1"},
		{"cancelled workspace", "UPDATE planning_sessions SET state = 'cancelled' WHERE id = $1", "UPDATE planning_sessions SET state = 'open' WHERE id = $1"},
		{"supersession", "UPDATE planning_sessions SET current_run_id = NULL WHERE id = $1", "UPDATE planning_sessions SET current_run_id = '" + workOne + "' WHERE id = $1"},
		{"suspended creator", "UPDATE accounts SET status = 'suspended' WHERE id = (SELECT creator_id FROM planning_sessions WHERE id = $1)", "UPDATE accounts SET status = 'active' WHERE id = (SELECT creator_id FROM planning_sessions WHERE id = $1)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.exec(tc.change, winner.SessionID)
			if err := work.PublishProgress(s.ctx, winner, progress); !errors.Is(err, planning.ErrAgentClaimStale) {
				t.Errorf("publishing stale progress: %v", err)
			}
			s.exec(tc.restore, winner.SessionID)
		})
	}
	s.exec(`INSERT INTO agent_candidate_selections (run_id, selection_revision, proposal, pinned_place_ids, removed_place_ids)
		VALUES ($1, 1, '{}', '{}', '{}')`, winner.RunID)
	s.exec(`UPDATE agent_runs SET selection_revision = 1 WHERE id = $1`, winner.RunID)
	if err := work.PublishProgress(s.ctx, winner, progress); !errors.Is(err, planning.ErrAgentClaimStale) {
		t.Errorf("publishing against stale selection: %v", err)
	}
	s.exec(`UPDATE agent_runs SET selection_revision = NULL WHERE id = $1`, winner.RunID)
	if err := work.PublishProgress(s.ctx, winner, progress); err != nil {
		t.Fatal(err)
	}
	var revision, events int64
	err := s.conn.QueryRow(s.ctx, `SELECT r.progress_revision,
		(SELECT count(*) FROM agent_run_events e WHERE e.run_id = r.id)
		FROM agent_runs r WHERE r.id = $1`, winner.RunID).Scan(&revision, &events)
	if err != nil || revision != 3 || events != 2 {
		t.Fatalf("claim and successful write must be the only progress: revision %d, events %d, error %v", revision, events, err)
	}
}
