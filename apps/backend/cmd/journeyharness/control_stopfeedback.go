package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

// The controls below set up stop report journeys that no product operation
// can reach: a trip that is already over, and a member who left a group.

const maxBackdateDays = 3650

type stopFeedbackControl struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func registerStopFeedbackControlRoutes(mux *http.ServeMux, pool *pgxpool.Pool, now func() time.Time) {
	c := &stopFeedbackControl{pool: pool, now: now}
	mux.HandleFunc("POST /stop-feedback/schedules/backdate", c.handleBackdate)
	mux.HandleFunc("POST /groups/remove-member", c.handleRemoveMember)
}

// decodeControlRequest reads one JSON object that has only known fields.
func decodeControlRequest(r *http.Request, into any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(into)
}

type backdatedSchedule struct {
	ScheduleID string `json:"scheduleId"`
	StartDate  string `json:"startDate"`
	EndDate    string `json:"endDate"`
}

// handleBackdate moves the trip of a schedule's current revision so that its
// last date is the given number of days before today in Vietnam. Times of day
// are unchanged. Earlier revisions and other schedules are left as they are.
func (c *stopFeedbackControl) handleBackdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ScheduleID string `json:"scheduleId"`
		Days       int    `json:"days"`
	}
	var scheduleID pgtype.UUID
	if err := decodeControlRequest(r, &req); err != nil ||
		scheduleID.Scan(req.ScheduleID) != nil || req.Days < 1 || req.Days > maxBackdateDays {
		http.Error(w, "scheduleId must be a UUID and days between 1 and 3650", http.StatusBadRequest)
		return
	}
	moved, err := c.backdate(r.Context(), scheduleID, req.Days)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "schedule not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	moved.ScheduleID = req.ScheduleID
	writeJSON(w, http.StatusOK, moved)
}

func (c *stopFeedbackControl) backdate(ctx context.Context, scheduleID pgtype.UUID, days int) (backdatedSchedule, error) {
	var moved backdatedSchedule
	year, month, day := c.now().In(time.FixedZone("Asia/Ho_Chi_Minh", 7*60*60)).Date()
	lastDate := time.Date(year, month, day-days, 0, 0, 0, 0, time.UTC)

	err := pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		var revision int64
		var shift int
		if err := tx.QueryRow(ctx, `
			SELECT r.revision_no, $2::date - r.end_date
			FROM schedules s
			JOIN schedule_revisions r ON r.schedule_id = s.id AND r.revision_no = s.current_revision_no
			WHERE s.id = $1
			FOR UPDATE OF s
		`, scheduleID, lastDate).Scan(&revision, &shift); err != nil {
			return err
		}

		// One stop per date and position is checked row by row, so the stops
		// are first moved to positions that none of them holds.
		if _, err := tx.Exec(ctx, `
			UPDATE schedule_stops SET position = position + 1000000
			WHERE schedule_id = $1 AND revision_no = $2
		`, scheduleID, revision); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE schedule_stops
			SET position = position - 1000000,
			    day_date = day_date + $3::int,
			    starts_at = starts_at + make_interval(days => $3::int),
			    ends_at = ends_at + make_interval(days => $3::int)
			WHERE schedule_id = $1 AND revision_no = $2
		`, scheduleID, revision, shift); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			UPDATE schedule_revisions
			SET start_date = start_date + $3::int,
			    end_date = end_date + $3::int,
			    day_windows = (
			        SELECT jsonb_agg(
			            jsonb_set(d.day, '{date}', to_jsonb((d.day->>'date')::date + $3::int))
			            ORDER BY d.n)
			        FROM jsonb_array_elements(day_windows) WITH ORDINALITY AS d(day, n)),
			    warnings = COALESCE((
			        SELECT jsonb_agg(
			            d.warning
			            || jsonb_build_object('date', (d.warning->>'date')::date + $3::int)
			            || jsonb_build_object('civilDate', (d.warning->>'civilDate')::date + $3::int)
			            ORDER BY d.n)
			        FROM jsonb_array_elements(warnings) WITH ORDINALITY AS d(warning, n)), '[]')
			WHERE schedule_id = $1 AND revision_no = $2
			RETURNING start_date::text, end_date::text
		`, scheduleID, revision, shift).Scan(&moved.StartDate, &moved.EndDate)
	})
	return moved, err
}

// handleRemoveMember deletes one membership. The organizer keeps theirs: a
// group cannot exist without it.
func (c *stopFeedbackControl) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GroupID string `json:"groupId"`
		Email   string `json:"email"`
	}
	var groupID pgtype.UUID
	if err := decodeControlRequest(r, &req); err != nil ||
		groupID.Scan(req.GroupID) != nil || strings.TrimSpace(req.Email) == "" {
		http.Error(w, "groupId must be a UUID and email is required", http.StatusBadRequest)
		return
	}
	ctx := r.Context()

	var accountID pgtype.UUID
	var organizer bool
	err := c.pool.QueryRow(ctx, `
		SELECT m.account_id, m.account_id = g.organizer_account_id
		FROM group_memberships m
		JOIN accounts a ON a.id = m.account_id
		JOIN travel_groups g ON g.id = m.group_id
		WHERE m.group_id = $1 AND a.email = $2
	`, groupID, accounts.CanonicalEmail(req.Email)).Scan(&accountID, &organizer)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "membership not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if organizer {
		http.Error(w, "the organizer cannot be removed", http.StatusConflict)
		return
	}
	if _, err := c.pool.Exec(ctx, `
		DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2
	`, groupID, accountID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
