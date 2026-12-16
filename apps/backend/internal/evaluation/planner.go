package evaluation

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// Planner runs the shared planning stages on the requests of a batch.
type Planner struct {
	Debug   *slog.Logger
	Model   planning.AgentModel
	Profile planning.AgentExecutionProfile
	// Clock measures processing time; nil uses time.Now.
	Clock func() time.Time

	// reviewed returns the revision to confirm, given the current one. Only
	// tests set it, to act between a proposal and its confirmation.
	reviewed func(current int64) int64
	// intercept sees the reports of every dispatched call. Only tests set it,
	// to take time in a call or to lose its outcome.
	intercept func(planning.AgentDispatchRequest, []planning.AgentAttemptReport) []planning.AgentAttemptReport
}

// RequestRun is how one request ended.
type RequestRun struct {
	RequestID, RunID string
	// Attempts are the counted tool attempts in the order they were made.
	Attempts []ToolAttempt
	// State is the run state. Outcome is the safe code of a run that ended
	// without a result, or of a rejected confirmation.
	State, Outcome string
	Usage          planning.AgentUsage
	Selection      *planning.AgentConfirmedSelection
	Result         *planning.AgentAvailableResult[planning.AgentStageResult]
	// Elapsed is the measured processing time of both stages. Unlike the
	// charged time of Usage it has no cap.
	Elapsed time.Duration
	// Plan is the request's line of the plans file, or nil. Reason then says
	// why there is none.
	Plan   *Plan
	Reason string
	// Provider is what the provider stated that the model attempts used, or
	// nil.
	Provider *ProviderUsage
}

// claimLease bounds one stage. It exceeds the processing allowance, so the
// allowance is what limits a run.
const claimLease = 5 * time.Minute

// The codes of a rejected confirmation, as the application names them.
var confirmationRejections = []struct {
	err  error
	code string
}{
	{planning.ErrAgentSelectionStale, "agent-selection-stale"},
	{planning.ErrAgentSelectionNotConfirmable, "agent-selection-not-confirmable"},
	{planning.ErrAgentRunLimitReached, "agent-run-limit-reached"},
}

// Run runs every request of the batch in file order. A request that ends
// without a result does not stop the batch. An error does: a cancellation, a
// provider stop with requests left, or a failed request, which is returned last
// with the attempts that are on record.
func (p Planner) Run(ctx context.Context, batch Batch) ([]RequestRun, error) {
	runs := make([]RequestRun, 0, len(batch.Requests))
	for i, request := range batch.Requests {
		if err := ctx.Err(); err != nil {
			return runs, err
		}
		run, err := p.run(ctx, batch, request)
		runs = append(runs, run)
		if err != nil {
			return runs, fmt.Errorf("request %s: %w", request.ID, err)
		}
		// A request can end normally although the batch was cancelled in it.
		if err := ctx.Err(); err != nil {
			return runs, err
		}
		// A spending cap or an exhausted quota: no further request may reach
		// the provider.
		if run.Outcome == string(planning.AgentProviderLimitReached) && i < len(batch.Requests)-1 {
			return runs, ErrProviderStopped
		}
	}
	return runs, nil
}

// run takes one request through the proposal, its confirmation and generation.
func (p Planner) run(ctx context.Context, batch Batch, request Request) (RequestRun, error) {
	record := RequestRun{RequestID: request.ID}
	scope, err := NewScope(batch, request, p.Clock)
	if err != nil {
		return record, err
	}
	stages := planning.NewAgentPlanningStages(planning.AgentStagePorts{
		Debug: p.Debug,
		Model: p.Model, Catalog: releaseFacts{scope.data}, Profile: scope.Profiles().Handle,
		Places: scope.Places(), Weather: scope.Weather(nil), Checks: scope.Checks(), Now: scope.Clock,
	})
	store := newRunStore(scope, p.Profile.Version)
	record.RunID = store.claim.RunID
	runner := planning.AgentStageRunner{
		Store: store, Now: scope.Clock, Execute: p.observed(stages.Execute, &record.Provider),
		ResolveProfile: func(context.Context, string) (planning.AgentExecutionProfile, error) { return p.Profile, nil },
		IsolatedAttempts: func(event planning.AgentRunEvidence, arguments json.RawMessage) {
			// Only the tool gateway states an origin, so a model turn and a
			// repair make no row.
			if event.Attempt.Origin != "" {
				record.Attempts = append(record.Attempts, toolAttempt(len(record.Attempts)+1, event, arguments))
			}
		},
	}
	// closeRecord adds how the run stands to its record.
	closeRecord := func(rejected string) RequestRun {
		record.State, record.Outcome, record.Usage = store.state, cmp.Or(rejected, store.outcome), store.usage
		record.Selection, record.Result = store.selection, store.checkpoint.Data.Result
		record.Elapsed = store.elapsed
		return record
	}
	stage := func() error {
		_, err := runner.RunOne(ctx, 1, claimLease)
		// A reservation that was not settled was counted, but nothing reliable
		// says what ran.
		if err != nil && store.pending != nil {
			return fmt.Errorf("%w: %w", ErrEvidenceIntegrity, err)
		}
		return err
	}
	if err := stage(); err != nil {
		return closeRecord(""), err
	}
	var rejected string
	if store.state == "awaiting_confirmation" {
		revision := currentRevision
		if p.reviewed != nil {
			revision = p.reviewed(revision)
		}
		if err := store.confirm(revision); err != nil {
			for _, rejection := range confirmationRejections {
				if errors.Is(err, rejection.err) {
					rejected = rejection.code
				}
			}
			if rejected == "" {
				return closeRecord(""), err
			}
		} else if err := stage(); err != nil {
			return closeRecord(""), err
		}
	}
	run := closeRecord(rejected)
	run.Plan, run.Reason, err = planOf(run)
	return run, err
}

// observed is execute with the provider usage of its model attempts summed.
func (p Planner) observed(execute func(context.Context, planning.AgentStage) (planning.AgentStageOutput, error), used **ProviderUsage,
) func(context.Context, planning.AgentStage) (planning.AgentStageOutput, error) {
	return func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
		dispatch := stage.DispatchObserved
		stage.DispatchObserved = func(ctx context.Context, request planning.AgentDispatchRequest, call func(context.Context) ([]planning.AgentAttemptReport, error)) error {
			return dispatch(ctx, request, func(ctx context.Context) ([]planning.AgentAttemptReport, error) {
				reports, err := call(ctx)
				if p.intercept != nil {
					reports = p.intercept(request, reports)
				}
				if request.Operation == planning.AgentModelAttempt {
					for _, report := range reports {
						*used = (*used).add(report.Evidence)
					}
				}
				return reports, err
			})
		}
		return execute(ctx, stage)
	}
}
