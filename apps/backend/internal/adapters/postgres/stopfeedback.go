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

// ListMyStopReports returns one keyset-paginated page of the actor's own reports
// on currently accessible schedules.
func (s StopFeedback) ListMyStopReports(ctx context.Context, params stopfeedback.ListMyReportsParams) (stopfeedback.ReportPage, error) {
	actorID, err := parseUUID(params.Actor.AccountID)
	if err != nil {
		return stopfeedback.ReportPage{}, fmt.Errorf("parse actor id: %w", err)
	}
	var reason *string
	if params.Reason != nil {
		r := string(*params.Reason)
		reason = &r
	}
	cursorTime, cursorID, err := parseReportCursor(params.After)
	if err != nil {
		return stopfeedback.ReportPage{}, err
	}

	rows, err := stopfeedbacksql.New(s.Pool).ListMyStopReports(ctx, stopfeedbacksql.ListMyStopReportsParams{
		ActorID:          actorID,
		Reason:           reason,
		CursorReportedAt: cursorTime,
		CursorReportID:   cursorID,
		PageLimit:        int32(params.Limit + 1),
	})
	if err != nil {
		return stopfeedback.ReportPage{}, fmt.Errorf("list my stop reports: %w", err)
	}
	items := make([]stopfeedback.TravelerReport, len(rows))
	for i, row := range rows {
		items[i] = mapReportProjection(
			actorID, row.ID, row.ReporterID, row.ScheduleID, row.RevisionNo, row.StopID,
			row.Reason, row.ReportedAt, row.CurrentRevisionNo, row.Mode, row.GroupID, row.GroupName,
			row.DayDate, row.StartsAt, row.EndsAt, row.PlaceID, row.NameVi, row.NameEn, row.IndoorOutdoor,
			row.ReporterDisplayName,
		)
	}
	return stopfeedback.ReportPage{Items: items}, nil
}

// ListScheduleStopReports returns one keyset-paginated page of reports for an
// accessible saved schedule across all its accepted revisions.
func (s StopFeedback) ListScheduleStopReports(ctx context.Context, params stopfeedback.ListScheduleReportsParams) (stopfeedback.ReportPage, error) {
	actorID, err := parseUUID(params.Actor.AccountID)
	if err != nil {
		return stopfeedback.ReportPage{}, fmt.Errorf("parse actor id: %w", err)
	}
	scheduleID, err := parseUUID(params.ScheduleID)
	if err != nil {
		return stopfeedback.ReportPage{}, stopfeedback.ErrScheduleNotFound
	}
	q := stopfeedbacksql.New(s.Pool)
	hasAccess, err := q.CheckScheduleReadAccess(ctx, stopfeedbacksql.CheckScheduleReadAccessParams{
		ActorID:    actorID,
		ScheduleID: scheduleID,
	})
	if err != nil {
		return stopfeedback.ReportPage{}, fmt.Errorf("check schedule access: %w", err)
	}
	if !hasAccess {
		return stopfeedback.ReportPage{}, stopfeedback.ErrScheduleNotFound
	}

	var reason *string
	if params.Reason != nil {
		r := string(*params.Reason)
		reason = &r
	}
	var stopID pgtype.UUID
	if params.StopID != nil {
		parsed, err := parseUUID(*params.StopID)
		if err != nil {
			return stopfeedback.ReportPage{}, stopfeedback.ErrInvalidQuery
		}
		stopID = parsed
	}
	cursorTime, cursorID, err := parseReportCursor(params.After)
	if err != nil {
		return stopfeedback.ReportPage{}, err
	}

	rows, err := q.ListScheduleStopReports(ctx, stopfeedbacksql.ListScheduleStopReportsParams{
		ScheduleID:       scheduleID,
		Reason:           reason,
		StopID:           stopID,
		RevisionNo:       params.Revision,
		CursorReportedAt: cursorTime,
		CursorReportID:   cursorID,
		PageLimit:        int32(params.Limit + 1),
	})
	if err != nil {
		return stopfeedback.ReportPage{}, fmt.Errorf("list schedule stop reports: %w", err)
	}
	items := make([]stopfeedback.TravelerReport, len(rows))
	for i, row := range rows {
		items[i] = mapReportProjection(
			actorID, row.ID, row.ReporterID, row.ScheduleID, row.RevisionNo, row.StopID,
			row.Reason, row.ReportedAt, row.CurrentRevisionNo, row.Mode, row.GroupID, row.GroupName,
			row.DayDate, row.StartsAt, row.EndsAt, row.PlaceID, row.NameVi, row.NameEn, row.IndoorOutdoor,
			row.ReporterDisplayName,
		)
	}
	return stopfeedback.ReportPage{Items: items}, nil
}

// ListAdminStopReports returns one keyset-paginated page of stop reports across
// all schedules for administrator inspection.
func (s StopFeedback) ListAdminStopReports(ctx context.Context, params stopfeedback.ListAdminReportsParams) (stopfeedback.AdminReportPage, error) {
	var reason *string
	if params.Reason != nil {
		r := string(*params.Reason)
		reason = &r
	}
	scheduleID, err := parseOptionalUUID(params.ScheduleID)
	if err != nil {
		return stopfeedback.AdminReportPage{}, stopfeedback.ErrInvalidQuery
	}
	runID, err := parseOptionalUUID(params.RunID)
	if err != nil {
		return stopfeedback.AdminReportPage{}, stopfeedback.ErrInvalidQuery
	}
	cursorTime, cursorID, err := parseReportCursor(params.After)
	if err != nil {
		return stopfeedback.AdminReportPage{}, err
	}

	q := stopfeedbacksql.New(s.Pool)
	rows, err := q.ListAdminStopReports(ctx, stopfeedbacksql.ListAdminStopReportsParams{
		Reason:           reason,
		Mode:             params.Mode,
		ScheduleID:       scheduleID,
		RunID:            runID,
		CursorReportedAt: cursorTime,
		CursorReportID:   cursorID,
		PageLimit:        int32(params.Limit + 1),
	})
	if err != nil {
		return stopfeedback.AdminReportPage{}, fmt.Errorf("list admin stop reports: %w", err)
	}
	items := make([]stopfeedback.AdminReportSummary, len(rows))
	for i, row := range rows {
		items[i] = mapAdminReportSummary(row)
	}
	return stopfeedback.AdminReportPage{Items: items}, nil
}

func parseOptionalUUID(raw *string) (pgtype.UUID, error) {
	if raw == nil {
		return pgtype.UUID{}, nil
	}
	return parseUUID(*raw)
}

func mapAdminReportSummary(row stopfeedbacksql.ListAdminStopReportsRow) stopfeedback.AdminReportSummary {
	scope, groupRef := mapGroupRef(row.GroupID, row.GroupName)
	var originatingRunID *string
	if row.OriginatingRunID.Valid {
		v := row.OriginatingRunID.String()
		originatingRunID = &v
	}
	return stopfeedback.AdminReportSummary{
		ReportID:          row.ID.String(),
		ScheduleID:        row.ScheduleID.String(),
		Revision:          row.RevisionNo,
		IsCurrentRevision: row.RevisionNo == row.CurrentRevisionNo,
		Mode:              row.Mode,
		Scope:             scope,
		Group:             groupRef,
		Stop: mapReportedStop(
			row.StopID, row.DayDate, row.StartsAt, row.EndsAt,
			row.PlaceID, row.NameVi, row.NameEn, row.IndoorOutdoor,
		),
		Reason:           stopfeedback.Reason(row.Reason),
		Reporter:         stopfeedback.AdminReporter{AccountID: row.ReporterID.String(), DisplayName: row.ReporterDisplayName},
		ReportedAt:       row.ReportedAt.Time.UTC(),
		OriginatingRunID: originatingRunID,
	}
}

func mapGroupRef(groupID pgtype.UUID, groupName *string) (string, *stopfeedback.GroupRef) {
	if !groupID.Valid {
		return "individual", nil
	}
	name := ""
	if groupName != nil {
		name = *groupName
	}
	return "group", &stopfeedback.GroupRef{
		GroupID: groupID.String(),
		Name:    name,
	}
}

func mapReportedStop(
	stopID pgtype.UUID,
	dayDate pgtype.Date,
	startsAt, endsAt pgtype.Timestamptz,
	placeID, nameVI string,
	nameEN *string,
	indoorOutdoor string,
) stopfeedback.ReportedStop {
	startMin, endMin := stopMinutes(dayDate.Time, startsAt.Time, endsAt.Time)
	return stopfeedback.ReportedStop{
		StopID:      stopID.String(),
		DayDate:     dayDate.Time.Format("2006-01-02"),
		StartMinute: startMin,
		EndMinute:   endMin,
		Place: stopfeedback.PlaceSummary{
			PlaceID:       placeID,
			NameVI:        nameVI,
			NameEN:        nameEN,
			IndoorOutdoor: indoorOutdoor,
			Available:     true,
		},
	}
}

func parseReportCursor(after *stopfeedback.ReportCursor) (pgtype.Timestamptz, pgtype.UUID, error) {
	if after == nil {
		return pgtype.Timestamptz{}, pgtype.UUID{}, nil
	}
	id, err := parseUUID(after.ReportID)
	if err != nil {
		return pgtype.Timestamptz{}, pgtype.UUID{}, stopfeedback.ErrInvalidQuery
	}
	return pgtype.Timestamptz{Time: after.ReportedAt.UTC(), Valid: true}, id, nil
}

func mapReportProjection(
	actorID, id, reporterID, scheduleID pgtype.UUID,
	revisionNo int64,
	stopID pgtype.UUID,
	reason string,
	reportedAt pgtype.Timestamptz,
	currentRevisionNo int64,
	mode string,
	groupID pgtype.UUID,
	groupName *string,
	dayDate pgtype.Date,
	startsAt, endsAt pgtype.Timestamptz,
	placeID, nameVI string,
	nameEN *string,
	indoorOutdoor string,
	reporterDisplayName string,
) stopfeedback.TravelerReport {
	scope, groupRef := mapGroupRef(groupID, groupName)
	return stopfeedback.TravelerReport{
		ReportID:          id.String(),
		ScheduleID:        scheduleID.String(),
		Revision:          revisionNo,
		IsCurrentRevision: revisionNo == currentRevisionNo,
		Mode:              mode,
		Scope:             scope,
		Group:             groupRef,
		Stop:              mapReportedStop(stopID, dayDate, startsAt, endsAt, placeID, nameVI, nameEN, indoorOutdoor),
		Reason:            stopfeedback.Reason(reason),
		Reporter:          stopfeedback.Reporter{MemberID: reporterID.String(), DisplayName: reporterDisplayName},
		IsOwnReport:       reporterID == actorID,
		ReportedAt:        reportedAt.Time.UTC(),
	}
}
