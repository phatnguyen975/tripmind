package planning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"
)

var (
	ErrAgentCheckpointInvalid = errors.New("agent checkpoint is invalid or incompatible")
	ErrAgentStageInterrupted  = errors.New("agent stage dispatch outcome is unknown")
)

// AgentExecutionProfile identifies immutable deployment artifacts. Credentials
// are supplied separately to provider adapters.
type AgentExecutionProfile struct {
	Version            string
	Provider           string
	Model              string
	Endpoint           string
	PromptRevision     string
	ToolSchemaRevision string
}

// Pinned returns the profile under its label followed by a digest of the rest.
// A run records that version, so a changed provider, model, endpoint, prompt
// revision or schema revision is another version and the run cannot resume on
// it. A profile without a label stays without one.
func (p AgentExecutionProfile) Pinned() AgentExecutionProfile {
	label := p.Version
	if strings.TrimSpace(label) == "" {
		return p
	}
	p.Version = ""
	// A struct of strings always marshals, with its fields in a fixed order.
	bundle, _ := json.Marshal(p)
	digest := sha256.Sum256(bundle)
	p.Version = label + "+" + hex.EncodeToString(digest[:8])
	return p
}

// AgentStageResult is the checked-reference projection shared by the runner.
// Stage owners supply validated references and own richer result projections.
type AgentStageResult struct {
	Validation string   `json:"validation"`
	PlaceIDs   []string `json:"placeIds"`
	// Projection is nil in a checkpoint written before results kept one.
	Projection *AgentResultProjection `json:"projection,omitempty"`
}

// AgentStageData contains only structured resume facts. Provider turns,
// continuation tokens and prompt text have no representation here.
type AgentStageData struct {
	CheckedPlaceIDs []string `json:"checkedPlaceIds,omitempty"`
	// Result is the one the run can offer among Results.
	Result *AgentAvailableResult[AgentStageResult] `json:"result,omitempty"`
	// Results are the checked drafts and previews of the current selection
	// revision in check order.
	Results []AgentAvailableResult[AgentStageResult] `json:"results,omitempty"`
	// Rejected is set while the latest output was refused as a draft.
	Rejected *AgentRejectedOutput `json:"rejected,omitempty"`
	// Proposal is kept here until a complete one moves to its selection row.
	Proposal *AgentStoredProposal `json:"proposal,omitempty"`
	// DraftTarget and Published are written by the store that commits the stage.
	DraftTarget *AgentDraftTarget       `json:"draftTarget,omitempty"`
	Published   *AgentResultPublication `json:"published,omitempty"`
}

type AgentStageCheckpoint struct {
	Version       int            `json:"v"`
	Stage         string         `json:"stage,omitempty"`
	StageRevision int64          `json:"stageRevision,omitempty"`
	Data          AgentStageData `json:"data"`
}

type AgentStageInput struct {
	ConfirmationWait time.Duration
	Usage            AgentUsage
	Checkpoint       AgentStageData
	CheckedReleaseID string
	CalendarPins     []AgentCalendarPin
	Language         Language
	Days             []DayDocument
	StartingPlaceID  string
	ParticipantRefs  []string
	// Proposal is the stored proposal of the claim's selection revision.
	Proposal *AgentStoredProposal
	// Selection is set once that revision is confirmed.
	Selection *AgentConfirmedSelection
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
	// BeginAgentStage records what a stage starts from. It is called before
	// the stage's work, and repeats on a later claim without changing that.
	BeginAgentStage(context.Context, AgentClaim) error
	// CommitAgentStage returns the run's usage as committed with the progress.
	CommitAgentStage(context.Context, AgentClaim, *AgentStageData, AgentProgress) (AgentUsage, error)
	ReserveDispatch(context.Context, AgentClaim, AgentDispatchRequest) (AgentDispatchReservation, error)
	SettleDispatch(context.Context, AgentClaim, AgentDispatchReservation, AgentDispatchSettlement) error
}

type AgentStage struct {
	Claim            AgentClaim
	Profile          AgentExecutionProfile
	Input            AgentStageInput
	Save             func(context.Context, AgentStageData, AgentProgress) error
	Dispatch         func(context.Context, AgentDispatchRequest, AgentDispatchCall) error
	DispatchObserved func(context.Context, AgentDispatchRequest, func(context.Context) ([]AgentAttemptReport, error)) error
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
	Evidence       func(context.Context, AgentRunEvidence)
	// IsolatedAttempts is supplied only by the isolated evaluation composition.
	IsolatedAttempts func(AgentRunEvidence, json.RawMessage)
}

func (r AgentStageRunner) RunOne(ctx context.Context, limit int, lease time.Duration) (bool, error) {
	if r.Store == nil || r.Now == nil || r.ResolveProfile == nil || r.Execute == nil {
		return false, errors.New("agent stage runner is not configured")
	}
	claim, found, err := r.Store.Claim(ctx, limit, lease)
	if err != nil || !found {
		return found, err
	}
	r.notify(claim.RunID)
	if claim.Queued {
		r.observe(ctx, claim, AgentRunEvidence{Kind: "queue_wait", Duration: claim.QueueWait, At: r.Now()})
	}

	input, err := r.Store.LoadAgentStage(ctx, claim)
	if errors.Is(err, ErrAgentCheckpointInvalid) {
		return true, r.fail(ctx, claim, 0, "checkpointUnavailable")
	}
	if err != nil {
		return true, err
	}
	r.observe(ctx, claim, AgentRunEvidence{Kind: "processing", Duration: input.Usage.Processing, At: r.Now()})
	if input.ConfirmationWait > 0 {
		r.observe(ctx, claim, AgentRunEvidence{Kind: "confirmation_wait", Duration: input.ConfirmationWait, At: r.Now()})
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
		return true, r.fail(ctx, claim, input.ConfirmationWait, "profileUnavailable")
	}

	if err := r.Store.BeginAgentStage(stageCtx, claim); err != nil {
		return true, err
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
			data.retain(latest)
			if err := r.commit(ctx, claim, input.ConfirmationWait, &data, progress); err != nil {
				return err
			}
			latest = data
			return nil
		},
		Dispatch: func(ctx context.Context, request AgentDispatchRequest, call AgentDispatchCall) error {
			if call == nil {
				return errors.New("agent dispatch is missing its work")
			}
			return r.dispatch(ctx, claim, profile.Model, request, func(ctx context.Context) ([]AgentAttemptReport, error) {
				outcomes, err := call(ctx)
				reports := make([]AgentAttemptReport, len(outcomes))
				for i, outcome := range outcomes {
					reports[i].Outcome = outcome
				}
				return reports, err
			})
		},
		DispatchObserved: func(ctx context.Context, request AgentDispatchRequest, call func(context.Context) ([]AgentAttemptReport, error)) error {
			return r.dispatch(ctx, claim, profile.Model, request, call)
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
		return true, errors.New("agent stage did not return a stage outcome")
	}
	if output.Data != nil {
		candidate := output.Data.ForSelection(claim.SelectionRevision)
		candidate.retain(latest)
		latest = candidate
	}
	if output.Progress.State == "awaiting_confirmation" && !latest.Proposal.Confirmable() {
		return true, ErrAgentProposalNotConfirmable
	}
	if output.Progress.State == "completed" && (latest.Result == nil || latest.Result.Value.Validation != "valid") {
		return true, errors.New("agent stage completion requires a valid checked result")
	}
	return true, r.commit(ctx, claim, input.ConfirmationWait, &latest, output.Progress)
}

func (p AgentExecutionProfile) matches(version string) bool {
	return strings.TrimSpace(version) != "" && p.Version == version &&
		strings.TrimSpace(p.Provider) != "" && strings.TrimSpace(p.Model) != "" &&
		strings.TrimSpace(p.PromptRevision) != "" && strings.TrimSpace(p.ToolSchemaRevision) != ""
}

func (r AgentStageRunner) dispatch(ctx context.Context, claim AgentClaim, model string, request AgentDispatchRequest, call func(context.Context) ([]AgentAttemptReport, error)) error {
	operation := request.Operation.EvidenceName()
	if request.Operation != AgentModelAttempt {
		model = ""
	}
	if call == nil {
		return errors.New("agent dispatch is missing its work")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	reservation, err := r.Store.ReserveDispatch(ctx, claim, request)
	if err != nil {
		return err
	}
	AgentDebug(ctx, "planning dispatch reserved",
		slog.Int64("event", reservation.FirstEventNo),
		slog.Int("tool_attempts_left", AgentToolAttemptLimit-reservation.Usage.ToolAttempts),
		slog.Int("repairs_left", AgentRepairRoundLimit-reservation.Usage.RepairRounds),
		slog.Int64("unreserved_processing_ms", max(0, AgentProcessingLimit-reservation.Usage.Processing).Milliseconds()))
	remaining := reservation.Deadline.Sub(r.Now())
	if remaining <= 0 || ctx.Err() != nil {
		return ErrAgentStageInterrupted
	}
	dispatchCtx, cancel := context.WithTimeout(ctx, remaining)
	startedAt := r.Now()
	reports, callErr := call(dispatchCtx)
	completedAt := r.Now()
	cancel()
	// Read before the deadline check below replaces the call's error.
	timedOut := errors.Is(callErr, context.DeadlineExceeded) || completedAt.After(reservation.Deadline)
	failure := dispatchFailure(request.Operation, timedOut, callErr)
	if len(reports) == 0 {
		// Recovery keeps the reservation when there is no reliable outcome.
		r.observe(ctx, claim, AgentRunEvidence{Kind: "dispatch", EventNo: reservation.FirstEventNo, Outcome: "unknown", At: completedAt,
			Operation: operation, Model: model, Failure: failure, TimedOut: timedOut})
		return ErrAgentStageInterrupted
	}
	outcomes := make([]AgentAttemptOutcome, len(reports))
	evidence := make([]AgentAttemptEvidence, len(reports))
	for i, report := range reports {
		outcomes[i], evidence[i] = report.Outcome, report.Evidence.Sanitized()
	}
	if completedAt.After(reservation.Deadline) {
		for i, outcome := range outcomes {
			if outcome == AgentAttemptSucceeded {
				outcomes[i] = AgentAttemptFailed
			}
		}
		callErr = AgentProcessingLimitReached
	}
	if err := r.Store.SettleDispatch(ctx, claim, reservation, AgentDispatchSettlement{
		CompletedAt: completedAt, Outcomes: outcomes, Evidence: evidence,
	}); err != nil {
		return err
	}
	for i, outcome := range outcomes {
		event := AgentRunEvidence{
			Kind: "dispatch", EventNo: reservation.FirstEventNo + int64(i), Outcome: string(outcome),
			At: completedAt, Duration: completedAt.Sub(startedAt), Attempt: evidence[i],
			Operation: operation, Model: model, TimedOut: timedOut && i == 0,
		}
		if outcome == AgentAttemptFailed {
			event.Failure = failure
		}
		event = r.observe(ctx, claim, event)
		if r.IsolatedAttempts != nil {
			// The evaluation record holds the call as it was made, including a
			// tool name that product evidence drops.
			made := event
			made.Attempt.Tool = reports[i].Evidence.Tool
			r.IsolatedAttempts(made, slices.Clone(reports[i].OriginalArguments))
		}
	}
	return callErr
}

// dispatchFailure names why a model call failed. Other operations have no
// failure kind.
func dispatchFailure(operation AgentOperation, timedOut bool, err error) string {
	if operation != AgentModelAttempt {
		return ""
	}
	if timedOut {
		return "timeout"
	}
	var failure *AgentModelError
	if errors.As(err, &failure) {
		return failure.Failure.EvidenceName()
	}
	return ""
}

func (r AgentStageRunner) fail(ctx context.Context, claim AgentClaim, confirmationWait time.Duration, code string) error {
	return r.commit(ctx, claim, confirmationWait, nil, AgentProgress{Milestone: "finished", State: "failed", Outcome: code})
}

// commit saves progress. A terminal state also reports the run's committed
// processing time and the waits before this claim, once per run.
func (r AgentStageRunner) commit(ctx context.Context, claim AgentClaim, confirmationWait time.Duration, data *AgentStageData, progress AgentProgress) error {
	if err := progress.ValidateFor(claim.Stage); err != nil {
		return err
	}
	if data != nil {
		if err := data.Validate(); err != nil {
			return err
		}
	}
	usage, err := r.Store.CommitAgentStage(ctx, claim, data, progress)
	if err != nil {
		return err
	}
	r.notify(claim.RunID)
	kind := "progress"
	if data != nil {
		kind = "checkpoint"
	}
	outcome := progress.Outcome
	if outcome == "" {
		outcome = progress.Milestone
	}
	r.observe(ctx, claim, AgentRunEvidence{Kind: kind, Outcome: outcome, At: r.Now()})
	switch progress.State {
	case "completed", "limited", "failed":
		r.observe(ctx, claim, AgentRunEvidence{
			Kind: "terminal", State: progress.State, Outcome: progress.Outcome, At: r.Now(),
			ActiveProcessing: usage.Processing, QueueWait: claim.QueueWait, ConfirmationWait: confirmationWait,
		})
	}
	return nil
}

func (r AgentStageRunner) observe(ctx context.Context, claim AgentClaim, event AgentRunEvidence) AgentRunEvidence {
	event.RunID, event.Stage, event.StageRevision = claim.RunID, claim.Stage, claim.StageRevision
	if claim.SelectionRevision != nil {
		revision := *claim.SelectionRevision
		event.SelectionRevision = &revision
	}
	if r.Evidence != nil {
		r.Evidence(ctx, event)
	}
	return event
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
		result := cloneAgentResult(*matching)
		d.Result = &result
	}
	d.Results = agentResultsOf(d.Results, revision)
	d.Rejected = d.Rejected.forSelection(revision)
	d.DraftTarget, d.Published = d.DraftTarget.forSelection(revision), d.Published.forSelection(revision)
	// The proposal of a selection revision is read from its own row.
	if revision != nil {
		d.Proposal = nil
	} else if d.Proposal != nil {
		d.Proposal = d.Proposal.clone()
	}
	return d
}

func (d AgentStageData) Validate() error {
	for _, id := range d.CheckedPlaceIDs {
		if !placeIDPattern.MatchString(id) {
			return ErrAgentCheckpointInvalid
		}
	}
	if d.Proposal != nil {
		if err := d.Proposal.validate(); err != nil {
			return err
		}
	}
	if d.Result != nil {
		if err := validateAgentResult(*d.Result); err != nil {
			return err
		}
	}
	if r := d.Rejected; r != nil && (r.SelectionRevision <= 0 || len(r.OutputErrors)+len(r.DraftErrors) == 0) {
		return ErrAgentCheckpointInvalid
	}
	if err := d.validateApplication(); err != nil {
		return err
	}
	order := 0
	for _, result := range d.Results {
		if err := validateAgentResult(result); err != nil {
			return err
		}
		// Every kept result was checked for a selection, in this order.
		if result.SelectionRevision == nil || agentCheckOrder(result.Value) <= order {
			return ErrAgentCheckpointInvalid
		}
		order = agentCheckOrder(result.Value)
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
		if c.Stage == "" && len(c.Data.CheckedPlaceIDs) == 0 && c.Data.Result == nil && c.Data.Proposal == nil {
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
