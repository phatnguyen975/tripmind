//go:build integration

package planningintegration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestPlanningSchedulesAdapterUpdateSharedSchedule(t *testing.T) {
	s := newGroupViewServer(t)
	scheduleID, _ := s.savedGroupSchedule(t, linhID)
	ctx := context.Background()

	baseStore := postgres.PlanningSchedules{Pool: s.pool}
	rev1, err := baseStore.ReadSchedule(ctx, scheduleID)
	if err != nil {
		t.Fatalf("ReadSchedule: %v", err)
	}

	makeUpdate := func(newStopID string, estimate int64) func(context.Context, planning.LockedSharedScheduleUpdate) (planning.AcceptedSharedUpdate, error) {
		return func(_ context.Context, locked planning.LockedSharedScheduleUpdate) (planning.AcceptedSharedUpdate, error) {
			return planning.AcceptedSharedUpdate{
				NextRevisionNo:   locked.Current.RevisionNo + 1,
				AcceptedAt:       time.Now().UTC(),
				AcceptedBy:       anID,
				ReleaseID:        locked.Current.ReleaseID,
				OriginPlaceID:    locked.Current.StartingPlaceID,
				StartDate:        locked.Current.Stops[0].Date,
				EndDate:          locked.Current.Stops[0].Date,
				Days:             []planning.DayDocument{{Date: locked.Current.Days[0].Date, OpensAtMinute: locked.Current.Days[0].OpensAtMinute, ClosesAtMinute: locked.Current.Days[0].ClosesAtMinute}},
				BudgetVnd:        *locked.Group.GroupBudgetVnd,
				Warnings:         []planning.StoredWarning{},
				Weather:          planning.WeatherEvidence{Places: []planning.WeatherPlace{}},
				OriginatingRunID: locked.Current.OriginatingRunID,
				Participants: []planning.AcceptedParticipant{
					{AccountID: linhID, EstimateVnd: estimate},
				},
				Stops: []planning.AcceptedStop{
					{
						StopID:   newStopID,
						Date:     locked.Current.Stops[0].Date,
						Position: 1,
						StartsAt: locked.Current.Stops[0].StartsAt,
						EndsAt:   locked.Current.Stops[0].EndsAt,
						PlaceID:  locked.Current.Stops[0].PlaceID,
						Options:  locked.Current.Stops[0].Options,
					},
				},
			}, nil
		}
	}

	cmd := planning.SharedScheduleUpdateCommand{
		ScheduleID:       scheduleID,
		GroupID:          groupID,
		EditorID:         anID,
		ExpectedRevision: 1,
		AccountIDs:       []string{anID, linhID},
		CoveredYears:     []int{2027},
		At:               time.Now().UTC(),
	}

	// 1. Mid-transaction failure before advancing pointer rolls back cleanly.
	errInjected := errors.New("injected failure before pointer advance")
	failingStore := postgres.PlanningSchedules{
		Pool: s.pool,
		Hook: func(_ context.Context, point postgres.SavePoint) error {
			if point == postgres.SavePointBeforePointerAdvance {
				return errInjected
			}
			return nil
		},
	}
	if _, err := failingStore.UpdateSharedSchedule(ctx, cmd, makeUpdate("22222222-2222-4222-8222-222222222222", 700_000)); !errors.Is(err, errInjected) {
		t.Fatalf("failing UpdateSharedSchedule err = %v, want %v", err, errInjected)
	}
	afterRollback, err := baseStore.ReadSchedule(ctx, scheduleID)
	if err != nil {
		t.Fatalf("ReadSchedule after rollback: %v", err)
	}
	if afterRollback.RevisionNo != 1 || afterRollback.Stops[0].StopID != rev1.Stops[0].StopID {
		t.Fatalf("rollback leaked changes: got rev=%d stop=%s, want rev=1 stop=%s",
			afterRollback.RevisionNo, afterRollback.Stops[0].StopID, rev1.Stops[0].StopID)
	}

	// 2. Concurrent updates against revision 1: exactly one wins, the other gets ErrSharedScheduleRevisionStale.
	const winStopA = "33333333-3333-4333-8333-333333333333"
	const winStopB = "44444444-4444-4444-8444-444444444444"
	var wg sync.WaitGroup
	errs := make([]error, 2)
	results := make([]planning.StoredSchedule, 2)
	for i, stopID := range []string{winStopA, winStopB} {
		wg.Add(1)
		go func(idx int, sid string) {
			defer wg.Done()
			results[idx], errs[idx] = baseStore.UpdateSharedSchedule(ctx, cmd, makeUpdate(sid, 850_000))
		}(i, stopID)
	}
	wg.Wait()

	successes := 0
	stales := 0
	for i := range 2 {
		if errs[i] == nil {
			successes++
			if results[i].RevisionNo != 2 {
				t.Errorf("winner[%d].RevisionNo = %d, want 2", i, results[i].RevisionNo)
			}
		} else if errors.Is(errs[i], planning.ErrSharedScheduleRevisionStale) {
			stales++
		} else {
			t.Errorf("unexpected err[%d] = %v", i, errs[i])
		}
	}
	if successes != 1 || stales != 1 {
		t.Fatalf("concurrent outcomes: successes=%d, stales=%d, errs=%v", successes, stales, errs)
	}

	// 3. Repeated submission against stale revision 1 fails with ErrSharedScheduleRevisionStale and leaves rev 2 intact.
	if _, err := baseStore.UpdateSharedSchedule(ctx, cmd, makeUpdate("55555555-5555-4555-8555-555555555555", 999_000)); !errors.Is(err, planning.ErrSharedScheduleRevisionStale) {
		t.Fatalf("stale UpdateSharedSchedule err = %v, want ErrSharedScheduleRevisionStale", err)
	}
	stillRev2, err := baseStore.ReadSchedule(ctx, scheduleID)
	if err != nil {
		t.Fatalf("ReadSchedule(rev2): %v", err)
	}
	if stillRev2.RevisionNo != 2 {
		t.Errorf("stillRev2.RevisionNo = %d, want 2", stillRev2.RevisionNo)
	}
	preservedRev1, err := baseStore.ReadScheduleRevision(ctx, scheduleID, 1)
	if err != nil {
		t.Fatalf("ReadScheduleRevision(1): %v", err)
	}
	if preservedRev1.RevisionNo != 1 || preservedRev1.Participants[0].EstimateVnd != 900_000 {
		t.Errorf("preservedRev1 = %+v, want rev 1 estimate 900000", preservedRev1)
	}
}
