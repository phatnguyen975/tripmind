package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type PlanningAgentWork struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
	// Stages are the run stages a claim may take, which are the ones the
	// claiming server runs. A run at another stage keeps its state until a
	// server that runs it claims it. Nil takes every stage.
	Stages []string
	// ProfileVersion is the claiming server's bundle. A run of another one is
	// claimed at any stage, so that it ends instead of waiting.
	ProfileVersion string
}

func (w PlanningAgentWork) Claim(ctx context.Context, limit int, lease time.Duration) (planning.AgentClaim, bool, error) {
	if w.Pool == nil || w.Now == nil || limit <= 0 || lease < time.Microsecond {
		return planning.AgentClaim{}, false, errors.New("invalid Agent claim configuration")
	}
	var result planning.AgentClaim
	err := pgx.BeginTxFunc(ctx, w.Pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := planningsql.New(tx)
		if err := q.LockAgentProcessingCapacity(ctx); err != nil {
			return err
		}
		now := w.Now().Truncate(time.Microsecond)
		at := pgtype.Timestamptz{Time: now, Valid: true}
		active, err := q.CountLiveAgentClaims(ctx, planningsql.CountLiveAgentClaimsParams{
			ClaimedAt: at, ProcessingLimit: int64(limit),
		})
		if err != nil || active >= int64(limit) {
			return err
		}

		candidate, err := w.lockEligibleAgentWork(ctx, tx, at)
		if err != nil {
			return err
		}
		id := candidate.ID
		if err := q.InterruptAgentDispatchReservations(ctx, planningsql.InterruptAgentDispatchReservationsParams{
			RunID: id, InterruptedAt: at,
		}); err != nil {
			return err
		}
		row, err := q.AssignAgentClaim(ctx, planningsql.AssignAgentClaimParams{
			RunID: id, ClaimedAt: at, ExpiresAt: pgtype.Timestamptz{Time: now.Add(lease), Valid: true},
		})
		if err != nil {
			return err
		}
		if err := q.AppendClaimedAgentProgress(ctx, planningsql.AppendClaimedAgentProgressParams{
			RunID: id, StageRevision: row.StageRevision, RecordedAt: at, Milestone: row.Milestone,
		}); err != nil {
			return err
		}
		result = planning.AgentClaim{
			RunID: row.ID.String(), SessionID: row.SessionID.String(), ActorID: row.ActorID.String(),
			Token: row.ClaimToken.String(), ExpiresAt: row.ClaimExpiresAt.Time,
			Stage: row.Stage, ProfileVersion: row.ModelProfileVersion, StageRevision: row.StageRevision,
			InputRevision: row.InputRevision, SelectionRevision: row.SelectionRevision, DraftRevision: row.DraftRevision,
		}
		if candidate.State == "queued" {
			result.Queued, result.QueueWait = true, max(0, now.Sub(row.QueuedAt.Time))
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return planning.AgentClaim{}, false, nil
	}
	if err != nil {
		return planning.AgentClaim{}, false, fmt.Errorf("claim Agent work: %w", err)
	}
	return result, result.Token != "", nil
}

var errAgentCandidateIneligible = errors.New("creator no longer belongs to the group")

func (w PlanningAgentWork) lockEligibleAgentWork(ctx context.Context, tx pgx.Tx, at pgtype.Timestamptz) (planningsql.LockExpiredAgentWorkRow, error) {
	skipped := make([]pgtype.UUID, 0)
	for {
		var candidate planningsql.LockExpiredAgentWorkRow
		// A denied candidate releases its row lock on savepoint rollback while
		// the outer transaction continues to hold the processing capacity lock.
		err := pgx.BeginFunc(ctx, tx, func(candidateTx pgx.Tx) error {
			q := planningsql.New(candidateTx)
			row, err := q.LockExpiredAgentWork(ctx, planningsql.LockExpiredAgentWorkParams{
				ClaimedAt: at, SkippedRunIds: skipped, Stages: w.Stages, ProfileVersion: w.ProfileVersion,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				queued, queueErr := q.LockQueuedAgentWork(ctx, planningsql.LockQueuedAgentWorkParams{
					ClaimedAt: at, SkippedRunIds: skipped, Stages: w.Stages, ProfileVersion: w.ProfileVersion,
				})
				row, err = planningsql.LockExpiredAgentWorkRow(queued), queueErr
			}
			if err != nil {
				return err
			}
			candidate = row
			if !row.GroupID.Valid {
				return nil
			}
			member, err := hasPlanningGroupMembership(ctx, candidateTx, row.GroupID, row.ActorID)
			if err != nil {
				return err
			}
			if !member {
				return errAgentCandidateIneligible
			}
			return nil
		})
		if !errors.Is(err, errAgentCandidateIneligible) {
			return candidate, err
		}
		skipped = append(skipped, candidate.ID)
	}
}

func (w PlanningAgentWork) PublishProgress(ctx context.Context, claim planning.AgentClaim, progress planning.AgentProgress) error {
	_, err := w.publishAgentProgress(ctx, claim, nil, nil, progress)
	return err
}

// publishAgentProgress commits one progress step under the current claim. A
// selection proposal becomes the run's first selection revision in the same
// transaction. It returns the run's usage as recorded by that commit.
func (w PlanningAgentWork) publishAgentProgress(ctx context.Context, claim planning.AgentClaim, data *planning.AgentStageData, selection []byte, progress planning.AgentProgress) (planning.AgentUsage, error) {
	if err := progress.ValidateFor(claim.Stage); err != nil {
		return planning.AgentUsage{}, err
	}
	state := progress.State
	if state == "" {
		state = "processing"
	}
	var committed planning.AgentUsage
	err := w.withCurrentClaim(ctx, claim, func(q *planningsql.Queries, id pgtype.UUID, at, _ pgtype.Timestamptz) error {
		accounting, err := q.ReadAgentDispatchUsage(ctx, id)
		if err != nil {
			return err
		}
		committed = agentUsage(accounting)
		if state == "completed" {
			checks, err := q.ReadAgentMandatoryCheckOutcomes(ctx, planningsql.ReadAgentMandatoryCheckOutcomesParams{
				RunID: id, StageRevision: claim.StageRevision, SelectionRevision: claim.SelectionRevision,
			})
			if err != nil {
				return err
			}
			if len(checks) != 2 || checks[0].Operation != "validationCheck" || checks[1].Operation != "costCheck" ||
				checks[0].Outcome != "succeeded" || checks[1].Outcome != "succeeded" || claim.SelectionRevision == nil {
				return planning.ErrAgentChecksIncomplete
			}
		}
		if accounting.HasPending {
			if state != "processing" || data != nil {
				return errAgentDispatchPending
			}
		} else {
			usage, err := agentUsage(accounting).WithProcessingSince(accounting.ProcessingAccountedAt.Time, at.Time)
			if err != nil {
				return err
			}
			if err := writeAgentDispatchUsage(ctx, q, id, at, usage); err != nil {
				return err
			}
			// The column holds whole milliseconds, rounded up.
			usage.Processing = time.Duration(agentMilliseconds(usage.Processing)) * time.Millisecond
			committed = usage
		}
		var selectionRevision *int64
		if selection != nil {
			first := int64(1)
			if err := q.InsertAgentProposalSelection(ctx, planningsql.InsertAgentProposalSelectionParams{
				RunID: id, SelectionRevision: first, Proposal: selection,
			}); err != nil {
				return err
			}
			selectionRevision = &first
		}
		checkpoint, err := agentStageCheckpoint(ctx, q, id, at, claim, data, state)
		if err != nil {
			return err
		}
		revision, err := q.UpdateClaimedAgentProgress(ctx, planningsql.UpdateClaimedAgentProgressParams{
			RunID: id, NextState: state, Checkpoint: checkpoint, NewSelectionRevision: selectionRevision,
			Milestone: &progress.Milestone, OutcomeCode: progress.Outcome, RecordedAt: at,
		})
		if err != nil {
			return err
		}
		return q.AppendClaimedAgentProgress(ctx, planningsql.AppendClaimedAgentProgressParams{
			RunID: id, StageRevision: revision, RecordedAt: at, Milestone: progress.Milestone, OutcomeCode: progress.Outcome,
			State: state,
		})
	})
	if err != nil {
		return planning.AgentUsage{}, err
	}
	return committed, nil
}

// withCurrentClaim follows the workspace write order and keeps the guarded
// changes in one transaction. External work must stay outside this boundary.
func (w PlanningAgentWork) withCurrentClaim(ctx context.Context, claim planning.AgentClaim,
	write func(*planningsql.Queries, pgtype.UUID, pgtype.Timestamptz, pgtype.Timestamptz) error,
) error {
	if w.Pool == nil || w.Now == nil {
		return errors.New("invalid Agent work store configuration")
	}
	actor, err := parseUUID(claim.ActorID)
	if err != nil {
		return planning.ErrAgentClaimStale
	}
	session, err := parseUUID(claim.SessionID)
	if err != nil {
		return planning.ErrAgentClaimStale
	}
	id, err := parseUUID(claim.RunID)
	if err != nil {
		return planning.ErrAgentClaimStale
	}
	token, err := parseUUID(claim.Token)
	if err != nil {
		return planning.ErrAgentClaimStale
	}
	sessions := PlanningSessions{Pool: w.Pool, AgentModeEnabled: true}
	before, err := sessions.FindSession(ctx, claim.ActorID, claim.SessionID)
	if errors.Is(err, planning.ErrSessionNotFound) {
		return planning.ErrAgentClaimStale
	}
	if err != nil {
		return err
	}
	err = pgx.BeginTxFunc(ctx, w.Pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := planningsql.New(tx)
		if err := lockAgentWorkspaceWriter(ctx, tx, q, before, actor); err != nil {
			return err
		}
		if _, err := q.LockPlanningSession(ctx, planningsql.LockPlanningSessionParams{SessionID: session, CreatorID: actor}); err != nil {
			return err
		}
		expiry, err := q.LockCurrentAgentClaim(ctx, planningsql.LockCurrentAgentClaimParams{
			RunID: id, SessionID: session, ActorID: actor, ClaimToken: token,
			Stage: claim.Stage, StageRevision: claim.StageRevision, InputRevision: claim.InputRevision,
			ModelProfileVersion: claim.ProfileVersion,
			SelectionRevision:   claim.SelectionRevision, DraftRevision: claim.DraftRevision,
		})
		if err != nil {
			return err
		}
		now := w.Now().Truncate(time.Microsecond)
		if !expiry.Valid || !now.Before(expiry.Time) {
			return planning.ErrAgentClaimStale
		}
		return write(q, id, pgtype.Timestamptz{Time: now, Valid: true}, expiry)
	})
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, planning.ErrAccessDenied) || errors.Is(err, planning.ErrSessionNotFound) {
		return planning.ErrAgentClaimStale
	}
	if err != nil {
		return fmt.Errorf("write claimed Agent work: %w", err)
	}
	return nil
}
