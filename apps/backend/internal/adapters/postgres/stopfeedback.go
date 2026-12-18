package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/stopfeedbacksql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/stopfeedback"
)

var stopFeedbackZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// StopFeedback implements stopfeedback persistence ports on PostgreSQL.
type StopFeedback struct {
	Pool *pgxpool.Pool
}

// CreateStopReport persists an immutable stop report while enforcing schedule access,
// current revision, stop membership, and per-reason uniqueness inside one transaction.
func (s StopFeedback) CreateStopReport(ctx context.Context, params stopfeedback.CreateReportParams) (stopfeedback.TravelerReport, error) {
	reportID, err := parseUUID(params.ReportID)
	if err != nil {
		return stopfeedback.TravelerReport{}, fmt.Errorf("parse report id: %w", err)
	}
	actorID, err := parseUUID(params.Actor.AccountID)
	if err != nil {
		return stopfeedback.TravelerReport{}, fmt.Errorf("parse actor id: %w", err)
	}
	scheduleID, err := parseUUID(params.ScheduleID)
	if err != nil {
		return stopfeedback.TravelerReport{}, stopfeedback.ErrScheduleNotFound
	}
	stopID, err := parseUUID(params.StopID)
	if err != nil {
		return stopfeedback.TravelerReport{}, stopfeedback.ErrInvalidInput
	}

	var result stopfeedback.TravelerReport
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := stopfeedbacksql.New(tx)
		sched, err := q.ReadScheduleForStopReportWrite(ctx, stopfeedbacksql.ReadScheduleForStopReportWriteParams{
			ActorID:    actorID,
			ScheduleID: scheduleID,
		})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (sched.HasAccess == nil || !*sched.HasAccess)) {
			return stopfeedback.ErrScheduleNotFound
		}
		if err != nil {
			return fmt.Errorf("read schedule access: %w", err)
		}
		if params.Revision != sched.CurrentRevisionNo {
			return &stopfeedback.StaleRevisionError{CurrentRevision: sched.CurrentRevisionNo}
		}

		stopRow, err := q.ReadScheduleStopSummary(ctx, stopfeedbacksql.ReadScheduleStopSummaryParams{
			ScheduleID: scheduleID,
			RevisionNo: params.Revision,
			StopID:     stopID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return stopfeedback.ErrStopNotFound
		}
		if err != nil {
			return fmt.Errorf("read stop summary: %w", err)
		}

		displayName, err := q.ReadReporterDisplayName(ctx, actorID)
		if err != nil {
			return fmt.Errorf("read reporter display name: %w", err)
		}

		inserted, err := q.InsertStopReport(ctx, stopfeedbacksql.InsertStopReportParams{
			ID:         reportID,
			ReporterID: actorID,
			ScheduleID: scheduleID,
			RevisionNo: params.Revision,
			StopID:     stopID,
			Reason:     string(params.Reason),
			ReportedAt: pgtype.Timestamptz{Time: params.ReportedAt.UTC(), Valid: true},
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "stop_reports_unique_per_reason" {
				return stopfeedback.ErrDuplicateReport
			}
			return fmt.Errorf("insert stop report: %w", err)
		}

		scope := "individual"
		var groupRef *stopfeedback.GroupRef
		if sched.GroupID.Valid {
			scope = "group"
			groupName := ""
			if sched.GroupName != nil {
				groupName = *sched.GroupName
			}
			groupRef = &stopfeedback.GroupRef{
				GroupID: sched.GroupID.String(),
				Name:    groupName,
			}
		}

		startMin, endMin := stopMinutes(stopRow.DayDate.Time, stopRow.StartsAt.Time, stopRow.EndsAt.Time)
		result = stopfeedback.TravelerReport{
			ReportID:          inserted.ID.String(),
			ScheduleID:        inserted.ScheduleID.String(),
			Revision:          inserted.RevisionNo,
			IsCurrentRevision: true,
			Mode:              sched.Mode,
			Scope:             scope,
			Group:             groupRef,
			Stop: stopfeedback.ReportedStop{
				StopID:      stopRow.StopID.String(),
				DayDate:     stopRow.DayDate.Time.Format("2006-01-02"),
				StartMinute: startMin,
				EndMinute:   endMin,
				Place: stopfeedback.PlaceSummary{
					PlaceID:       stopRow.PlaceID,
					NameVI:        stopRow.NameVi,
					NameEN:        stopRow.NameEn,
					IndoorOutdoor: stopRow.IndoorOutdoor,
					Available:     true,
				},
			},
			Reason:      stopfeedback.Reason(inserted.Reason),
			Reporter:    stopfeedback.Reporter{MemberID: actorID.String(), DisplayName: displayName},
			IsOwnReport: true,
			ReportedAt:  inserted.ReportedAt.Time.UTC(),
		}
		return nil
	})
	if err != nil {
		return stopfeedback.TravelerReport{}, err
	}
	return result, nil
}

func stopMinutes(dayDate time.Time, startsAt, endsAt time.Time) (int, int) {
	dayStart := time.Date(dayDate.Year(), dayDate.Month(), dayDate.Day(), 0, 0, 0, 0, stopFeedbackZone)
	startMin := int(startsAt.In(stopFeedbackZone).Sub(dayStart) / time.Minute)
	endMin := int(endsAt.In(stopFeedbackZone).Sub(dayStart) / time.Minute)
	return startMin, endMin
}
