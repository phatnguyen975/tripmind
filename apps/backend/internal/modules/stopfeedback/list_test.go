package stopfeedback

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeListStore struct {
	myPage       ReportPage
	schedulePage ReportPage
	err          error
}

func (f *fakeListStore) ListMyStopReports(_ context.Context, _ ListMyReportsParams) (ReportPage, error) {
	return f.myPage, f.err
}

func (f *fakeListStore) ListScheduleStopReports(_ context.Context, _ ListScheduleReportsParams) (ReportPage, error) {
	return f.schedulePage, f.err
}

func TestListerValidatesActorFiltersAndCursors(t *testing.T) {
	actor := Actor{AccountID: "00000000-0000-0000-0000-0000000000a1", Role: "member", Status: "active"}
	schedID := "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e"

	t.Run("rejects non-member or suspended actor", func(t *testing.T) {
		svc := Lister{Store: &fakeListStore{}}
		for _, bad := range []Actor{
			{AccountID: actor.AccountID, Role: "business", Status: "active"},
			{AccountID: actor.AccountID, Role: "admin", Status: "active"},
			{AccountID: actor.AccountID, Role: "member", Status: "suspended"},
		} {
			if _, err := svc.ListMy(context.Background(), bad, ListMyQuery{}); !errors.Is(err, ErrForbidden) {
				t.Errorf("ListMy(%+v) = %v, want ErrForbidden", bad, err)
			}
			if _, err := svc.ListForSchedule(context.Background(), bad, ListScheduleQuery{ScheduleID: schedID}); !errors.Is(err, ErrForbidden) {
				t.Errorf("ListForSchedule(%+v) = %v, want ErrForbidden", bad, err)
			}
		}
	})

	t.Run("rejects invalid reason, limit, stopId, revision, and foreign cursor", func(t *testing.T) {
		svc := Lister{Store: &fakeListStore{}}
		badReason := Reason("expensive")
		if _, err := svc.ListMy(context.Background(), actor, ListMyQuery{Reason: &badReason}); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("bad reason err = %v, want ErrInvalidQuery", err)
		}
		badLimit := 51
		if _, err := svc.ListMy(context.Background(), actor, ListMyQuery{Limit: &badLimit}); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("limit 51 err = %v, want ErrInvalidQuery", err)
		}
		badStop := "not-a-uuid"
		if _, err := svc.ListForSchedule(context.Background(), actor, ListScheduleQuery{ScheduleID: schedID, StopID: &badStop}); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("bad stopId err = %v, want ErrInvalidQuery", err)
		}
		badRev := int64(0)
		if _, err := svc.ListForSchedule(context.Background(), actor, ListScheduleQuery{ScheduleID: schedID, Revision: &badRev}); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("bad revision err = %v, want ErrInvalidQuery", err)
		}

		foreignCursor := encodeCursor("schedule:"+schedID, time.Now().UTC(), "00000000-0000-0000-0000-000000000001")
		if _, err := svc.ListMy(context.Background(), actor, ListMyQuery{Cursor: &foreignCursor}); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("foreign cursor err = %v, want ErrInvalidQuery", err)
		}
	})
}
