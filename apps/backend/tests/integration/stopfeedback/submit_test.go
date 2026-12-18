//go:build integration

package stopfeedbackintegration

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestStopReportSubmissionIntegration(t *testing.T) {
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

	svc := stopfeedback.Submitter{
		Store: postgres.StopFeedback{Pool: pool},
		Now:   func() time.Time { return time.Date(2026, time.December, 18, 4, 0, 0, 0, time.UTC) },
	}

	linh := stopfeedback.Actor{AccountID: linhID, Role: "member", Status: "active"}
	minh := stopfeedback.Actor{AccountID: minhID, Role: "member", Status: "active"}
	outside := stopfeedback.Actor{AccountID: "00000000-0000-0000-0000-0000000000a3", Role: "member", Status: "active"}
	groupSchedID := "00000000-0000-0000-0000-0000000000d2"
	groupStopID := "00000000-0000-0000-0000-0000000000e3"

	t.Run("non-participant group member reports past schedule without active release after creator suspension", func(t *testing.T) {
		got, err := svc.Submit(ctx, linh, stopfeedback.SubmitInput{
			ScheduleID: groupSchedID,
			Revision:   1,
			StopID:     groupStopID,
			Reason:     stopfeedback.ReasonWrongPrice,
		})
		if err != nil {
			t.Fatalf("Submit failed: %v", err)
		}
		if got.Scope != "group" || got.Group == nil || got.Group.Name != "Saigon Weekend" || got.Stop.Place.NameVI != "Dinh Độc Lập" {
			t.Errorf("unexpected report projection: %+v", got)
		}
	})

	t.Run("outside member and unsaved draft return ErrScheduleNotFound", func(t *testing.T) {
		if _, err := svc.Submit(ctx, outside, stopfeedback.SubmitInput{
			ScheduleID: groupSchedID, Revision: 1, StopID: groupStopID, Reason: stopfeedback.ReasonClosed,
		}); !errors.Is(err, stopfeedback.ErrScheduleNotFound) {
			t.Errorf("outside member err = %v, want ErrScheduleNotFound", err)
		}
		// Unsaved session ID is not a saved schedule.
		if _, err := svc.Submit(ctx, linh, stopfeedback.SubmitInput{
			ScheduleID: sessionID, Revision: 1, StopID: groupStopID, Reason: stopfeedback.ReasonClosed,
		}); !errors.Is(err, stopfeedback.ErrScheduleNotFound) {
			t.Errorf("unsaved draft err = %v, want ErrScheduleNotFound", err)
		}
	})

	t.Run("stale revision returns StaleRevisionError with currentRevision", func(t *testing.T) {
		_, err := svc.Submit(ctx, linh, stopfeedback.SubmitInput{
			ScheduleID: schedID, Revision: 1, StopID: stopOneID, Reason: stopfeedback.ReasonClosed,
		})
		var stale *stopfeedback.StaleRevisionError
		if !errors.As(err, &stale) || stale.CurrentRevision != 2 {
			t.Fatalf("err = %v, want StaleRevisionError{CurrentRevision: 2}", err)
		}
	})

	t.Run("concurrent duplicate submissions commit one row and reject duplicate", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				_, errs[idx] = svc.Submit(ctx, linh, stopfeedback.SubmitInput{
					ScheduleID: schedID, Revision: 2, StopID: stopTwoID, Reason: stopfeedback.ReasonTooFar,
				})
			}(i)
		}
		wg.Wait()

		successes, dupes := 0, 0
		for _, e := range errs {
			switch {
			case e == nil:
				successes++
			case errors.Is(e, stopfeedback.ErrDuplicateReport):
				dupes++
			default:
				t.Fatalf("unexpected concurrent error: %v", e)
			}
		}
		if successes != 1 || dupes != 1 {
			t.Fatalf("concurrent results: successes=%d dupes=%d, want 1 and 1", successes, dupes)
		}

		// Different reason for same member succeeds.
		if _, err := svc.Submit(ctx, linh, stopfeedback.SubmitInput{
			ScheduleID: schedID, Revision: 2, StopID: stopTwoID, Reason: stopfeedback.ReasonPoorFit,
		}); err != nil {
			t.Fatalf("distinct reason failed: %v", err)
		}
		// Same reason for different group member succeeds.
		if _, err := svc.Submit(ctx, minh, stopfeedback.SubmitInput{
			ScheduleID: groupSchedID, Revision: 1, StopID: groupStopID, Reason: stopfeedback.ReasonWrongPrice,
		}); err != nil {
			t.Fatalf("distinct member failed: %v", err)
		}
	})
}

func seedSubmissionFixtures(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	seedScheduleData(t, ctx, db)

	// Deactivate the checked release to prove reporting works without an active release.
	mustExec(t, ctx, db, `UPDATE checked_releases SET is_active = false`)

	suspendedCreator := "00000000-0000-0000-0000-0000000000a4"
	outsideID := "00000000-0000-0000-0000-0000000000a3"
	groupID := "00000000-0000-0000-0000-0000000000c2"
	groupSessionID := "00000000-0000-0000-0000-0000000000c3"
	groupSchedID := "00000000-0000-0000-0000-0000000000d2"
	groupStopID := "00000000-0000-0000-0000-0000000000e3"

	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES
		($1, 'outside@example.test', 'Outside', 'member', 'active', 'hash', now()),
		($2, 'an@example.test', 'An', 'member', 'suspended', 'hash', now())`, outsideID, suspendedCreator)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
		VALUES ($1, 'Saigon Weekend', $2, '2026-12-01 00:00:00+00')`, groupID, minhID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES
		($1, $2, '2026-12-01 00:00:00+00'),
		($1, $3, '2026-12-01 00:00:00+00')`, groupID, linhID, minhID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO planning_sessions (
		id, creator_id, group_id, mode, state, input_revision, draft_revision, request, created_at, updated_at
	) VALUES (
		$1, $2, $3, 'manual', 'saved', 1, 1, '{}'::jsonb, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00'
	)`, groupSessionID, suspendedCreator, groupID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schedules (
		id, session_id, creator_id, group_id, mode, current_revision_no, created_at, updated_at
	) VALUES (
		$1, $2, $3, $4, 'manual', 1, '2026-12-02 01:00:00+00', '2026-12-02 01:00:00+00'
	)`, groupSchedID, groupSessionID, suspendedCreator, groupID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schedule_revisions (
		schedule_id, revision_no, accepted_by, accepted_at, checked_release_id,
		origin_place_id, start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence
	) VALUES (
		$1, 1, $2, '2026-12-02 01:00:00+00', $3,
		'p001', '2026-12-05', '2026-12-05', '[{"date":"2026-12-05","startMinute":540,"endMinute":720}]'::jsonb, 500000, '[]'::jsonb, '{}'::jsonb
	)`, groupSchedID, suspendedCreator, releaseID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schedule_stops (
		schedule_id, revision_no, stop_id, day_date, position,
		starts_at, ends_at, checked_release_id, place_id
	) VALUES (
		$1, 1, $2, '2026-12-05', 1,
		'2026-12-05 09:00:00+07', '2026-12-05 10:00:00+07', $3, 'p001'
	)`, groupSchedID, groupStopID, releaseID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
