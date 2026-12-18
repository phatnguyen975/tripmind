package stopfeedback

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeSubmitStore struct {
	schedule *ScheduleAccess
	stop     *ReportedStop
	err      error
	inserted bool
}

func (f *fakeSubmitStore) CreateStopReport(_ context.Context, params CreateReportParams) (TravelerReport, error) {
	if f.err != nil {
		return TravelerReport{}, f.err
	}
	if f.schedule == nil || !f.schedule.Accessible {
		return TravelerReport{}, ErrScheduleNotFound
	}
	if params.Revision != f.schedule.CurrentRevision {
		return TravelerReport{}, &StaleRevisionError{CurrentRevision: f.schedule.CurrentRevision}
	}
	if f.stop == nil || f.stop.StopID != params.StopID {
		return TravelerReport{}, ErrStopNotFound
	}
	if f.inserted {
		return TravelerReport{}, ErrDuplicateReport
	}
	f.inserted = true
	return TravelerReport{
		ReportID:          params.ReportID,
		ScheduleID:        params.ScheduleID,
		Revision:          params.Revision,
		IsCurrentRevision: true,
		Mode:              f.schedule.Mode,
		Scope:             f.schedule.Scope,
		Group:             f.schedule.Group,
		Stop:              *f.stop,
		Reason:            params.Reason,
		Reporter:          Reporter{MemberID: params.Actor.AccountID, DisplayName: "Linh"},
		IsOwnReport:       true,
		ReportedAt:        params.ReportedAt,
	}, nil
}

func TestSubmitterEnforcesRulesAndReasons(t *testing.T) {
	fixedTime := time.Date(2026, time.December, 18, 3, 15, 0, 0, time.UTC)
	actor := Actor{AccountID: "00000000-0000-0000-0000-0000000000a1", Role: "member", Status: "active"}
	stop := &ReportedStop{
		StopID:      "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
		DayDate:     "2027-01-01",
		StartMinute: 540,
		EndMinute:   630,
		Place:       PlaceSummary{PlaceID: "p015", NameVI: "Nhà thờ Đức Bà", IndoorOutdoor: "outdoor", Available: true},
	}
	sched := &ScheduleAccess{
		ScheduleID:      "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
		CurrentRevision: 2,
		Mode:            "manual",
		Scope:           "individual",
		Accessible:      true,
	}

	t.Run("accepts all four supported reasons", func(t *testing.T) {
		for _, reason := range []Reason{ReasonClosed, ReasonWrongPrice, ReasonTooFar, ReasonPoorFit} {
			store := &fakeSubmitStore{schedule: sched, stop: stop}
			svc := Submitter{
				Store: store,
				Now:   func() time.Time { return fixedTime },
				NewID: func() string { return "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e" },
			}
			got, err := svc.Submit(context.Background(), actor, SubmitInput{
				ScheduleID: sched.ScheduleID,
				Revision:   2,
				StopID:     stop.StopID,
				Reason:     reason,
			})
			if err != nil {
				t.Fatalf("reason %q failed: %v", reason, err)
			}
			if got.Reason != reason || !got.IsCurrentRevision || !got.IsOwnReport || !got.ReportedAt.Equal(fixedTime) {
				t.Errorf("unexpected report for %q: %+v", reason, got)
			}
		}
	})

	t.Run("rejects non-member or suspended actor", func(t *testing.T) {
		svc := Submitter{Store: &fakeSubmitStore{schedule: sched, stop: stop}}
		for _, bad := range []Actor{
			{AccountID: actor.AccountID, Role: "business", Status: "active"},
			{AccountID: actor.AccountID, Role: "admin", Status: "active"},
			{AccountID: actor.AccountID, Role: "member", Status: "suspended"},
		} {
			_, err := svc.Submit(context.Background(), bad, SubmitInput{
				ScheduleID: sched.ScheduleID, Revision: 2, StopID: stop.StopID, Reason: ReasonClosed,
			})
			if !errors.Is(err, ErrForbidden) {
				t.Errorf("actor %+v: err = %v, want ErrForbidden", bad, err)
			}
		}
	})

	t.Run("rejects stale revision with currentRevision", func(t *testing.T) {
		svc := Submitter{Store: &fakeSubmitStore{schedule: sched, stop: stop}}
		_, err := svc.Submit(context.Background(), actor, SubmitInput{
			ScheduleID: sched.ScheduleID, Revision: 1, StopID: stop.StopID, Reason: ReasonClosed,
		})
		var stale *StaleRevisionError
		if !errors.As(err, &stale) || stale.CurrentRevision != 2 {
			t.Fatalf("err = %v, want StaleRevisionError{CurrentRevision: 2}", err)
		}
	})

	t.Run("rejects duplicate submission", func(t *testing.T) {
		store := &fakeSubmitStore{schedule: sched, stop: stop}
		svc := Submitter{Store: store}
		input := SubmitInput{ScheduleID: sched.ScheduleID, Revision: 2, StopID: stop.StopID, Reason: ReasonTooFar}
		if _, err := svc.Submit(context.Background(), actor, input); err != nil {
			t.Fatalf("first submit failed: %v", err)
		}
		if _, err := svc.Submit(context.Background(), actor, input); !errors.Is(err, ErrDuplicateReport) {
			t.Fatalf("second submit err = %v, want ErrDuplicateReport", err)
		}
	})
}
