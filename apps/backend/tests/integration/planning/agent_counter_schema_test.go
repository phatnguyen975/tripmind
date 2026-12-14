//go:build integration

package planningintegration

import "testing"

const counterFixtureRun = "00000000-0000-0000-0000-0000000000a1"

func TestAgentCounterSchemaFresh(t *testing.T) {
	s := newStore(t)
	seedAgentCounterRun(s)
	requireAgentCounterBounds(t, s)
}

func TestAgentCounterSchemaPopulatedUpgrade(t *testing.T) {
	s := newStoreAt(t, 13)
	seedAgentCounterRun(s)
	s.publishCalendars()
	s.fullGraph()

	before := agentCounterUpgradeSnapshot(t, s)
	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("upgraded migration version: %d", s.version())
	if after := agentCounterUpgradeSnapshot(t, s); after != before {
		t.Errorf("populated upgrade changed the run, event, session or schedule revision")
	}
	requireAgentCounterBounds(t, s)
}

func seedAgentCounterRun(s *store) {
	s.t.Helper()
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	if err := s.session(sessionTwo, "agent", "open", 1, 1); err != nil {
		s.t.Fatal(err)
	}
	s.exec(`INSERT INTO agent_runs (
		id, session_id, actor_id, start_key, start_digest, input_revision,
		input_snapshot, checked_release_id, model_profile_version, stage, state,
		stage_revision, progress_revision, queued_at, admitted_at, finished_at,
		tool_attempt_count, repair_rounds_used, processing_ms
	) VALUES ($1, $2, $3, 'counter-fixture', sha256('counter-fixture'::bytea), 1,
		'{}', $4, 'fixture-v1', 'repair', 'limited', 3, 4, now(), now(), now(),
		12, 2, 90000)`, counterFixtureRun, sessionTwo, linhID, s.releaseID("hcm-r1"))
	s.exec(`UPDATE planning_sessions SET current_run_id = $1 WHERE id = $2`, counterFixtureRun, sessionTwo)
	s.exec(`INSERT INTO agent_run_events (run_id, event_no, stage_revision, event_type, recorded_at, outcome, details)
		VALUES ($1, 1, 3, 'progress', now(), 'succeeded', '{"v":1,"milestone":"finished"}')`, counterFixtureRun)
}

func agentCounterUpgradeSnapshot(t *testing.T, s *store) string {
	t.Helper()
	var snapshot string
	err := s.conn.QueryRow(s.ctx, `SELECT jsonb_build_array(
		(SELECT to_jsonb(r) - 'processing_accounted_at' - 'usage_counter_id' FROM agent_runs r WHERE id = $1),
		(SELECT to_jsonb(e) FROM agent_run_events e WHERE run_id = $1 AND event_no = 1),
		(SELECT to_jsonb(p) FROM planning_sessions p WHERE id = $2),
		(SELECT to_jsonb(p) FROM planning_sessions p WHERE id = $3),
		(SELECT to_jsonb(r) - 'originating_run_id' FROM schedule_revisions r WHERE schedule_id = $4 AND revision_no = 1)
	)::text`, counterFixtureRun, sessionOne, sessionTwo, scheduleOne).Scan(&snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func requireAgentCounterBounds(t *testing.T, s *store) {
	t.Helper()
	for _, tc := range []struct {
		name  string
		query string
	}{
		{"tool attempts", "UPDATE agent_runs SET tool_attempt_count = 13 WHERE id = $1"},
		{"repair rounds", "UPDATE agent_runs SET repair_rounds_used = 3 WHERE id = $1"},
		{"processing milliseconds", "UPDATE agent_runs SET processing_ms = 90001 WHERE id = $1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.conn.Exec(s.ctx, tc.query, counterFixtureRun)
			requireState(t, err, "23514", "")
		})
	}
}
