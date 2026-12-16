package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

var errAgentDispatchPending = errors.New("run has unresolved Agent dispatch work")

func (w PlanningAgentWork) ReserveDispatch(ctx context.Context, claim planning.AgentClaim, request planning.AgentDispatchRequest) (planning.AgentDispatchReservation, error) {
	if request.Window < time.Microsecond {
		return planning.AgentDispatchReservation{}, errors.New("invalid Agent dispatch window")
	}
	var reservation planning.AgentDispatchReservation
	err := w.withCurrentClaim(ctx, claim, func(q *planningsql.Queries, id pgtype.UUID, at, expiry pgtype.Timestamptz) error {
		row, err := q.ReadAgentDispatchUsage(ctx, id)
		if err != nil {
			return err
		}
		if row.HasPending {
			return errAgentDispatchPending
		}
		usage, err := agentUsage(row).WithProcessingSince(row.ProcessingAccountedAt.Time, at.Time)
		if err != nil {
			return err
		}
		// Persisted precision is milliseconds. Round up before calculating
		// the allowance so frequent short intervals still consume time.
		usage.Processing = time.Duration(agentMilliseconds(usage.Processing)) * time.Millisecond
		allowed, err := usage.Allow(request.Operation, request.BatchSize)
		if err != nil {
			return err
		}
		window := min(request.Window, allowed.ProcessingLeft, expiry.Time.Sub(at.Time)).Truncate(time.Microsecond)
		if window <= 0 {
			return planning.AgentProcessingLimitReached
		}

		kind, operation := agentDispatchEvent(request.Operation)
		attempts := max(1, allowed.ToolAttempts)
		deadline := at.Time.Add(window)
		first, err := q.AppendAgentDispatchReservation(ctx, planningsql.AppendAgentDispatchReservationParams{
			RunID: id, StageRevision: claim.StageRevision, EventType: kind, RecordedAt: at, Operation: operation,
			SelectionRevision: claim.SelectionRevision, AttemptCount: int32(attempts),
			ReservedMs: int32(agentMilliseconds(window)), Deadline: pgtype.Timestamptz{Time: deadline, Valid: true},
		})
		if err != nil {
			return err
		}
		usage.ToolAttempts += allowed.ToolAttempts
		usage.RepairRounds += allowed.RepairRounds
		usage.Processing += time.Duration(agentMilliseconds(window)) * time.Millisecond
		if err := writeAgentDispatchUsage(ctx, q, id, at, usage); err != nil {
			return err
		}
		reservation = planning.AgentDispatchReservation{
			RunID: claim.RunID, FirstEventNo: first, AttemptCount: attempts, Deadline: deadline, Usage: usage,
		}
		return nil
	})
	if err != nil {
		return planning.AgentDispatchReservation{}, err
	}
	return reservation, nil
}

func (w PlanningAgentWork) SettleDispatch(ctx context.Context, claim planning.AgentClaim, reservation planning.AgentDispatchReservation, settlement planning.AgentDispatchSettlement) error {
	if reservation.RunID != claim.RunID || reservation.FirstEventNo <= 0 ||
		reservation.AttemptCount != len(settlement.Outcomes) || len(settlement.Outcomes) == 0 ||
		len(settlement.Outcomes) > planning.AgentToolAttemptLimit || settlement.CompletedAt.IsZero() {
		return errors.New("invalid Agent dispatch settlement")
	}
	outcomes := make([]string, len(settlement.Outcomes))
	for i, outcome := range settlement.Outcomes {
		switch outcome {
		case planning.AgentAttemptSucceeded, planning.AgentAttemptRejected, planning.AgentAttemptFailed:
			outcomes[i] = string(outcome)
		default:
			return errors.New("invalid Agent attempt outcome")
		}
	}

	completedAt := settlement.CompletedAt.Truncate(time.Microsecond)
	if len(settlement.Evidence) != 0 && len(settlement.Evidence) != len(outcomes) {
		return errors.New("evidence must match the Agent attempt count")
	}
	safe := make([]planning.AgentAttemptEvidence, len(outcomes))
	for i, evidence := range settlement.Evidence {
		safe[i] = evidence.Sanitized()
	}
	evidence, err := json.Marshal(safe)
	if err != nil {
		return err
	}
	return w.withCurrentClaim(ctx, claim, func(q *planningsql.Queries, id pgtype.UUID, at, _ pgtype.Timestamptz) error {
		key := planningsql.ListAgentDispatchOutcomesParams{
			RunID: id, StageRevision: claim.StageRevision,
			FirstNo: reservation.FirstEventNo, AttemptCount: int32(reservation.AttemptCount),
		}
		event, err := q.ReadAgentDispatchReservation(ctx, planningsql.ReadAgentDispatchReservationParams{
			RunID: id, StageRevision: key.StageRevision, EventNo: key.FirstNo,
		})
		if err != nil {
			return err
		}
		var details agentDispatchDetails
		if err := json.Unmarshal(event.Details, &details); err != nil {
			return err
		}
		if details.Version != 1 || details.FirstEventNo != key.FirstNo ||
			details.AttemptCount != reservation.AttemptCount || !details.Deadline.Equal(reservation.Deadline) ||
			details.ReservedMs <= 0 || !event.RecordedAt.Valid ||
			completedAt.Before(event.RecordedAt.Time) || completedAt.After(at.Time) {
			return errors.New("agent settlement does not match a dispatch reservation")
		}
		if event.Outcome != "reserved" {
			return replayAgentSettlement(ctx, q, key, details, completedAt, outcomes)
		}
		if completedAt.After(details.Deadline) && slices.Contains(outcomes, string(planning.AgentAttemptSucceeded)) {
			return errors.New("agent dispatch result arrived after its deadline")
		}
		return settleAgentReservation(ctx, q, key, details, event.RecordedAt.Time, completedAt, outcomes, evidence)
	})
}

type agentDispatchDetails struct {
	Version      int       `json:"v"`
	FirstEventNo int64     `json:"reservationEvent"`
	AttemptCount int       `json:"attemptCount"`
	ReservedMs   int32     `json:"reservedMs"`
	Deadline     time.Time `json:"deadline"`
	CompletedAt  time.Time `json:"completedAt"`
}

func replayAgentSettlement(ctx context.Context, q *planningsql.Queries, key planningsql.ListAgentDispatchOutcomesParams,
	details agentDispatchDetails, completedAt time.Time, outcomes []string,
) error {
	if !details.CompletedAt.Equal(completedAt) {
		return errors.New("agent dispatch is interrupted or already settled differently")
	}
	recorded, err := q.ListAgentDispatchOutcomes(ctx, key)
	if err != nil {
		return err
	}
	if !slices.Equal(recorded, outcomes) {
		return errors.New("agent dispatch outcomes conflict with the committed settlement")
	}
	return nil
}

func settleAgentReservation(ctx context.Context, q *planningsql.Queries, key planningsql.ListAgentDispatchOutcomesParams,
	details agentDispatchDetails, startedAt, completedAt time.Time, outcomes []string, evidence []byte,
) error {
	row, err := q.ReadAgentDispatchUsage(ctx, key.RunID)
	if err != nil {
		return err
	}
	if row.ProcessingMs < details.ReservedMs || !row.ProcessingAccountedAt.Time.Equal(startedAt) {
		return errors.New("agent dispatch usage does not match its reservation")
	}

	completion := pgtype.Timestamptz{Time: completedAt, Valid: true}
	updated, err := q.SettleAgentDispatchReservation(ctx, planningsql.SettleAgentDispatchReservationParams{
		RunID: key.RunID, StageRevision: key.StageRevision, FirstNo: key.FirstNo,
		CompletedAt: completion, DurationMs: agentMilliseconds(completedAt.Sub(startedAt)), Outcomes: outcomes,
		Evidence: evidence,
	})
	if err != nil {
		return err
	}
	if updated != int64(key.AttemptCount) {
		return errors.New("agent dispatch reservation is incomplete")
	}

	usage := agentUsage(row)
	usage.Processing -= time.Duration(details.ReservedMs) * time.Millisecond
	usage, err = usage.WithProcessingSince(startedAt, completedAt)
	if err != nil {
		return err
	}
	return writeAgentDispatchUsage(ctx, q, key.RunID, completion, usage)
}

func agentUsage(row planningsql.ReadAgentDispatchUsageRow) planning.AgentUsage {
	return planning.AgentUsage{
		ToolAttempts: int(row.ToolAttemptCount), RepairRounds: int(row.RepairRoundsUsed),
		Processing: time.Duration(row.ProcessingMs) * time.Millisecond,
	}
}

func writeAgentDispatchUsage(ctx context.Context, q *planningsql.Queries, id pgtype.UUID, at pgtype.Timestamptz, usage planning.AgentUsage) error {
	return q.UpdateAgentDispatchUsage(ctx, planningsql.UpdateAgentDispatchUsageParams{
		RunID: id, AccountedAt: at, ToolAttemptCount: int32(usage.ToolAttempts),
		RepairRoundsUsed: int32(usage.RepairRounds), ProcessingMs: int32(agentMilliseconds(usage.Processing)),
	})
}

func agentMilliseconds(elapsed time.Duration) int64 {
	ms := int64(elapsed / time.Millisecond)
	if elapsed%time.Millisecond != 0 {
		ms++
	}
	return ms
}

// The operation has already been validated against the allowance rules.
func agentDispatchEvent(operation planning.AgentOperation) (kind, name string) {
	switch operation {
	case planning.AgentModelAttempt:
		return "model_dispatch", "model"
	case planning.AgentRepairRound:
		return "repair", "repair"
	case planning.AgentCostCheck:
		return "tool_attempt", "costCheck"
	case planning.AgentValidationCheck:
		return "validation", "validationCheck"
	default:
		return "tool_attempt", "optionalTool"
	}
}
