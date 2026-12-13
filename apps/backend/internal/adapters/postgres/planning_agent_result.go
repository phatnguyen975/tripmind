package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// replacesAgentDraft reports whether a claim works towards a result that may
// replace the draft, which only work on a confirmed selection does.
func replacesAgentDraft(claim planning.AgentClaim) bool {
	return claim.Stage != "proposal" && claim.SelectionRevision != nil
}

// BeginAgentStage keeps the draft revision current when the work for a
// selection revision started. A later claim of the same work leaves it, so an
// edit made in between stays newer than the target.
func (w PlanningAgentWork) BeginAgentStage(ctx context.Context, claim planning.AgentClaim) error {
	if !replacesAgentDraft(claim) {
		return nil
	}
	return w.withCurrentClaim(ctx, claim, func(q *planningsql.Queries, id pgtype.UUID, _, _ pgtype.Timestamptz) error {
		row, err := q.ReadAgentStageInputs(ctx, id)
		if err != nil {
			return err
		}
		stored, err := readAgentStageSnapshot(row, claim)
		if err != nil || stored.Checkpoint.DraftTarget != nil {
			return err
		}
		stored.Checkpoint.DraftTarget = &planning.AgentDraftTarget{
			SelectionRevision: *claim.SelectionRevision, DraftRevision: claim.DraftRevision,
		}
		checkpoint, err := encodeAgentCheckpoint(claim, stored.Checkpoint)
		if err != nil {
			return err
		}
		return q.SaveAgentClaimedCheckpoint(ctx, planningsql.SaveAgentClaimedCheckpointParams{RunID: id, Checkpoint: checkpoint})
	})
}

func encodeAgentCheckpoint(claim planning.AgentClaim, data planning.AgentStageData) ([]byte, error) {
	return json.Marshal(planning.AgentStageCheckpoint{
		Version: 1, Stage: claim.Stage, StageRevision: claim.StageRevision, Data: data,
	})
}

// agentStageCheckpoint encodes what a commit keeps, or nil to keep the stored
// checkpoint. The store owns the draft target and the publication: a stage
// outcome publishes the offered result under the progress revision it commits,
// and a completed one applies it to the draft. The caller holds the session and
// the run.
func agentStageCheckpoint(ctx context.Context, q *planningsql.Queries, id pgtype.UUID, at pgtype.Timestamptz,
	claim planning.AgentClaim, data *planning.AgentStageData, state string,
) ([]byte, error) {
	if !replacesAgentDraft(claim) {
		if data == nil {
			return nil, nil
		}
		return encodeAgentCheckpoint(claim, *data)
	}
	row, err := q.ReadAgentStageInputs(ctx, id)
	if err != nil {
		return nil, err
	}
	stored, err := readAgentStageSnapshot(row, claim)
	// A run that ends because its stored stage cannot be read keeps it as it is.
	if data == nil && errors.Is(err, planning.ErrAgentCheckpointInvalid) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ended := state == "completed" || state == "limited" || state == "failed"
	next := stored.Checkpoint
	if data != nil {
		next = *data
	} else if !ended || next.Result == nil {
		return nil, nil
	}
	next.DraftTarget, next.Published = stored.Checkpoint.DraftTarget, nil
	if ended && next.Result != nil {
		next.Published = &planning.AgentResultPublication{
			SelectionRevision: *claim.SelectionRevision, ResultRevision: row.ProgressRevision + 1,
		}
		if state == "completed" {
			if next.Published.AppliedDraftRevision, err = applyAgentResult(ctx, q, at, claim, row.InputSnapshot, next); err != nil {
				return nil, err
			}
		}
	}
	if err := next.Validate(); err != nil {
		return nil, err
	}
	return encodeAgentCheckpoint(claim, next)
}

// applyAgentResult writes the offered result as the draft and returns its new
// revision. It returns nil, leaving the draft as it is, for a result that is
// not valid and when the draft moved on after the work started.
func applyAgentResult(ctx context.Context, q *planningsql.Queries, at pgtype.Timestamptz,
	claim planning.AgentClaim, snapshot []byte, data planning.AgentStageData,
) (*int64, error) {
	value, target := data.Result.Value, data.DraftTarget
	// A result kept before results held their stops cannot be written.
	if target == nil || value.Validation != "valid" || value.Projection == nil || len(value.Projection.Stops) == 0 {
		return nil, nil
	}
	var admitted struct {
		Participants []planning.AgentAdmissionParticipant `json:"participants"`
	}
	if err := json.Unmarshal(snapshot, &admitted); err != nil {
		return nil, planning.ErrAgentCheckpointInvalid
	}
	accounts := make(map[string]string, len(admitted.Participants))
	for _, participant := range admitted.Participants {
		accounts[participant.Ref] = participant.AccountID
	}
	document, err := planning.AgentResultDraft(value.Projection.Stops, accounts, planning.DraftProvenance{
		RunID: claim.RunID, SelectionRevision: data.Published.SelectionRevision, ResultRevision: data.Published.ResultRevision,
	}, nil)
	if err != nil {
		return nil, err
	}
	draft, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	session, err := parseUUID(claim.SessionID)
	if err != nil {
		return nil, err
	}
	creator, err := parseUUID(claim.ActorID)
	if err != nil {
		return nil, err
	}
	revisions, err := q.EditPlanningSession(ctx, planningsql.EditPlanningSessionParams{
		SessionID: session, CreatorID: creator, Basis: string(planning.DraftBasis), Expected: target.DraftRevision,
		ExpectedInput: &claim.InputRevision, Draft: draft, DraftStep: 1, At: at,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &revisions.DraftRevision, nil
}
