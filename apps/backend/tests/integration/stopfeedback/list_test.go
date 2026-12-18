//go:build integration

package stopfeedbackintegration

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestStopReportListsIntegration(t *testing.T) {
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

	store := postgres.StopFeedback{Pool: pool}
	baseTime := time.Date(2026, time.December, 18, 5, 0, 0, 0, time.UTC)
	tick := 0
	submitSvc := stopfeedback.Submitter{
		Store: store,
		Now: func() time.Time {
			tick++
			return baseTime.Add(time.Duration(tick) * time.Minute)
		},
	}
	listSvc := stopfeedback.Lister{Store: store}

	linh := stopfeedback.Actor{AccountID: linhID, Role: "member", Status: "active"}
	minh := stopfeedback.Actor{AccountID: minhID, Role: "member", Status: "active"}
	groupSchedID := "00000000-0000-0000-0000-0000000000d2"
	groupStopID := "00000000-0000-0000-0000-0000000000e3"
	groupID := "00000000-0000-0000-0000-0000000000c2"

	// R1 (individual, closed), R2 (group, too_far), R3 (individual, wrong_price), and Minh's R4 (group, closed).
	r1, err := submitSvc.Submit(ctx, linh, stopfeedback.SubmitInput{ScheduleID: schedID, Revision: 2, StopID: stopTwoID, Reason: stopfeedback.ReasonClosed})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := submitSvc.Submit(ctx, linh, stopfeedback.SubmitInput{ScheduleID: groupSchedID, Revision: 1, StopID: groupStopID, Reason: stopfeedback.ReasonTooFar})
	if err != nil {
		t.Fatal(err)
	}
	r3, err := submitSvc.Submit(ctx, linh, stopfeedback.SubmitInput{ScheduleID: schedID, Revision: 2, StopID: stopTwoID, Reason: stopfeedback.ReasonWrongPrice})
	if err != nil {
		t.Fatal(err)
	}
	r4, err := submitSvc.Submit(ctx, minh, stopfeedback.SubmitInput{ScheduleID: groupSchedID, Revision: 1, StopID: groupStopID, Reason: stopfeedback.ReasonClosed})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("paginates newest first and filters by reason", func(t *testing.T) {
		limit := 2
		page1, err := listSvc.ListMy(ctx, linh, stopfeedback.ListMyQuery{Limit: &limit})
		if err != nil {
			t.Fatal(err)
		}
		if len(page1.Items) != 2 || page1.Items[0].ReportID != r3.ReportID || page1.Items[1].ReportID != r2.ReportID || page1.NextCursor == nil {
			t.Fatalf("page1 = %+v, want [R3, R2] with cursor", page1)
		}

		page2, err := listSvc.ListMy(ctx, linh, stopfeedback.ListMyQuery{Limit: &limit, Cursor: page1.NextCursor})
		if err != nil {
			t.Fatal(err)
		}
		if len(page2.Items) != 1 || page2.Items[0].ReportID != r1.ReportID || page2.NextCursor != nil {
			t.Fatalf("page2 = %+v, want [R1] with nil cursor", page2)
		}

		tooFar := stopfeedback.ReasonTooFar
		filtered, err := listSvc.ListMy(ctx, linh, stopfeedback.ListMyQuery{Reason: &tooFar})
		if err != nil {
			t.Fatal(err)
		}
		if len(filtered.Items) != 1 || filtered.Items[0].ReportID != r2.ReportID {
			t.Fatalf("filtered = %+v, want [R2]", filtered)
		}
	})

	t.Run("schedule list includes fellow group member reports with isOwnReport and supports stopId/revision filters", func(t *testing.T) {
		page, err := listSvc.ListForSchedule(ctx, linh, stopfeedback.ListScheduleQuery{ScheduleID: groupSchedID})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 2 || page.Items[0].ReportID != r4.ReportID || page.Items[0].IsOwnReport || !page.Items[1].IsOwnReport {
			t.Fatalf("schedule list = %+v, want [R4(isOwn=false), R2(isOwn=true)]", page.Items)
		}

		rev1 := int64(1)
		filtered, err := listSvc.ListForSchedule(ctx, linh, stopfeedback.ListScheduleQuery{
			ScheduleID: groupSchedID,
			StopID:     &groupStopID,
			Revision:   &rev1,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(filtered.Items) != 2 {
			t.Fatalf("filtered schedule list = %d items, want 2", len(filtered.Items))
		}

		// Prior-revision report on individual schedule (current_revision_no = 2) reports isCurrentRevision=false when seeded at rev 1.
		rev2 := int64(2)
		curPage, err := listSvc.ListForSchedule(ctx, linh, stopfeedback.ListScheduleQuery{
			ScheduleID: schedID,
			Revision:   &rev2,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(curPage.Items) != 2 || !curPage.Items[0].IsCurrentRevision {
			t.Fatalf("current revision items = %+v, want 2 with IsCurrentRevision=true", curPage.Items)
		}
	})

	t.Run("access loss excludes group reports from ListMy and returns ErrScheduleNotFound", func(t *testing.T) {
		mustExec(t, ctx, db, `DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, linhID)

		page, err := listSvc.ListMy(ctx, linh, stopfeedback.ListMyQuery{})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			if item.ScheduleID == groupSchedID {
				t.Errorf("removed member still sees group schedule report %s", item.ReportID)
			}
		}

		if _, err := listSvc.ListForSchedule(ctx, linh, stopfeedback.ListScheduleQuery{ScheduleID: groupSchedID}); !errors.Is(err, stopfeedback.ErrScheduleNotFound) {
			t.Errorf("removed member schedule list err = %v, want ErrScheduleNotFound", err)
		}
	})
}
