package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type agentControl struct {
	pool   *pgxpool.Pool
	dsn    string
	model  *scriptedModel
	api    *restartableAPI
	tokens accounts.AccessTokens
}

// registerAgentControlRoutes serves the control endpoints of Agent Mode
// journeys: the scripted model or, with a hosted model, its meter and the
// releases derived from hcm-r9, and the interruptions of a run that no product
// request can cause. Exactly one of model and meter is given.
func registerAgentControlRoutes(mux *http.ServeMux, pool *pgxpool.Pool, dsn string,
	model *scriptedModel, meter *modelMeter, api *restartableAPI, tokens accounts.AccessTokens, logs fmt.Stringer,
) {
	c := &agentControl{pool: pool, dsn: dsn, model: model, api: api, tokens: tokens}
	if model != nil {
		mux.HandleFunc("GET /agent/model", c.handleModel)
		mux.HandleFunc("GET /agent/model/key-exposure", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, model.KeyExposure(logs.String()))
		})
		mux.HandleFunc("POST /agent/model/turns", c.handleTurns)
		mux.HandleFunc("POST /agent/model/release", c.handleRelease)
		mux.HandleFunc("POST /agent/model/reset", c.handleReset)
		mux.HandleFunc("POST /agent/release/shortfall", c.handleShortfallRelease)
		mux.HandleFunc("POST /agent/release/spending", c.handleSpendingRelease)
	} else {
		registerMeterRoutes(mux, meter, logs)
		registerRealReleaseRoutes(mux, pool, dsn)
	}
	mux.HandleFunc("POST /agent/api/restart", c.handleRestart)
	mux.HandleFunc("POST /agent/tokens/expiring", c.handleExpiringToken)
	// A claim is otherwise recovered only after its lease of 105 seconds.
	mux.HandleFunc("POST /agent/runs/end-claim", rowControl(c.pool, "runId",
		`UPDATE agent_runs SET claim_expires_at = $2 WHERE id = $1 AND state = 'processing'`,
		func() []any { return []any{time.Now().Add(-time.Second)} }))
	// Vietnam keeps no daylight saving time, so a day earlier is the previous
	// Ho Chi Minh City day.
	mux.HandleFunc("POST /agent/runs/backdate", rowControl(c.pool, "runId",
		`UPDATE agent_runs SET admitted_at = admitted_at - $2::interval WHERE id = $1`,
		func() []any { return []any{"24 hours"} }))
	// A group keeps its budget and a selection keeps a traveler on every
	// product request, so these states are written here to reach the refusals of
	// a start.
	mux.HandleFunc("POST /agent/groups/clear-budget", rowControl(c.pool, "groupId",
		`UPDATE travel_groups SET budget_vnd = NULL WHERE id = $1`, nil))
	mux.HandleFunc("POST /agent/sessions/clear-participants", rowControl(c.pool, "sessionId",
		`UPDATE planning_sessions SET request = jsonb_set(request, '{participantIds}', '[]')
		 WHERE id = $1 AND state = 'open'`, nil))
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

// handleExpiringToken issues an access token of the account that expires within
// seconds. A product sign-in issues one that lasts ten minutes, too long for a
// journey to outlive.
func (c *agentControl) handleExpiringToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID      string `json:"accountId"`
		ExpiresSeconds int    `json:"expiresInSeconds"`
	}
	var id pgtype.UUID
	lifetime := func() time.Duration { return time.Duration(req.ExpiresSeconds) * time.Second }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || id.Scan(req.AccountID) != nil ||
		lifetime() <= 0 || lifetime() > accounts.AccessTokenLifetime {
		http.Error(w, "accountId and expiresInSeconds are required", http.StatusBadRequest)
		return
	}
	var version int64
	if err := c.pool.QueryRow(r.Context(), `SELECT auth_version FROM accounts WHERE id = $1`, id).Scan(&version); err != nil {
		http.Error(w, "no such account", http.StatusNotFound)
		return
	}
	token, err := expiringAccessToken(c.tokens, req.AccountID, version, time.Now(), lifetime())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"accessToken": token})
}

// expiringAccessToken signs an access token of the account that expires after
// the lifetime: a product token backdated by the rest of its ten minutes.
func expiringAccessToken(tokens accounts.AccessTokens, accountID string, version int64,
	now time.Time, lifetime time.Duration,
) (string, error) {
	return tokens.Issue(accountID, version, now.Add(lifetime-accounts.AccessTokenLifetime))
}

// rowControl applies one statement to the row that the body names in the field.
// The row's ID is the statement's first argument.
func rowControl(pool *pgxpool.Pool, field, statement string, arguments func() []any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req map[string]string
		var id pgtype.UUID
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || id.Scan(req[field]) != nil {
			http.Error(w, field+" must be a UUID", http.StatusBadRequest)
			return
		}
		values := []any{id}
		if arguments != nil {
			values = append(values, arguments()...)
		}
		tag, err := pool.Exec(r.Context(), statement, values...)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if tag.RowsAffected() == 0 {
			http.Error(w, "no such row in the required state", http.StatusNotFound)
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
	if err := activateCopyOfHcmR1(ctx, c.pool, c.dsn, "hcm-r3", shortfallFreePlaces, nil); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
