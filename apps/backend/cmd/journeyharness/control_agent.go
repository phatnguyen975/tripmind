package main

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type agentControl struct {
	pool  *pgxpool.Pool
	dsn   string
	model *scriptedModel
	api   *restartableAPI
}

// registerAgentControlRoutes serves the control endpoints of Agent Mode
// journeys: the scripted model, and the interruptions of a run that no product
// request can cause.
func registerAgentControlRoutes(mux *http.ServeMux, pool *pgxpool.Pool, dsn string,
	model *scriptedModel, api *restartableAPI,
) {
	c := &agentControl{pool: pool, dsn: dsn, model: model, api: api}
	mux.HandleFunc("GET /agent/model", c.handleModel)
	mux.HandleFunc("POST /agent/model/turns", c.handleTurns)
	mux.HandleFunc("POST /agent/model/release", c.handleRelease)
	mux.HandleFunc("POST /agent/model/reset", c.handleReset)
	mux.HandleFunc("POST /agent/api/restart", c.handleRestart)
	// A claim is otherwise recovered only after its lease of 105 seconds.
	mux.HandleFunc("POST /agent/runs/end-claim", runControl(c.pool,
		`UPDATE agent_runs SET claim_expires_at = $2 WHERE id = $1 AND state = 'processing'`,
		func() time.Time { return time.Now().Add(-time.Second) }))
	// Vietnam keeps no daylight saving time, so a day earlier is the previous
	// Ho Chi Minh City day.
	mux.HandleFunc("POST /agent/runs/backdate", runControl(c.pool,
		`UPDATE agent_runs SET admitted_at = admitted_at - $2::interval WHERE id = $1`,
		func() string { return "24 hours" }))
	mux.HandleFunc("POST /agent/release/shortfall", c.handleShortfallRelease)
}

func (c *agentControl) handleModel(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, c.model.State())
}

func (c *agentControl) handleTurns(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Turns []scriptedTurn `json:"turns"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Turns) == 0 {
		http.Error(w, "turns must be a list of scripted turns", http.StatusBadRequest)
		return
	}
	if err := c.model.Queue(req.Turns...); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *agentControl) handleRelease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Hold string `json:"hold"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Hold == "" {
		http.Error(w, "hold is required", http.StatusBadRequest)
		return
	}
	if !c.model.Release(req.Hold) {
		http.Error(w, "no turn is held under that name", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *agentControl) handleReset(w http.ResponseWriter, _ *http.Request) {
	c.model.Reset()
	w.WriteHeader(http.StatusNoContent)
}

func (c *agentControl) handleRestart(w http.ResponseWriter, _ *http.Request) {
	if err := c.api.Restart(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// runControl applies one statement to the run that the body names.
func runControl[T any](pool *pgxpool.Pool, statement string, argument func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RunID string `json:"runId"`
		}
		var runID pgtype.UUID
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || runID.Scan(req.RunID) != nil {
			http.Error(w, "runId must be a UUID", http.StatusBadRequest)
			return
		}
		tag, err := pool.Exec(r.Context(), statement, runID, argument())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if tag.RowsAffected() == 0 {
			http.Error(w, "no such run in the required state", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleShortfallRelease activates the release with only seven eligible places.
// POST /places/restore-hcm-r1 undoes it.
func (c *agentControl) handleShortfallRelease(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := activateCopyOfHcmR1(ctx, c.pool, c.dsn, "hcm-r3", shortfallFreePlaces); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
