//go:build integration

package planningintegration

import (
	"context"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func seedSuccessorRevision(t *testing.T, s *startServer, scheduleID, editorID string, revisionNo int, participantEstimate int64, stopID string) {
	t.Helper()
	s.exec(`
		INSERT INTO schedule_revisions
			(schedule_id, revision_no, accepted_by, accepted_at, checked_release_id, origin_place_id,
			 start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence, originating_run_id)
		SELECT schedule_id, $2, $3, accepted_at + interval '1 minute', checked_release_id, origin_place_id,
			   start_date, end_date, day_windows, budget_vnd, warnings, weather_evidence, originating_run_id
		FROM schedule_revisions
		WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, revisionNo, editorID)
	s.exec(`
		INSERT INTO schedule_participants (schedule_id, revision_no, account_id, personal_cap_vnd, estimated_spend_vnd)
		SELECT schedule_id, $2, account_id, personal_cap_vnd, $3
		FROM schedule_participants
		WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, revisionNo, participantEstimate)
	s.exec(`
		INSERT INTO schedule_stops (schedule_id, revision_no, stop_id, day_date, position, starts_at, ends_at, checked_release_id, place_id)
		SELECT schedule_id, $2, $3, day_date, position, starts_at, ends_at, checked_release_id, place_id
		FROM schedule_stops
		WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, revisionNo, stopID)
	s.exec(`
		INSERT INTO schedule_stop_options (schedule_id, revision_no, stop_id, account_id, option_id, checked_release_id, place_id, quantity)
		SELECT schedule_id, $2, $3, account_id, option_id, checked_release_id, place_id, quantity
		FROM schedule_stop_options
		WHERE schedule_id = $1 AND revision_no = 1
	`, scheduleID, revisionNo, stopID)
	s.exec(`UPDATE schedules SET current_revision_no = $2, updated_at = updated_at + interval '1 minute' WHERE id = $1`, scheduleID, revisionNo)
}

func TestPlanningSchedulesAdapterPinsRevisionsAndSaveReplay(t *testing.T) {
	s := newGroupViewServer(t)
	scheduleID, _ := s.savedGroupSchedule(t, linhID)
	const rev2StopID = "11111111-2222-4333-8444-555555555555"
	seedSuccessorRevision(t, s, scheduleID, anID, 2, 1_250_000, rev2StopID)

	store := postgres.PlanningSchedules{Pool: s.pool}
	ctx := context.Background()

	current, err := store.ReadSchedule(ctx, scheduleID)
	if err != nil {
		t.Fatalf("ReadSchedule: %v", err)
	}
	if current.RevisionNo != 2 {
		t.Errorf("current.RevisionNo = %d, want 2", current.RevisionNo)
	}
	if len(current.Participants) != 1 || current.Participants[0].EstimateVnd != 1_250_000 {
		t.Errorf("current.Participants = %+v, want estimate 1250000", current.Participants)
	}
	if len(current.Stops) != 1 || current.Stops[0].StopID != rev2StopID {
		t.Errorf("current.Stops = %+v, want stop %s", current.Stops, rev2StopID)
	}

	rev1, err := store.ReadScheduleRevision(ctx, scheduleID, 1)
	if err != nil {
		t.Fatalf("ReadScheduleRevision(1): %v", err)
	}
	if rev1.RevisionNo != 1 {
		t.Errorf("rev1.RevisionNo = %d, want 1", rev1.RevisionNo)
	}
	if len(rev1.Participants) != 1 || rev1.Participants[0].EstimateVnd != 900_000 {
		t.Errorf("rev1.Participants = %+v, want estimate 900000", rev1.Participants)
	}
	if len(rev1.Stops) != 1 || rev1.Stops[0].StopID == rev2StopID {
		t.Errorf("rev1.Stops = %+v, want original revision 1 stop", rev1.Stops)
	}

	mapping, found, err := store.FindSaveRequest(ctx, minhID, groupViewKey)
	if err != nil || !found {
		t.Fatalf("FindSaveRequest = (%+v, %v, %v), want found", mapping, found, err)
	}
	if mapping.RevisionNo != 1 {
		t.Errorf("mapping.RevisionNo = %d, want 1", mapping.RevisionNo)
	}

	rows, err := store.ListSchedules(ctx, planning.ScheduleListRequest{
		AccountID: anID, GroupIDs: []string{groupID}, Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListSchedules: %v", err)
	}
	if len(rows) != 1 || len(rows[0].Participants) != 1 || rows[0].Participants[0].EstimateVnd != 1_250_000 {
		t.Errorf("ListSchedules rows = %+v, want 1 row with rev 2 estimate 1250000", rows)
	}
}
