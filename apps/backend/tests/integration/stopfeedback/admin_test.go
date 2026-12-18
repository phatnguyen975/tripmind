//go:build integration

package stopfeedbackintegration

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestAdminListStopReportsIntegration(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.UpTo(ctx, stopReportsVersion); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	seedSubmissionFixtures(t, ctx, db)

	runID := "00000000-0000-0000-0000-0000000000f1"
	groupSchedID := "00000000-0000-0000-0000-0000000000d2"
	groupStopID := "00000000-0000-0000-0000-0000000000e3"
	sessionID := "00000000-0000-0000-0000-0000000000b1"
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{
			`INSERT INTO planning_sessions (id, creator_id, group_id, mode, state, input_revision, draft_revision, request, created_at, updated_at)
			 VALUES ($1, $2, '00000000-0000-0000-0000-0000000000c2', 'agent', 'saved', 1, 1, '{}'::jsonb, NOW(), NOW())`,
			[]any{sessionID, linhID},
		},
		{
			`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision, input_snapshot, checked_release_id, model_profile_version, stage, state, stage_revision, progress_revision, queued_at, tool_attempt_count, repair_rounds_used, processing_ms, admitted_at, finished_at)
			 VALUES ($1, $2, $3, 'k1', decode(repeat('00', 32), 'hex'), 1, '{}'::jsonb, (SELECT id FROM checked_releases LIMIT 1), 'profile-v1', 'generation', 'completed', 2, 1, NOW(), 5, 1, 1200, NOW(), NOW())`,
			[]any{runID, sessionID, linhID},
		},
		{
			`UPDATE schedules SET mode = 'agent' WHERE id = $1`,
			[]any{groupSchedID},
		},
		{
			`UPDATE schedule_revisions SET originating_run_id = $1 WHERE schedule_id = $2 AND revision_no = 1`,
			[]any{runID, groupSchedID},
		},
	} {
		if _, err := db.Exec(stmt.sql, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}

	store := postgres.StopFeedback{Pool: pool}
	baseTime := time.Date(2026, time.December, 18, 6, 0, 0, 0, time.UTC)
	tick := 0
	submitSvc := stopfeedback.Submitter{
		Store: store,
		Now: func() time.Time {
			tick++
			return baseTime.Add(time.Duration(tick) * time.Minute)
		},
	}
	adminSvc := stopfeedback.AdminService{Store: store}

	linh := stopfeedback.Actor{AccountID: linhID, Role: "member", Status: "active"}
	minh := stopfeedback.Actor{AccountID: minhID, Role: "member", Status: "active"}
	admin := stopfeedback.Actor{AccountID: "00000000-0000-0000-0000-000000000099", Role: "admin", Status: "active"}

	r1, err := submitSvc.Submit(ctx, linh, stopfeedback.SubmitInput{ScheduleID: schedID, Revision: 2, StopID: stopTwoID, Reason: stopfeedback.ReasonClosed})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := submitSvc.Submit(ctx, linh, stopfeedback.SubmitInput{ScheduleID: groupSchedID, Revision: 1, StopID: groupStopID, Reason: stopfeedback.ReasonTooFar})
	if err != nil {
		t.Fatal(err)
	}
	r3, err := submitSvc.Submit(ctx, minh, stopfeedback.SubmitInput{ScheduleID: groupSchedID, Revision: 1, StopID: groupStopID, Reason: stopfeedback.ReasonClosed})
	if err != nil {
		t.Fatal(err)
	}

	// Unfiltered pagination (limit=2 -> r3, r2 then r1).
	limitTwo := 2
	page1, err := adminSvc.List(ctx, admin, stopfeedback.AdminListQuery{Limit: &limitTwo})
	if err != nil {
		t.Fatal(err)
	}
	if len(page1.Items) != 2 || page1.NextCursor == nil || page1.Items[0].ReportID != r3.ReportID || page1.Items[1].ReportID != r2.ReportID {
		t.Fatalf("page1 = %+v", page1)
	}
	if page1.Items[0].OriginatingRunID == nil || *page1.Items[0].OriginatingRunID != runID {
		t.Fatalf("agent report originatingRunId = %v, want %s", page1.Items[0].OriginatingRunID, runID)
	}
	page2, err := adminSvc.List(ctx, admin, stopfeedback.AdminListQuery{Limit: &limitTwo, Cursor: page1.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if len(page2.Items) != 1 || page2.NextCursor != nil || page2.Items[0].ReportID != r1.ReportID || page2.Items[0].OriginatingRunID != nil {
		t.Fatalf("page2 = %+v, want manual r1 with nil originatingRunId", page2)
	}

	// Filter by mode=agent, runId, reason=too_far, and scheduleId.
	agentMode := "agent"
	tooFar := stopfeedback.ReasonTooFar
	filtered, err := adminSvc.List(ctx, admin, stopfeedback.AdminListQuery{
		Mode:       &agentMode,
		RunID:      &runID,
		Reason:     &tooFar,
		ScheduleID: &groupSchedID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Items) != 1 || filtered.Items[0].ReportID != r2.ReportID {
		t.Fatalf("filtered = %+v, want only r2", filtered)
	}
}
