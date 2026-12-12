//go:build integration

package planningintegration

import "testing"

const preAgentVersion = 12

func requireAgentTables(t *testing.T, s *store) {
	t.Helper()
	for _, name := range []string{"agent_runs", "agent_candidate_selections", "agent_run_events"} {
		if !s.tableExists(name) {
			t.Errorf("Agent Mode table %s is missing", name)
		}
	}
}

func TestAgentSchemaFresh(t *testing.T) {
	requireAgentTables(t, newStore(t))
}

func TestAgentSchemaPopulatedUpgrade(t *testing.T) {
	s := newStoreAt(t, preAgentVersion)
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	s.publishCalendars()
	s.fullGraph()

	before := make(map[string]int, len(planningTables))
	for _, name := range planningTables {
		before[name] = s.count(name)
		if before[name] == 0 {
			t.Fatalf("upgrade fixture is missing rows in %s", name)
		}
	}
	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}
	requireAgentTables(t, s)
	var mode, state string
	var inputRevision, draftRevision int64
	err := s.conn.QueryRow(s.ctx, `SELECT mode, state, input_revision, draft_revision
		FROM planning_sessions WHERE id = $1 AND current_run_id IS NULL AND draft_run_id IS NULL`,
		sessionOne).Scan(&mode, &state, &inputRevision, &draftRevision)
	if err != nil || mode != "manual" || state != "open" || inputRevision != 1 || draftRevision != 1 {
		t.Errorf("upgraded session = (%s, %s, %d, %d), error %v", mode, state, inputRevision, draftRevision, err)
	}
	for _, name := range planningTables {
		if got := s.count(name); got != before[name] {
			t.Errorf("%s count after upgrade = %d, want %d", name, got, before[name])
		}
	}
}

func TestAgentSchemaScopesRunOwnership(t *testing.T) {
	s := newStore(t)
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	s.publishCalendars()
	for _, id := range []string{sessionOne, sessionTwo} {
		if err := s.session(id, "agent", "open", 1, 1); err != nil {
			t.Fatal(err)
		}
	}
	const run = "00000000-0000-0000-0000-0000000000a1"
	const insert = `INSERT INTO agent_runs (
		id, session_id, actor_id, start_key, start_digest, input_revision,
		input_snapshot, checked_release_id, model_profile_version, stage,
		state, stage_revision, progress_revision, queued_at, admitted_at
	) VALUES ($1, $2, $3, $5, decode(repeat('00', 32), 'hex'), 1,
		'{}', $4, 'test-profile-v1', 'proposal', 'queued', 1, 1, now(), now())`
	release := s.releaseID("hcm-r1")
	_, err := s.conn.Exec(s.ctx, insert, run, sessionOne, minhID, release, "start-key")
	requireState(t, err, "23503", "")
	s.exec(insert, run, sessionOne, linhID, release, "start-key")
	const otherRun = "00000000-0000-0000-0000-0000000000a2"
	_, err = s.conn.Exec(s.ctx, insert, otherRun, sessionTwo, linhID, release, "start-key")
	requireState(t, err, "23505", "")
	s.exec(insert, otherRun, sessionTwo, linhID, release, "another-key")
	s.exec(`INSERT INTO agent_candidate_selections
		(run_id, selection_revision, proposal, pinned_place_ids, removed_place_ids)
		VALUES ($1, 1, '{}', '{}', '{}')`, run)
	_, err = s.conn.Exec(s.ctx, `UPDATE agent_runs SET selection_revision = 1 WHERE id = $1`, otherRun)
	requireState(t, err, "23503", "agent_runs_selection_fkey")
	_, err = s.conn.Exec(s.ctx, `UPDATE planning_sessions SET current_run_id = $1 WHERE id = $2`, run, sessionTwo)
	requireState(t, err, "23503", "planning_sessions_current_run_fkey")
	_, err = s.conn.Exec(s.ctx, `UPDATE planning_sessions SET draft_run_id = $1 WHERE id = $2`, run, sessionTwo)
	requireState(t, err, "23503", "planning_sessions_draft_run_fkey")
	_, err = s.conn.Exec(s.ctx, `UPDATE planning_sessions SET draft = NULL, draft_run_id = $1 WHERE id = $2`, run, sessionOne)
	requireState(t, err, "23514", "planning_sessions_draft_run_requires_draft_check")
	_, err = s.conn.Exec(s.ctx, `UPDATE agent_runs SET state = 'processing' WHERE id = $1`, run)
	requireState(t, err, "23514", "agent_runs_lease_check")
	s.exec(`UPDATE planning_sessions SET current_run_id = $1, draft_run_id = $1 WHERE id = $2`, run, sessionOne)

	const insertCalendar = `INSERT INTO planning_calendar_uses (id, run_id, schedule_id,
		revision_no, calendar_release_id, calendar_year)
		SELECT gen_random_uuid(), $1, $2, $3, id, $4
		FROM holiday_calendar_releases WHERE calendar_year = 2026`
	s.exec(insertCalendar, run, nil, nil, 2026)
	_, err = s.conn.Exec(s.ctx, insertCalendar, run, nil, nil, 2026)
	requireState(t, err, "23505", "planning_calendar_uses_run_year_idx")
	_, err = s.conn.Exec(s.ctx, insertCalendar, run, nil, nil, 2027)
	requireState(t, err, "23503", "")
	_, err = s.conn.Exec(s.ctx, insertCalendar, run, scheduleOne, 1, 2026)
	requireState(t, err, "23514", "planning_calendar_uses_owner_check")
	_, err = s.conn.Exec(s.ctx, insertCalendar, nil, scheduleOne, nil, 2026)
	requireState(t, err, "23514", "planning_calendar_uses_owner_check")
}
