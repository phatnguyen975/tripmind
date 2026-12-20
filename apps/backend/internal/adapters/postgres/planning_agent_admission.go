package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type PlanningAgentAdmissions struct {
	Pool *pgxpool.Pool
	// AfterCommit can observe a committed write and report a lost acknowledgement.
	AfterCommit func() error
	// OnAgentRunCancelled receives the evidence of each run that a committed
	// start supersedes.
	OnAgentRunCancelled func(context.Context, planning.AgentRunEvidence)
}

var errAgentReceiptRace = errors.New("agent start receipt was concurrently inserted")

// AdmitAgentRun commits one new proposal, replacing work only in this
// workspace. The preliminary read supplies lock scopes, not admission facts.
func (a PlanningAgentAdmissions) AdmitAgentRun(ctx context.Context, command planning.AgentAdmissionCommand) (planning.AgentAdmissionResult, error) {
	recoverOnly := false
	var uncertain error
	for attempt := 0; ; attempt++ {
		result, committing, err := a.admitOnce(ctx, command, recoverOnly)
		if err == nil {
			return result, nil
		}
		if recoverOnly && errors.Is(err, pgx.ErrNoRows) {
			return planning.AgentAdmissionResult{}, uncertain
		}
		if errors.Is(err, errAgentReceiptRace) {
			recoverOnly, uncertain = true, err
			continue
		}
		if !recoverOnly && committing && ambiguousAgentCommit(err) && ctx.Err() == nil {
			recoverOnly, uncertain = true, err
			continue
		}
		if attempt < maxTransientRetries && retryable(err) && ctx.Err() == nil {
			continue
		}
		return planning.AgentAdmissionResult{}, fmt.Errorf("admit Agent run: %w", err)
	}
}

func ambiguousAgentCommit(err error) bool {
	var serverError *pgconn.PgError
	return !errors.As(err, &serverError) && !errors.Is(err, pgx.ErrTxCommitRollback)
}

func (a PlanningAgentAdmissions) admitOnce(ctx context.Context, command planning.AgentAdmissionCommand, recoverOnly bool) (planning.AgentAdmissionResult, bool, error) {
	sessionStore := PlanningSessions{Pool: a.Pool, AgentModeEnabled: true}
	before, err := sessionStore.FindSession(ctx, command.ActorID, command.Request.SessionID)
	if err != nil {
		return planning.AgentAdmissionResult{}, false, err
	}
	session, err := parseUUID(before.ID)
	if err != nil {
		return planning.AgentAdmissionResult{}, false, err
	}
	actor, err := parseUUID(command.ActorID)
	if err != nil {
		return planning.AgentAdmissionResult{}, false, err
	}
	var result planning.AgentAdmissionResult
	var committing bool
	var cancelled []planning.AgentRunEvidence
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
		receipt, err := q.FindAgentStartReceipt(ctx, planningsql.FindAgentStartReceiptParams{
			ActorID: actor, StartKey: command.Request.IdempotencyKey,
		})
		if err == nil {
			if !bytes.Equal(receipt.StartDigest, command.Digest[:]) {
				return planning.ErrAgentStartKeyBound
			}
			result, err = readAgentAdmissionResult(ctx, q, receipt.ID, actor, session, true)
			return err
		}
		if recoverOnly || !errors.Is(err, pgx.ErrNoRows) {
			return err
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
		counterID, err := enforceDailyAllowance(ctx, q, current, actor, command.AdmittedAt)
		if err != nil {
			return err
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
		if err := q.IncrementDailyUsageCounter(ctx, counterID); err != nil {
			return err
		}
		run, superseded, err := queueAgentRun(ctx, q, command, snapshot, pins, actor, session, counterID)
		if err != nil {
			return err
		}
		cancelled = superseded
		result, err = readAgentAdmissionResult(ctx, q, run, actor, session, false)
		committing = err == nil
		return err
	})
	if err == nil && committing {
		reportCancelledRuns(ctx, a.OnAgentRunCancelled, cancelled)
		if a.AfterCommit != nil {
			err = a.AfterCommit()
		}
	}
	return result, committing, err
}

func readAgentAdmissionResult(ctx context.Context, q *planningsql.Queries, run, actor, session pgtype.UUID, replayed bool) (planning.AgentAdmissionResult, error) {
	row, err := q.FindPlanningAgentRun(ctx, planningsql.FindPlanningAgentRunParams{
		RunID: run, ActorID: actor, SessionID: session,
	})
	if err != nil {
		return planning.AgentAdmissionResult{}, err
	}
	result := planning.AgentAdmissionResult{
		RunID: row.ID.String(), Replayed: replayed, State: row.State, Stage: row.Stage,
		InputRevision: row.InputRevision, ProgressRevision: row.ProgressRevision,
		ProgressCode: row.ProgressCode, OutcomeCode: row.OutcomeCode, SelectionRevision: row.SelectionRevision,
		CurrentWorkspace: row.CurrentWorkspace, CheckpointProposal: row.CheckpointProposal,
		Usage: planning.AgentUsage{
			ToolAttempts: int(row.ToolAttemptCount), RepairRounds: int(row.RepairRoundsUsed),
			Processing: time.Duration(row.ProcessingMs) * time.Millisecond,
		},
	}
	result.Offer(offeredCheckpoint(row.CheckpointResult, row.CheckpointPublished))
	return result, nil
}

// offeredCheckpoint decodes the result parts of a checkpoint. Parts this
// backend cannot read offer nothing, and the run itself stays readable.
func offeredCheckpoint(result, published []byte) planning.AgentStageData {
	var data planning.AgentStageData
	if len(result) == 0 || len(published) == 0 ||
		json.Unmarshal(result, &data.Result) != nil || json.Unmarshal(published, &data.Published) != nil {
		return planning.AgentStageData{}
	}
	return data
}

func queueAgentRun(ctx context.Context, q *planningsql.Queries, command planning.AgentAdmissionCommand, snapshot planning.AgentAdmissionSnapshot, pins planning.AgentPublicationPins, actor, session, counterID pgtype.UUID) (pgtype.UUID, []planning.AgentRunEvidence, error) {
	var none pgtype.UUID
	inputs, err := json.Marshal(snapshot)
	if err != nil {
		return none, nil, err
	}
	release, err := parseUUID(pins.CheckedReleaseID)
	if err != nil {
		return none, nil, err
	}
	at := pgtype.Timestamptz{Time: snapshot.AdmittedAt, Valid: true}
	run, err := q.InsertQueuedAgentRun(ctx, planningsql.InsertQueuedAgentRunParams{
		SessionID: session, ActorID: actor, StartKey: command.Request.IdempotencyKey, StartDigest: command.Digest[:],
		UsageCounterID: counterID, InputRevision: snapshot.InputRevision, InputSnapshot: inputs, CheckedReleaseID: release,
		ModelProfileVersion: snapshot.ProfileVersion, AdmittedAt: at,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return none, nil, errAgentReceiptRace
	}
	if err != nil {
		return none, nil, err
	}
	for _, pin := range pins.Calendars {
		calendar, err := parseUUID(pin.ReleaseID)
		if err != nil {
			return none, nil, err
		}
		if err := q.InsertAgentRunCalendarPin(ctx, planningsql.InsertAgentRunCalendarPinParams{
			RunID: run, CalendarReleaseID: calendar, CalendarYear: int32(pin.Year),
		}); err != nil {
			return none, nil, err
		}
	}
	if err := q.InsertAgentRunInitialProgress(ctx, planningsql.InsertAgentRunInitialProgressParams{
		RunID: run, RecordedAt: at,
	}); err != nil {
		return none, nil, err
	}
	cancelled, err := cancelPendingAgentRuns(ctx, q, session, run, at, "superseded")
	if err != nil {
		return none, nil, err
	}
	updated, err := q.SetCurrentAgentRun(ctx, planningsql.SetCurrentAgentRunParams{SessionID: session, RunID: run})
	if err != nil {
		return none, nil, err
	}
	if updated != 1 {
		return none, nil, errors.New("agent admission did not update its locked workspace")
	}
	return run, cancelled, nil
}

// cancelPendingAgentRuns cancels the session's pending runs and returns their
// terminal evidence, which the caller reports once its transaction commits.
func cancelPendingAgentRuns(ctx context.Context, q *planningsql.Queries, session, keepRun pgtype.UUID, at pgtype.Timestamptz, reason string) ([]planning.AgentRunEvidence, error) {
	runs, err := q.LockPendingSessionAgentRuns(ctx, planningsql.LockPendingSessionAgentRunsParams{
		SessionID: session, KeepRunID: keepRun,
	})
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	rows, err := q.CancelPendingAgentRuns(ctx, planningsql.CancelPendingAgentRunsParams{
		RunIds: runs, FinishedAt: at, Reason: reason,
	})
	if err != nil {
		return nil, err
	}
	cancelled := make([]planning.AgentRunEvidence, len(rows))
	for i, row := range rows {
		cancelled[i] = planning.AgentRunEvidence{
			RunID: row.ID.String(), Stage: row.Stage, StageRevision: row.StageRevision,
			Kind: "terminal", State: "cancelled", Outcome: reason, At: at.Time,
			ActiveProcessing: time.Duration(row.ProcessingMs) * time.Millisecond,
		}
	}
	return cancelled, nil
}

// reportCancelledRuns passes committed cancellations to the observer, if any.
func reportCancelledRuns(ctx context.Context, observe func(context.Context, planning.AgentRunEvidence), cancelled []planning.AgentRunEvidence) {
	if observe == nil {
		return
	}
	for _, event := range cancelled {
		observe(ctx, event)
	}
}

func enforceDailyAllowance(ctx context.Context, q *planningsql.Queries, session planning.SessionRecord, actor pgtype.UUID, admittedAt time.Time) (pgtype.UUID, error) {
	var none pgtype.UUID
	scope := planning.AgentUsageScopeIndividual
	if session.GroupID != nil {
		scope = planning.AgentUsageScopeGroup
	}
	setting, err := q.LockAgentQuotaSetting(ctx, string(scope))
	if err != nil {
		return none, err
	}
	accountingDate, resetAt, retryAfter := planning.DailyAllowanceWindow(admittedAt)
	localDate := pgtype.Date{Time: accountingDate, Valid: true}

	var counterID pgtype.UUID
	var admittedCount int32
	if session.GroupID != nil {
		groupUUID, err := parseUUID(*session.GroupID)
		if err != nil {
			return none, err
		}
		if err := q.EnsureGroupDailyUsageCounter(ctx, planningsql.EnsureGroupDailyUsageCounterParams{
			GroupID: groupUUID, LocalDate: localDate,
		}); err != nil {
			return none, err
		}
		row, err := q.LockGroupDailyUsageCounter(ctx, planningsql.LockGroupDailyUsageCounterParams{
			GroupID: groupUUID, LocalDate: localDate,
		})
		if err != nil {
			return none, err
		}
		counterID, admittedCount = row.ID, row.AdmittedCount
	} else {
		if err := q.EnsureIndividualDailyUsageCounter(ctx, planningsql.EnsureIndividualDailyUsageCounterParams{
			AccountID: actor, LocalDate: localDate,
		}); err != nil {
			return none, err
		}
		row, err := q.LockIndividualDailyUsageCounter(ctx, planningsql.LockIndividualDailyUsageCounterParams{
			AccountID: actor, LocalDate: localDate,
		})
		if err != nil {
			return none, err
		}
		counterID, admittedCount = row.ID, row.AdmittedCount
	}

	dateStr := accountingDate.Format(time.DateOnly)
	if setting.DailyLimit == 0 {
		return none, &planning.DailyAllowanceRejectedError{
			Scope:          scope,
			DailyLimit:     0,
			AccountingDate: dateStr,
			ResetAt:        resetAt,
		}
	}
	if admittedCount >= setting.DailyLimit {
		return none, &planning.DailyAllowanceRejectedError{
			Scope:             scope,
			DailyLimit:        int(setting.DailyLimit),
			AccountingDate:    dateStr,
			ResetAt:           resetAt,
			RetryAfterSeconds: retryAfter,
		}
	}
	return counterID, nil
}
