package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/planningsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func (w PlanningAgentWork) LoadAgentStage(ctx context.Context, claim planning.AgentClaim) (planning.AgentStageInput, error) {
	var input planning.AgentStageInput
	err := w.withCurrentClaim(ctx, claim, func(q *planningsql.Queries, id pgtype.UUID, at, _ pgtype.Timestamptz) error {
		row, err := q.ReadAgentStageInputs(ctx, id)
		if err != nil {
			return err
		}
		input, err = readAgentStageSnapshot(row, claim)
		if err != nil {
			return err
		}
		if claim.SelectionRevision != nil {
			kept, err := q.ReadAgentCandidateSelection(ctx, planningsql.ReadAgentCandidateSelectionParams{
				RunID: id, SelectionRevision: *claim.SelectionRevision,
			})
			if err != nil {
				return err
			}
			proposal, err := planning.DecodeAgentSelectionProposal(kept.Proposal)
			if err != nil {
				return err
			}
			input.Proposal = &proposal
			if kept.Confirmed {
				selection := proposal.Confirmed(*claim.SelectionRevision, kept.PinnedPlaceIds, kept.RemovedPlaceIds)
				input.Selection = &selection
			}
		}
		calendars, err := q.ListAgentStageCalendarPins(ctx, id)
		if err != nil {
			return err
		}
		for _, calendar := range calendars {
			input.CalendarPins = append(input.CalendarPins, planning.AgentCalendarPin{
				Year: int(calendar.CalendarYear), ReleaseID: calendar.CalendarReleaseID.String(),
			})
		}
		accounting, err := q.ReadAgentDispatchUsage(ctx, id)
		if err != nil {
			return err
		}
		input.Usage = agentUsage(accounting)
		if !accounting.HasPending {
			input.Usage, err = input.Usage.WithProcessingSince(accounting.ProcessingAccountedAt.Time, at.Time)
		}
		return err
	})
	if err != nil {
		return planning.AgentStageInput{}, err
	}
	return input, nil
}

func (w PlanningAgentWork) CommitAgentStage(ctx context.Context, claim planning.AgentClaim, data *planning.AgentStageData, progress planning.AgentProgress) error {
	var scope planning.AgentStageData
	if data != nil {
		scope = data.ForSelection(claim.SelectionRevision)
		if err := scope.Validate(); err != nil {
			return err
		}
	}
	// A complete proposal leaves the checkpoint for its selection row.
	var selection []byte
	if progress.State == "awaiting_confirmation" {
		if !scope.Proposal.Confirmable() {
			return planning.ErrAgentProposalNotConfirmable
		}
		var err error
		if selection, err = json.Marshal(scope.Proposal); err != nil {
			return err
		}
		scope.Proposal = nil
	}
	var checkpoint []byte
	if data != nil {
		var err error
		checkpoint, err = json.Marshal(planning.AgentStageCheckpoint{
			Version: 1, Stage: claim.Stage, StageRevision: claim.StageRevision, Data: scope,
		})
		if err != nil {
			return err
		}
	}
	return w.publishAgentProgress(ctx, claim, checkpoint, selection, progress)
}

func readAgentStageSnapshot(row planningsql.ReadAgentStageInputsRow, claim planning.AgentClaim) (planning.AgentStageInput, error) {
	// The admission record also has account IDs and private caps. Decode only
	// the scoped fields needed to rebuild a stage's inputs.
	var scoped struct {
		Language        planning.Language      `json:"language"`
		Days            []planning.DayDocument `json:"days"`
		StartingPlaceID string                 `json:"startingPlaceId"`
		Participants    []struct {
			Ref string `json:"ref"`
		} `json:"participants"`
	}
	if err := json.Unmarshal(row.InputSnapshot, &scoped); err != nil {
		return planning.AgentStageInput{}, planning.ErrAgentCheckpointInvalid
	}
	language, err := planning.NormalizeAgentLanguage(scoped.Language)
	if err != nil {
		return planning.AgentStageInput{}, planning.ErrAgentCheckpointInvalid
	}
	input := planning.AgentStageInput{
		ConfirmationWait: time.Duration(row.ConfirmationWaitMs) * time.Millisecond,
		CheckedReleaseID: row.CheckedReleaseID.String(), Language: language, Days: scoped.Days, StartingPlaceID: scoped.StartingPlaceID,
	}
	for _, participant := range scoped.Participants {
		input.ParticipantRefs = append(input.ParticipantRefs, participant.Ref)
	}
	if len(row.Checkpoint) == 0 {
		return input, nil
	}
	var checkpoint planning.AgentStageCheckpoint
	decoder := json.NewDecoder(bytes.NewReader(row.Checkpoint))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&checkpoint); err != nil {
		return planning.AgentStageInput{}, planning.ErrAgentCheckpointInvalid
	}
	input.Checkpoint, err = checkpoint.Resume(claim)
	return input, err
}
