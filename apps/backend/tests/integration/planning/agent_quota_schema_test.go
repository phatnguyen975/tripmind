//go:build integration

package planningintegration

import (
	"testing"
	"time"
)

const preQuotaVersion = 17

func TestAgentQuotaSchemaFresh(t *testing.T) {
	s := newStore(t)
	for _, name := range []string{"agent_quota_settings", "agent_quota_setting_changes", "agent_daily_usage_counters"} {
		if !s.tableExists(name) {
			t.Fatalf("quota table %s is missing", name)
		}
	}

	type setting struct {
		scope         string
		dailyLimit    int32
		revision      int64
		lastChangedAt *time.Time
	}
	rows, err := s.conn.Query(s.ctx, `
		SELECT scope, daily_limit, revision, last_changed_at
		FROM agent_quota_settings
		ORDER BY scope`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var got []setting
	for rows.Next() {
		var row setting
		if err := rows.Scan(&row.scope, &row.dailyLimit, &row.revision, &row.lastChangedAt); err != nil {
			t.Fatal(err)
		}
		got = append(got, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("seeded settings count = %d, want 2", len(got))
	}
	if got[0].scope != "group" || got[0].dailyLimit != 10 || got[0].revision != 1 || got[0].lastChangedAt != nil {
		t.Errorf("group setting = %+v, want dailyLimit=10 revision=1 lastChangedAt=nil", got[0])
	}
	if got[1].scope != "individual" || got[1].dailyLimit != 5 || got[1].revision != 1 || got[1].lastChangedAt != nil {
		t.Errorf("individual setting = %+v, want dailyLimit=5 revision=1 lastChangedAt=nil", got[1])
	}
}

func TestAgentQuotaSchemaConstraints(t *testing.T) {
	s := newStore(t)
	s.seedGroup(3_000_000)

	// Invalid daily_limit bounds (< 0 and > 100).
	_, err := s.conn.Exec(s.ctx, `UPDATE agent_quota_settings SET daily_limit = -1 WHERE scope = 'individual'`)
	requireState(t, err, "23514", "")
	_, err = s.conn.Exec(s.ctx, `UPDATE agent_quota_settings SET daily_limit = 101 WHERE scope = 'individual'`)
	requireState(t, err, "23514", "")

	// Invalid revision (<= 0) and last_changed_at vs revision=1.
	_, err = s.conn.Exec(s.ctx, `UPDATE agent_quota_settings SET revision = 0 WHERE scope = 'individual'`)
	requireState(t, err, "23514", "")
	_, err = s.conn.Exec(s.ctx, `UPDATE agent_quota_settings SET revision = 2 WHERE scope = 'individual'`)
	requireState(t, err, "23514", "")

	// Counter owner check: 0 owners or 2 owners rejected.
	_, err = s.conn.Exec(s.ctx, `INSERT INTO agent_daily_usage_counters (id, local_date) VALUES ('00000000-0000-0000-0000-000000000101', '2026-12-20')`)
	requireState(t, err, "23514", "")
	_, err = s.conn.Exec(s.ctx, `INSERT INTO agent_daily_usage_counters (id, account_id, group_id, local_date) VALUES ('00000000-0000-0000-0000-000000000102', $1, $2, '2026-12-20')`, linhID, groupID)
	requireState(t, err, "23514", "")

	// Negative admitted_count rejected.
	_, err = s.conn.Exec(s.ctx, `INSERT INTO agent_daily_usage_counters (id, account_id, local_date, admitted_count) VALUES ('00000000-0000-0000-0000-000000000103', $1, '2026-12-20', -1)`, linhID)
	requireState(t, err, "23514", "")

	// Duplicate (account_id, local_date) and (group_id, local_date) rejected.
	s.exec(`INSERT INTO agent_daily_usage_counters (id, account_id, local_date, admitted_count) VALUES ('00000000-0000-0000-0000-000000000104', $1, '2026-12-20', 1)`, linhID)
	_, err = s.conn.Exec(s.ctx, `INSERT INTO agent_daily_usage_counters (id, account_id, local_date, admitted_count) VALUES ('00000000-0000-0000-0000-000000000105', $1, '2026-12-20', 1)`, linhID)
	requireState(t, err, "23505", "")

	s.exec(`INSERT INTO agent_daily_usage_counters (id, group_id, local_date, admitted_count) VALUES ('00000000-0000-0000-0000-000000000106', $1, '2026-12-20', 1)`, groupID)
	_, err = s.conn.Exec(s.ctx, `INSERT INTO agent_daily_usage_counters (id, group_id, local_date, admitted_count) VALUES ('00000000-0000-0000-0000-000000000107', $1, '2026-12-20', 1)`, groupID)
	requireState(t, err, "23505", "")

	// Change history constraints: previous_limit != new_limit, revision > 1, unique (scope, revision).
	_, err = s.conn.Exec(s.ctx, `INSERT INTO agent_quota_setting_changes (id, scope, previous_limit, new_limit, revision, admin_id, changed_at) VALUES ('00000000-0000-0000-0000-000000000201', 'individual', 5, 5, 2, $1, now())`, linhID)
	requireState(t, err, "23514", "")
	_, err = s.conn.Exec(s.ctx, `INSERT INTO agent_quota_setting_changes (id, scope, previous_limit, new_limit, revision, admin_id, changed_at) VALUES ('00000000-0000-0000-0000-000000000202', 'individual', 5, 6, 1, $1, now())`, linhID)
	requireState(t, err, "23514", "")

	s.exec(`INSERT INTO agent_quota_setting_changes (id, scope, previous_limit, new_limit, revision, admin_id, changed_at) VALUES ('00000000-0000-0000-0000-000000000203', 'individual', 5, 6, 2, $1, now())`, linhID)
	_, err = s.conn.Exec(s.ctx, `INSERT INTO agent_quota_setting_changes (id, scope, previous_limit, new_limit, revision, admin_id, changed_at) VALUES ('00000000-0000-0000-0000-000000000204', 'individual', 6, 7, 2, $1, now())`, linhID)
	requireState(t, err, "23505", "")
}

func TestAgentQuotaSchemaUpgradeAndRollback(t *testing.T) {
	s := newStoreAt(t, preQuotaVersion)
	s.seedGroup(3_000_000)
	s.publishRelease(release1())
	s.publishCalendars()
	if err := s.session(sessionOne, "agent", "open", 1, 1); err != nil {
		t.Fatal(err)
	}
	release := s.releaseID("hcm-r1")
	const preRun = "00000000-0000-0000-0000-0000000000b1"
	s.exec(`INSERT INTO agent_runs (
		id, session_id, actor_id, start_key, start_digest, input_revision,
		input_snapshot, checked_release_id, model_profile_version, stage,
		state, stage_revision, progress_revision, queued_at, admitted_at
	) VALUES ($1, $2, $3, 'pre-quota-key', decode(repeat('00', 32), 'hex'), 1,
		'{}', $4, 'test-profile-v1', 'proposal', 'queued', 1, 1, now(), now())`,
		preRun, sessionOne, linhID, release)

	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}

	// Pre-activation run keeps usage_counter_id IS NULL.
	var counterID *string
	if err := s.conn.QueryRow(s.ctx, `SELECT usage_counter_id::text FROM agent_runs WHERE id = $1`, preRun).Scan(&counterID); err != nil {
		t.Fatal(err)
	}
	if counterID != nil {
		t.Fatalf("pre-activation run usage_counter_id = %v, want nil", *counterID)
	}

	// Previous-version insert without usage_counter_id succeeds on migrated schema.
	const rollbackRun = "00000000-0000-0000-0000-0000000000b2"
	s.exec(`INSERT INTO agent_runs (
		id, session_id, actor_id, start_key, start_digest, input_revision,
		input_snapshot, checked_release_id, model_profile_version, stage,
		state, stage_revision, progress_revision, queued_at, admitted_at
	) VALUES ($1, $2, $3, 'rollback-key', decode(repeat('00', 32), 'hex'), 1,
		'{}', $4, 'test-profile-v1', 'proposal', 'queued', 1, 1, now(), now())`,
		rollbackRun, sessionOne, linhID, release)

	// Down migration succeeds when no counter or change rows exist, and refuses once a counter exists.
	if _, err := s.migrations.DownTo(s.ctx, preQuotaVersion); err != nil {
		t.Fatalf("down migration without quota rows failed: %v", err)
	}
	if _, err := s.migrations.Up(s.ctx); err != nil {
		t.Fatal(err)
	}
	s.exec(`INSERT INTO agent_daily_usage_counters (id, account_id, local_date, admitted_count) VALUES ('00000000-0000-0000-0000-000000000108', $1, '2026-12-20', 1)`, linhID)
	if _, err := s.migrations.DownTo(s.ctx, preQuotaVersion); err == nil {
		t.Fatal("down migration succeeded with existing counter row, want error")
	}
}
