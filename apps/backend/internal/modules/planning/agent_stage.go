package planning

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

var (
	ErrAgentCheckpointInvalid = errors.New("Agent checkpoint is invalid or incompatible")
	ErrAgentStageInterrupted  = errors.New("Agent stage dispatch outcome is unknown")
)

// AgentExecutionProfile identifies immutable deployment artifacts. Credentials
// are supplied separately to provider adapters.
type AgentExecutionProfile struct {
	Version            string
	Provider           string
	Model              string
	PromptRevision     string
	ToolSchemaRevision string
}

// AgentStageResult is the checked-reference projection shared by the runner.
// Stage owners supply validated references and own richer result projections.
type AgentStageResult struct {
	Validation string   `json:"validation"`
	PlaceIDs   []string `json:"placeIds"`
}

// AgentStageData contains only structured resume facts. Provider turns,
// continuation tokens and prompt text have no representation here.
type AgentStageData struct {
	CheckedPlaceIDs []string                                `json:"checkedPlaceIds,omitempty"`
	Result          *AgentAvailableResult[AgentStageResult] `json:"result,omitempty"`
}

type AgentStageCheckpoint struct {
	Version       int            `json:"v"`
	Stage         string         `json:"stage,omitempty"`
	StageRevision int64          `json:"stageRevision,omitempty"`
	Data          AgentStageData `json:"data"`
}

type AgentStageInput struct {
	Usage            AgentUsage
	Checkpoint       AgentStageData
	CheckedReleaseID string
	CalendarPins     []AgentCalendarPin
	Language         Language
	Days             []DayDocument
	StartingPlaceID  string
	ParticipantRefs  []string
}

type AgentStageOutput struct {
	Data     *AgentStageData
	Progress AgentProgress
}

// AgentStageStore commits progress and its optional checkpoint together after
// rechecking the claim. Implementations can use isolated state or PostgreSQL.
type AgentStageStore interface {
	Claim(context.Context, int, time.Duration) (AgentClaim, bool, error)
	LoadAgentStage(context.Context, AgentClaim) (AgentStageInput, error)
	CommitAgentStage(context.Context, AgentClaim, *AgentStageData, AgentProgress) error
	ReserveDispatch(context.Context, AgentClaim, AgentDispatchRequest) (AgentDispatchReservation, error)
	SettleDispatch(context.Context, AgentClaim, AgentDispatchReservation, AgentDispatchSettlement) error
}

type AgentStage struct {
	Claim    AgentClaim
	Profile  AgentExecutionProfile
	Input    AgentStageInput
	Save     func(context.Context, AgentStageData, AgentProgress) error
	Dispatch func(context.Context, AgentDispatchRequest, AgentDispatchCall) error
}

// AgentDispatchCall returns outcomes in reservation order. An empty report
// means the call outcome could not be observed.
type AgentDispatchCall func(context.Context) ([]AgentAttemptOutcome, error)

type AgentStageRunner struct {
	Store          AgentStageStore
	Now            func() time.Time
	ResolveProfile func(context.Context, string) (AgentExecutionProfile, error)
	Execute        func(context.Context, AgentStage) (AgentStageOutput, error)
	Notify         func(runID string)
}

func (r AgentStageRunner) RunOne(ctx context.Context, limit int, lease time.Duration) (bool, error) {
	if r.Store == nil || r.Now == nil || r.ResolveProfile == nil || r.Execute == nil {
		return false, errors.New("Agent stage runner is not configured")
	}
	claim, found, err := r.Store.Claim(ctx, limit, lease)
	if err != nil || !found {
		return found, err
	}
	r.notify(claim.RunID)

	input, err := r.Store.LoadAgentStage(ctx, claim)
	if errors.Is(err, ErrAgentCheckpointInvalid) {
		return true, r.fail(ctx, claim, "checkpointUnavailable")
	}
	if err != nil {
		return true, err
	}

	remaining := claim.ExpiresAt.Sub(r.Now())
	if remaining <= 0 {
		return true, ErrAgentClaimStale
	}
	stageCtx, cancel := context.WithTimeout(ctx, remaining)
	defer cancel()
	profile, err := r.ResolveProfile(stageCtx, claim.ProfileVersion)
	if stageCtx.Err() != nil {
		return true, stageCtx.Err()
	}
	if err != nil || !profile.matches(claim.ProfileVersion) {
		return true, r.fail(ctx, claim, "profileUnavailable")
	}

	latest := input.Checkpoint.ForSelection(claim.SelectionRevision)
	input.Checkpoint = latest.ForSelection(claim.SelectionRevision)
	stage := AgentStage{
		Claim: claim, Profile: profile, Input: input,
		Save: func(ctx context.Context, data AgentStageData, progress AgentProgress) error {
			if progress.State != "" && progress.State != "processing" {
				return errors.New("an Agent checkpoint must keep its stage processing")
			}
			data = data.ForSelection(claim.SelectionRevision)
			if err := r.commit(ctx, claim, &data, progress); err != nil {
				return err
			}
			latest = data
			return nil
		},
		Dispatch: func(ctx context.Context, request AgentDispatchRequest, call AgentDispatchCall) error {
			return r.dispatch(ctx, claim, request, call)
		},
	}
	output, err := r.Execute(stageCtx, stage)
	if err != nil {
		var limit AgentLimit
		if !errors.As(err, &limit) {
			return true, err
		}
		output.Progress = limit.Progress()
	}
	if output.Progress.State == "" || output.Progress.State == "processing" {
		return true, errors.New("Agent stage did not return a stage outcome")
	}
	if output.Data != nil {
		latest = output.Data.ForSelection(claim.SelectionRevision)
	}
	if output.Progress.State == "completed" && (latest.Result == nil || latest.Result.Value.Validation != "valid") {
		return true, errors.New("Agent stage completion requires a valid checked result")
	}
	return true, r.commit(ctx, claim, &latest, output.Progress)
}

func (p AgentExecutionProfile) matches(version string) bool {
	return strings.TrimSpace(version) != "" && p.Version == version &&
		strings.TrimSpace(p.Provider) != "" && strings.TrimSpace(p.Model) != "" &&
		strings.TrimSpace(p.PromptRevision) != "" && strings.TrimSpace(p.ToolSchemaRevision) != ""
}

func (r AgentStageRunner) dispatch(ctx context.Context, claim AgentClaim, request AgentDispatchRequest, call AgentDispatchCall) error {
	if call == nil {
		return errors.New("Agent dispatch is missing its work")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	reservation, err := r.Store.ReserveDispatch(ctx, claim, request)
	if err != nil {
		return err
	}
	remaining := reservation.Deadline.Sub(r.Now())
	if remaining <= 0 || ctx.Err() != nil {
		return ErrAgentStageInterrupted
	}
	dispatchCtx, cancel := context.WithTimeout(ctx, remaining)
	outcomes, callErr := call(dispatchCtx)
	completedAt := r.Now()
	cancel()
	if len(outcomes) == 0 {
		// Recovery keeps the reservation when there is no reliable outcome.
		return ErrAgentStageInterrupted
	}
	if completedAt.After(reservation.Deadline) {
		outcomes = slices.Clone(outcomes)
		for i, outcome := range outcomes {
			if outcome == AgentAttemptSucceeded {
				outcomes[i] = AgentAttemptFailed
			}
		}
		callErr = AgentProcessingLimitReached
	}
	if err := r.Store.SettleDispatch(ctx, claim, reservation, AgentDispatchSettlement{
		CompletedAt: completedAt, Outcomes: outcomes,
	}); err != nil {
		return err
	}
	return callErr
}

func (r AgentStageRunner) fail(ctx context.Context, claim AgentClaim, code string) error {
	return r.commit(ctx, claim, nil, AgentProgress{Milestone: "finished", State: "failed", Outcome: code})
}

func (r AgentStageRunner) commit(ctx context.Context, claim AgentClaim, data *AgentStageData, progress AgentProgress) error {
	if err := progress.ValidateFor(claim.Stage); err != nil {
		return err
	}
	if data != nil {
		if err := data.Validate(); err != nil {
			return err
		}
	}
	if err := r.Store.CommitAgentStage(ctx, claim, data, progress); err != nil {
		return err
	}
	r.notify(claim.RunID)
	return nil
}

func (r AgentStageRunner) notify(runID string) {
	if r.Notify != nil {
		r.Notify(runID)
	}
}

func (d AgentStageData) ForSelection(revision *int64) AgentStageData {
	d.CheckedPlaceIDs = slices.Clone(d.CheckedPlaceIDs)
	matching := d.Result.ForSelection(revision)
	d.Result = nil
	if matching != nil {
		result := *matching
		result.Value.PlaceIDs = slices.Clone(result.Value.PlaceIDs)
		if result.SelectionRevision != nil {
			value := *result.SelectionRevision
			result.SelectionRevision = &value
		}
		d.Result = &result
	}
	return d
}

func (d AgentStageData) Validate() error {
	for _, id := range d.CheckedPlaceIDs {
		if !placeIDPattern.MatchString(id) {
			return ErrAgentCheckpointInvalid
		}
	}
	if d.Result == nil {
		return nil
	}
	if d.Result.SelectionRevision != nil && *d.Result.SelectionRevision <= 0 {
		return ErrAgentCheckpointInvalid
	}
	switch d.Result.Value.Validation {
	case "valid", "invalid", "unchecked":
	default:
		return ErrAgentCheckpointInvalid
	}
	for _, id := range d.Result.Value.PlaceIDs {
		if !placeIDPattern.MatchString(id) {
			return ErrAgentCheckpointInvalid
		}
	}
	return nil
}

// Resume accepts an empty version-one placeholder from the earlier storage
// baseline. On later stages only checked references and results tied to the
// same selection survive the transition.
func (c AgentStageCheckpoint) Resume(claim AgentClaim) (AgentStageData, error) {
	if c.Version != 1 || c.StageRevision < 0 || c.StageRevision > claim.StageRevision ||
		(c.StageRevision == claim.StageRevision && c.Stage != claim.Stage) {
		return AgentStageData{}, ErrAgentCheckpointInvalid
	}
	if c.StageRevision == 0 {
		if c.Stage == "" && len(c.Data.CheckedPlaceIDs) == 0 && c.Data.Result == nil {
			return AgentStageData{}, nil
		}
		return AgentStageData{}, ErrAgentCheckpointInvalid
	}
	switch c.Stage {
	case "proposal", "generation", "repair":
	default:
		return AgentStageData{}, ErrAgentCheckpointInvalid
	}
	if err := c.Data.Validate(); err != nil {
		return AgentStageData{}, err
	}
	return c.Data.ForSelection(claim.SelectionRevision), nil
}
