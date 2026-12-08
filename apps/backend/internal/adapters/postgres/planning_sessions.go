package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var _ planning.SessionStartStore = PlanningSessions{}

// PlanningSessions persists planning sessions and their events.
type PlanningSessions struct {
	Pool *pgxpool.Pool
}

// eventPlanningStarted is the kind of the event a start records.
const eventPlanningStarted = "planning_started"

// StartSession stores a new session and its planning_started event in one
// transaction. It takes the creator's account row FOR SHARE and rechecks that
// the account is still an active member, so a suspension that commits first
// denies the start. It then takes the creator's advisory lock, which orders
// concurrent starts of one creator, counts the open sessions and inserts only
// below the limit. The event carries no personal data.
func (s PlanningSessions) StartSession(ctx context.Context, session planning.NewSession) (planning.StoredSession, error) {
	creator, err := parseUUID(session.CreatorID)
	if err != nil {
		return planning.StoredSession{}, planning.ErrAccessDenied
	}
	request, err := json.Marshal(session.Request)
	if err != nil {
		return planning.StoredSession{}, fmt.Errorf("encode session request: %w", err)
	}
	draft, err := json.Marshal(session.Draft)
	if err != nil {
		return planning.StoredSession{}, fmt.Errorf("encode session draft: %w", err)
	}
	at := pgtype.Timestamptz{Time: session.At, Valid: true}
	var group pgtype.UUID
	if session.GroupID != nil {
		if group, err = parseUUID(*session.GroupID); err != nil {
			return planning.StoredSession{}, fmt.Errorf("group of the new session: %w", err)
		}
	}

	var stored planning.StoredSession
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := planningsql.New(tx)
		displayName, err := queries.LockEligibleCreator(ctx, creator)
		if errors.Is(err, pgx.ErrNoRows) {
			return planning.ErrAccessDenied
		}
		if err != nil {
			return err
		}
		if err := queries.LockOpenSessions(ctx, creator); err != nil {
			return err
		}
		open, err := queries.CountOpenPlanningSessions(ctx, creator)
		if err != nil {
			return err
		}
		if open >= int64(session.OpenLimit) {
			return planning.ErrOpenSessionLimit
		}
		id, err := queries.InsertPlanningSession(ctx, planningsql.InsertPlanningSessionParams{
			CreatorID: creator, GroupID: group, Request: request, Draft: draft, At: at,
		})
		if err != nil {
			return err
		}
		if err := queries.InsertPlanningEvent(ctx, planningsql.InsertPlanningEventParams{
			SessionID: id, SequenceNo: 1, Kind: eventPlanningStarted, OccurredAt: at,
			InputRevision: 1, DraftRevision: 1, Detail: []byte(`{}`),
		}); err != nil {
			return err
		}
		stored = planning.StoredSession{ID: id.String(), CreatorDisplayName: displayName}
		return nil
	})
	switch {
	case errors.Is(err, planning.ErrAccessDenied), errors.Is(err, planning.ErrOpenSessionLimit):
		return planning.StoredSession{}, err
	case err != nil:
		return planning.StoredSession{}, fmt.Errorf("start planning session: %w", err)
	}
	return stored, nil
}
