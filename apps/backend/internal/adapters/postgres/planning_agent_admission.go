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

type PlanningAgentAdmissions struct {
	Pool *pgxpool.Pool
}

// AdmitAgentRun commits one new proposal, replacing work only in this
// workspace. The preliminary read supplies lock scopes, not admission facts.
func (a PlanningAgentAdmissions) AdmitAgentRun(ctx context.Context, command planning.AgentAdmissionCommand) (string, error) {
	sessionStore := PlanningSessions{Pool: a.Pool, AgentModeEnabled: true}
	before, err := sessionStore.FindSession(ctx, command.ActorID, command.Request.SessionID)
	if err != nil {
		return "", err
	}
	session, err := parseUUID(before.ID)
	if err != nil {
		return "", err
	}
	actor, err := parseUUID(command.ActorID)
	if err != nil {
		return "", err
	}
	var committed pgtype.UUID
	err = pgx.BeginTxFunc(ctx, a.Pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := planningsql.New(tx)
		pins, publicationErr := LockAgentAdmissionPublications(ctx, tx, before.Request, command.AdmittedAt)
		if publicationErr != nil && !errors.Is(publicationErr, planning.ErrReleaseUnavailable) &&
			!errors.Is(publicationErr, planning.ErrAgentTripInputs) {
			return publicationErr
		}
		party, err := LockAgentAdmissionParty(ctx, tx, before)
		if err != nil {
			return err
		}
		if err := q.LockAgentPendingCapacity(ctx); err != nil {
			return err
		}
		if _, err := q.LockPlanningSession(ctx, planningsql.LockPlanningSessionParams{SessionID: session, CreatorID: actor}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return planning.ErrSessionNotFound
			}
			return err
		}

		current, err := sessionStore.find(ctx, q, command.ActorID, before.ID)
		if err != nil {
			return err
		}
		bound, err := q.HasAgentStartKey(ctx, planningsql.HasAgentStartKeyParams{
			ActorID: actor, StartKey: command.Request.IdempotencyKey,
		})
		if err != nil {
			return err
		}
		if bound {
			return planning.ErrAgentStartKeyBound
		}
		if current.State != planning.StateOpen {
			return &planning.SessionClosedError{State: current.State, ScheduleID: current.ScheduleID}
		}
		if current.Mode != planning.AgentMode {
			return planning.ErrAgentModeRequired
		}
		if current.InputRevision != before.InputRevision || current.InputRevision != command.Request.InputRevision {
			return planning.ErrRevisionStale
		}
		if publicationErr != nil {
			return publicationErr
		}
		snapshot, err := planning.BuildAgentAdmissionSnapshot(planning.AgentAdmissionSource{
			Session: current, Party: party, Publications: pins, InputRevision: command.Request.InputRevision,
			Language: command.Request.Language, ProfileVersion: command.ProfileVersion, AdmittedAt: command.AdmittedAt,
		})
		if err != nil {
			return err
		}
		pending, err := q.CountPendingAgentRuns(ctx, int64(command.PendingLimit))
		if err != nil {
			return err
		}
		if pending >= int64(command.PendingLimit) {
			return planning.ErrAgentQueueFull
		}
		committed, err = queueAgentRun(ctx, q, command, snapshot, pins, actor, session)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("admit Agent run: %w", err)
	}
	return committed.String(), nil
}

func queueAgentRun(ctx context.Context, q *planningsql.Queries, command planning.AgentAdmissionCommand, snapshot planning.AgentAdmissionSnapshot, pins planning.AgentPublicationPins, actor, session pgtype.UUID) (pgtype.UUID, error) {
	var none pgtype.UUID
	inputs, err := json.Marshal(snapshot)
	if err != nil {
		return none, err
	}
	release, err := parseUUID(pins.CheckedReleaseID)
	if err != nil {
		return none, err
	}
	at := pgtype.Timestamptz{Time: snapshot.AdmittedAt, Valid: true}
	run, err := q.InsertQueuedAgentRun(ctx, planningsql.InsertQueuedAgentRunParams{
		SessionID: session, ActorID: actor, StartKey: command.Request.IdempotencyKey, StartDigest: command.Digest[:],
		InputRevision: snapshot.InputRevision, InputSnapshot: inputs, CheckedReleaseID: release,
		ModelProfileVersion: snapshot.ProfileVersion, AdmittedAt: at,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return none, planning.ErrAgentStartKeyBound
	}
	if err != nil {
		return none, err
	}
	for _, pin := range pins.Calendars {
		calendar, err := parseUUID(pin.ReleaseID)
		if err != nil {
			return none, err
		}
		if err := q.InsertAgentRunCalendarPin(ctx, planningsql.InsertAgentRunCalendarPinParams{
			RunID: run, CalendarReleaseID: calendar, CalendarYear: int32(pin.Year),
		}); err != nil {
			return none, err
		}
	}
	if err := q.InsertAgentRunInitialProgress(ctx, planningsql.InsertAgentRunInitialProgressParams{
		RunID: run, RecordedAt: at,
	}); err != nil {
		return none, err
	}
	staleRuns, err := q.LockSupersededAgentRuns(ctx, planningsql.LockSupersededAgentRunsParams{
		SessionID: session, NewRunID: run,
	})
	if err != nil {
		return none, err
	}
	if len(staleRuns) != 0 {
		if err := q.SupersedeAgentRuns(ctx, planningsql.SupersedeAgentRunsParams{RunIds: staleRuns, FinishedAt: at}); err != nil {
			return none, err
		}
	}
	updated, err := q.SetCurrentAgentRun(ctx, planningsql.SetCurrentAgentRunParams{SessionID: session, RunID: run})
	if err != nil {
		return none, err
	}
	if updated != 1 {
		return none, errors.New("agent admission did not update its locked workspace")
	}
	return run, nil
}
