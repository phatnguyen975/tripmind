package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type planningControl struct {
	pool *pgxpool.Pool
	gate *openMeteoGate
}

// registerPlanningControlRoutes serves the control endpoints of Itinerary
// Planning journeys. They only read, never write to the captured backend log,
// and never go through the product API, so a journey can check what the API
// stored and what the product asked of Open-Meteo.
func registerPlanningControlRoutes(mux *http.ServeMux, pool *pgxpool.Pool, gate *openMeteoGate) {
	c := &planningControl{pool: pool, gate: gate}
	mux.HandleFunc("GET /planning/release-state", c.handleReleaseState)
	mux.HandleFunc("POST /planning/open-meteo-outage", c.handleOutage)
	mux.HandleFunc("GET /planning/open-meteo", c.handleOpenMeteo)
	mux.HandleFunc("GET /planning/sessions/state", c.handleSessionState)
	mux.HandleFunc("GET /planning/schedules/state", c.handleScheduleState)
	mux.HandleFunc("POST /planning/checked-option-price", c.handleCheckedOptionPrice)
}

type calendarState struct {
	Version string `json:"version"`
	Year    int    `json:"year"`
	Active  bool   `json:"active"`
}

// handleReleaseState reports the active checked release, the applied
// migrations and the published holiday calendars.
func (c *planningControl) handleReleaseState(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var active *string
	err := c.pool.QueryRow(ctx, `SELECT version FROM checked_releases WHERE is_active`).Scan(&active)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	migrationRows, err := c.pool.Query(ctx, `SELECT version_id FROM goose_db_version WHERE is_applied AND version_id > 0 ORDER BY version_id`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	migrations, err := pgx.CollectRows(migrationRows, pgx.RowTo[int64])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	calendarRows, err := c.pool.Query(ctx, `SELECT version, calendar_year, is_active FROM holiday_calendar_releases ORDER BY calendar_year, version`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	calendars, err := pgx.CollectRows(calendarRows, func(row pgx.CollectableRow) (calendarState, error) {
		var s calendarState
		err := row.Scan(&s.Version, &s.Year, &s.Active)
		return s, err
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"activeRelease":     active,
		"appliedMigrations": migrations,
		"calendars":         calendars,
	})
}

// handleOutage switches the simulated Open-Meteo outage.
func (c *planningControl) handleOutage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
		http.Error(w, "enabled must be true or false", http.StatusBadRequest)
		return
	}
	c.gate.SetOutage(*req.Enabled)
	w.WriteHeader(http.StatusNoContent)
}

// handleOpenMeteo reports the outage switch, the cells the product may still
// serve from its cache and every Open-Meteo request it made.
func (c *planningControl) handleOpenMeteo(w http.ResponseWriter, _ *http.Request) {
	requests := c.gate.Requests()
	if requests == nil {
		requests = []forecastRequest{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"outage":      c.gate.Outage(),
		"cachedCells": c.gate.CachedCells(),
		"requests":    requests,
	})
}

type planningEvent struct {
	SequenceNo int64 `json:"sequenceNo"`
	// Mode is the mode of the session, which its events do not store.
	Mode          string          `json:"mode"`
	Kind          string          `json:"kind"`
	OccurredAt    time.Time       `json:"occurredAt"`
	InputRevision int64           `json:"inputRevision"`
	DraftRevision int64           `json:"draftRevision"`
	Detail        json.RawMessage `json:"detail"`
}

type sessionRow struct {
	SessionID     string          `json:"sessionId"`
	CreatorID     string          `json:"creatorId"`
	GroupID       *string         `json:"groupId"`
	Mode          string          `json:"mode"`
	State         string          `json:"state"`
	InputRevision int64           `json:"inputRevision"`
	DraftRevision int64           `json:"draftRevision"`
	Request       json.RawMessage `json:"request"`
	Draft         json.RawMessage `json:"draft"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

type participantRow struct {
	AccountID         string `json:"accountId"`
	PersonalCapVND    *int64 `json:"personalCapVnd"`
	EstimatedSpendVND int64  `json:"estimatedSpendVnd"`
}

type stopRow struct {
	StopID   string    `json:"stopId"`
	DayDate  string    `json:"dayDate"`
	Position int       `json:"position"`
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
	PlaceID  string    `json:"placeId"`
}

type revisionRow struct {
	RevisionNo     int64           `json:"revisionNo"`
	AcceptedBy     string          `json:"acceptedBy"`
	AcceptedAt     time.Time       `json:"acceptedAt"`
	ReleaseVersion string          `json:"releaseVersion"`
	OriginPlaceID  string          `json:"originPlaceId"`
	StartDate      string          `json:"startDate"`
	EndDate        string          `json:"endDate"`
	BudgetVND      int64           `json:"budgetVnd"`
	Warnings       json.RawMessage `json:"warnings"`
	// The Agent run that supplied the schedule's material, which no API
	// response carries.
	OriginatingRunID *string          `json:"originatingRunId"`
	Participants     []participantRow `json:"participants"`
	Stops            []stopRow        `json:"stops"`
}

type scheduleRow struct {
	ScheduleID        string        `json:"scheduleId"`
	CreatorID         string        `json:"creatorId"`
	GroupID           *string       `json:"groupId"`
	Mode              string        `json:"mode"`
	CurrentRevisionNo int64         `json:"currentRevisionNo"`
	CreatedAt         time.Time     `json:"createdAt"`
	UpdatedAt         time.Time     `json:"updatedAt"`
	Revisions         []revisionRow `json:"revisions"`
}

type agentRunRow struct {
	RunID             string    `json:"runId"`
	Stage             string    `json:"stage"`
	State             string    `json:"state"`
	Outcome           *string   `json:"outcome"`
	ToolAttempts      int       `json:"toolAttempts"`
	RepairRounds      int       `json:"repairRounds"`
	ProcessingMs      int       `json:"processingMs"`
	InputRevision     int64     `json:"inputRevision"`
	SelectionRevision *int64    `json:"selectionRevision"`
	AdmittedAt        time.Time `json:"admittedAt"`
}

// planningState is what the control endpoints return for a session: its row,
// the schedules saved from it with their participants, the number of schedules
// and stored Save replay mappings, and its planning_events in order. It is read
// straight from PostgreSQL and is not a product response: it includes personal
// caps, which no member-facing response may.
type planningState struct {
	Session sessionRow `json:"session"`
	// Runs are the session's Agent runs by admission.
	Runs             []agentRunRow   `json:"runs"`
	ScheduleCount    int             `json:"scheduleCount"`
	SaveRequestCount int             `json:"saveRequestCount"`
	Schedules        []scheduleRow   `json:"schedules"`
	Events           []planningEvent `json:"events"`
}

// handleSessionState returns the persisted state of one planning session.
func (c *planningControl) handleSessionState(w http.ResponseWriter, r *http.Request) {
	var sessionID pgtype.UUID
	if err := sessionID.Scan(r.URL.Query().Get("sessionId")); err != nil {
		http.Error(w, "sessionId must be a UUID", http.StatusBadRequest)
		return
	}
	c.writeState(w, r.Context(), sessionID)
}

// handleScheduleState returns the persisted state of the session a schedule
// was saved from, which holds the schedule.
func (c *planningControl) handleScheduleState(w http.ResponseWriter, r *http.Request) {
	var scheduleID pgtype.UUID
	if err := scheduleID.Scan(r.URL.Query().Get("scheduleId")); err != nil {
		http.Error(w, "scheduleId must be a UUID", http.StatusBadRequest)
		return
	}
	var sessionID pgtype.UUID
	err := c.pool.QueryRow(r.Context(), `SELECT session_id FROM schedules WHERE id = $1`, scheduleID).Scan(&sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "schedule not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	c.writeState(w, r.Context(), sessionID)
}

func (c *planningControl) writeState(w http.ResponseWriter, ctx context.Context, sessionID pgtype.UUID) {
	state, err := loadPlanningState(ctx, c.pool, sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "planning session not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func loadPlanningState(ctx context.Context, pool *pgxpool.Pool, sessionID pgtype.UUID) (planningState, error) {
	var state planningState
	err := pool.QueryRow(ctx, `
		SELECT id::text, creator_id::text, group_id::text, mode, state, input_revision, draft_revision,
		       request, draft, created_at, updated_at
		FROM planning_sessions WHERE id = $1
	`, sessionID).Scan(&state.Session.SessionID, &state.Session.CreatorID, &state.Session.GroupID, &state.Session.Mode,
		&state.Session.State, &state.Session.InputRevision, &state.Session.DraftRevision, &state.Session.Request,
		&state.Session.Draft, &state.Session.CreatedAt, &state.Session.UpdatedAt)
	if err != nil {
		return state, err
	}

	runRows, err := pool.Query(ctx, `
		SELECT id::text, stage, state, NULLIF(outcome_code, ''), tool_attempt_count, repair_rounds_used,
		       processing_ms, input_revision, selection_revision, admitted_at
		FROM agent_runs WHERE session_id = $1 ORDER BY admitted_at, id
	`, sessionID)
	if err != nil {
		return state, err
	}
	state.Runs, err = pgx.CollectRows(runRows, func(row pgx.CollectableRow) (agentRunRow, error) {
		var r agentRunRow
		err := row.Scan(&r.RunID, &r.Stage, &r.State, &r.Outcome, &r.ToolAttempts, &r.RepairRounds,
			&r.ProcessingMs, &r.InputRevision, &r.SelectionRevision, &r.AdmittedAt)
		return r, err
	})
	if err != nil {
		return state, err
	}

	scheduleRows, err := pool.Query(ctx, `
		SELECT id::text, creator_id::text, group_id::text, mode, current_revision_no, created_at, updated_at
		FROM schedules WHERE session_id = $1 ORDER BY created_at, id
	`, sessionID)
	if err != nil {
		return state, err
	}
	state.Schedules, err = pgx.CollectRows(scheduleRows, func(row pgx.CollectableRow) (scheduleRow, error) {
		var s scheduleRow
		err := row.Scan(&s.ScheduleID, &s.CreatorID, &s.GroupID, &s.Mode, &s.CurrentRevisionNo, &s.CreatedAt, &s.UpdatedAt)
		return s, err
	})
	if err != nil {
		return state, err
	}
	state.ScheduleCount = len(state.Schedules)
	for i := range state.Schedules {
		if state.Schedules[i].Revisions, err = loadRevisions(ctx, pool, state.Schedules[i].ScheduleID); err != nil {
			return state, err
		}
	}

	// A Save replay mapping carries no session, so it is counted through its schedule.
	err = pool.QueryRow(ctx, `
		SELECT count(*)::int FROM schedule_save_requests q JOIN schedules s ON s.id = q.schedule_id WHERE s.session_id = $1
	`, sessionID).Scan(&state.SaveRequestCount)
	if err != nil {
		return state, err
	}

	eventRows, err := pool.Query(ctx, `
		SELECT sequence_no, kind, occurred_at, input_revision, draft_revision, detail
		FROM planning_events WHERE session_id = $1 ORDER BY sequence_no
	`, sessionID)
	if err != nil {
		return state, err
	}
	state.Events, err = pgx.CollectRows(eventRows, func(row pgx.CollectableRow) (planningEvent, error) {
		e := planningEvent{Mode: state.Session.Mode}
		err := row.Scan(&e.SequenceNo, &e.Kind, &e.OccurredAt, &e.InputRevision, &e.DraftRevision, &e.Detail)
		return e, err
	})
	return state, err
}

func loadRevisions(ctx context.Context, pool *pgxpool.Pool, scheduleID string) ([]revisionRow, error) {
	rows, err := pool.Query(ctx, `
		SELECT r.revision_no, r.accepted_by::text, r.accepted_at, c.version, r.origin_place_id,
		       r.start_date::text, r.end_date::text, r.budget_vnd, r.warnings, r.originating_run_id::text
		FROM schedule_revisions r JOIN checked_releases c ON c.id = r.checked_release_id
		WHERE r.schedule_id = $1 ORDER BY r.revision_no
	`, scheduleID)
	if err != nil {
		return nil, err
	}
	revisions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (revisionRow, error) {
		var r revisionRow
		err := row.Scan(&r.RevisionNo, &r.AcceptedBy, &r.AcceptedAt, &r.ReleaseVersion, &r.OriginPlaceID,
			&r.StartDate, &r.EndDate, &r.BudgetVND, &r.Warnings, &r.OriginatingRunID)
		return r, err
	})
	if err != nil {
		return nil, err
	}
	for i := range revisions {
		participants, err := pool.Query(ctx, `
			SELECT account_id::text, personal_cap_vnd, estimated_spend_vnd
			FROM schedule_participants WHERE schedule_id = $1 AND revision_no = $2 ORDER BY account_id
		`, scheduleID, revisions[i].RevisionNo)
		if err != nil {
			return nil, err
		}
		revisions[i].Participants, err = pgx.CollectRows(participants, func(row pgx.CollectableRow) (participantRow, error) {
			var p participantRow
			err := row.Scan(&p.AccountID, &p.PersonalCapVND, &p.EstimatedSpendVND)
			return p, err
		})
		if err != nil {
			return nil, err
		}
		stops, err := pool.Query(ctx, `
			SELECT stop_id::text, day_date::text, position, starts_at, ends_at, place_id
			FROM schedule_stops WHERE schedule_id = $1 AND revision_no = $2 ORDER BY day_date, position
		`, scheduleID, revisions[i].RevisionNo)
		if err != nil {
			return nil, err
		}
		revisions[i].Stops, err = pgx.CollectRows(stops, func(row pgx.CollectableRow) (stopRow, error) {
			var s stopRow
			err := row.Scan(&s.StopID, &s.DayDate, &s.Position, &s.StartsAt, &s.EndsAt, &s.PlaceID)
			return s, err
		})
		if err != nil {
			return nil, err
		}
	}
	return revisions, nil
}

// handleCheckedOptionPrice updates a checked option's price in the active
// checked release so journeys can exercise mid-flight estimate changes (AC-010).
func (c *planningControl) handleCheckedOptionPrice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PlaceID  string `json:"placeId"`
		OptionID string `json:"optionId"`
		PriceVND *int64 `json:"priceVnd"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil ||
		req.PlaceID == "" || req.OptionID == "" || req.PriceVND == nil || *req.PriceVND < 0 {
		http.Error(w, "placeId, optionId, and non-negative priceVnd are required", http.StatusBadRequest)
		return
	}
	tag, err := c.pool.Exec(r.Context(), `
		UPDATE checked_place_options o
		SET price_vnd = $3
		FROM checked_releases r
		WHERE o.release_id = r.id
		  AND r.is_active
		  AND o.place_id = $1
		  AND o.option_id = $2
	`, req.PlaceID, req.OptionID, *req.PriceVND)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if tag.RowsAffected() == 0 {
		http.Error(w, "active checked option not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
