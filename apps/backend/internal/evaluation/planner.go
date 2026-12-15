package evaluation

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// Planner runs the shared planning stages on the requests of a batch.
type Planner struct {
	Model   planning.AgentModel
	Profile planning.AgentExecutionProfile
	// Clock measures processing time; nil uses time.Now.
	Clock func() time.Time

	// reviewed returns the revision to confirm, given the current one. Only
	// tests set it, to act between a proposal and its confirmation.
	reviewed func(current int64) int64
}

// RequestRun is how one request ended.
type RequestRun struct {
	RequestID string
	// State is the run state. Outcome is the safe code of a run that ended
	// without a result, or of a rejected confirmation.
	State, Outcome string
	Usage          planning.AgentUsage
	Selection      *planning.AgentConfirmedSelection
	Result         *planning.AgentAvailableResult[planning.AgentStageResult]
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
// without a result does not stop the batch; an error does.
func (p Planner) Run(ctx context.Context, batch Batch) ([]RequestRun, error) {
	runs := make([]RequestRun, 0, len(batch.Requests))
	for _, request := range batch.Requests {
		run, err := p.run(ctx, batch, request)
		if err != nil {
			return runs, fmt.Errorf("request %s: %w", request.ID, err)
		}
		runs = append(runs, run)
	}
	return runs, nil
}

// run takes one request through the proposal, its confirmation and generation.
func (p Planner) run(ctx context.Context, batch Batch, request Request) (RequestRun, error) {
	scope, err := NewScope(batch, request, p.Clock)
	if err != nil {
		return RequestRun{}, err
	}
	stages := planning.NewAgentPlanningStages(planning.AgentStagePorts{
		Model: p.Model, Catalog: releaseFacts{scope.data}, Profile: scope.Profiles().Handle,
		Places: scope.Places(), Weather: scope.Weather(nil), Checks: scope.Checks(), Now: scope.Clock,
	})
	store := newRunStore(scope, p.Profile.Version)
	runner := planning.AgentStageRunner{
		Store: store, Now: scope.Clock, Execute: stages.Execute,
		ResolveProfile: func(context.Context, string) (planning.AgentExecutionProfile, error) { return p.Profile, nil },
	}
	stage := func() error {
		_, err := runner.RunOne(ctx, 1, claimLease)
		return err
	}
	if err := stage(); err != nil {
		return RequestRun{}, err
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
				return RequestRun{}, err
			}
		} else if err := stage(); err != nil {
			return RequestRun{}, err
		}
	}
	return RequestRun{
		RequestID: request.ID, State: store.state, Outcome: cmp.Or(rejected, store.outcome), Usage: store.usage,
		Selection: store.selection, Result: store.checkpoint.Data.Result,
	}, nil
}
