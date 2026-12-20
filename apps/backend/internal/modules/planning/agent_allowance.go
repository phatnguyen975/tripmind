package planning

import (
	"errors"
	"time"
)

const (
	AgentToolAttemptLimit = 12
	AgentRepairRoundLimit = 2
	AgentProcessingLimit  = 90 * time.Second

	mandatoryAgentChecks = 2
)

// AgentUsage records cumulative charges across stages, including reservations
// whose dispatch outcomes remain unknown.
type AgentUsage struct {
	ToolAttempts int
	RepairRounds int
	Processing   time.Duration
}

type AgentOperation uint8

const (
	AgentModelAttempt AgentOperation = iota + 1
	AgentOptionalToolBatch
	AgentRepairRound
	AgentCostCheck
	AgentValidationCheck
)

// EvidenceName is the bounded operation label of dispatch evidence.
func (o AgentOperation) EvidenceName() string {
	switch o {
	case AgentModelAttempt:
		return "model"
	case AgentOptionalToolBatch:
		return "tools"
	case AgentRepairRound:
		return "repair"
	case AgentCostCheck:
		return "cost_check"
	case AgentValidationCheck:
		return "validation"
	default:
		return ""
	}
}

type AgentWorkAllowance struct {
	ToolAttempts   int
	RepairRounds   int
	ProcessingLeft time.Duration
}

// AgentLimit is a safe outcome code for work prohibited by a run or provider limit.
type AgentLimit string

const (
	AgentToolLimitReached       AgentLimit = "toolLimit"
	AgentRepairLimitReached     AgentLimit = "repairLimit"
	AgentProcessingLimitReached AgentLimit = "processingLimit"
	AgentProviderLimitReached   AgentLimit = "providerLimit"
)

func (l AgentLimit) Error() string { return string(l) }

func (l AgentLimit) Progress() AgentProgress {
	return AgentProgress{Milestone: "finished", State: "limited", Outcome: string(l)}
}

// WithProcessingSince adds time since the last accounting boundary. Use a zero
// start while waiting for confirmation or an executor slot. During processing,
// the interval includes dependency waits. Already charged reservations belong
// in the receiver and must start a fresh interval when accounted for.
func (u AgentUsage) WithProcessingSince(activeSince, now time.Time) (AgentUsage, error) {
	if err := u.validate(); err != nil {
		return AgentUsage{}, err
	}
	if activeSince.IsZero() {
		return u, nil
	}
	if now.Before(activeSince) {
		return AgentUsage{}, errors.New("processing clock precedes the active Agent interval")
	}
	u.Processing += min(now.Sub(activeSince), AgentProcessingLimit-u.Processing)
	return u, nil
}

// Allow returns the charges for the whole operation and the maximum processing
// time available for it. A backend cost check starts the mandatory pair, and a
// backend validation check completes the pair. The caller verifies that
// sequence for the current draft. Optional batches include rejected requests
// in batchSize, and only optional batches supply a nonzero batchSize.
func (u AgentUsage) Allow(operation AgentOperation, batchSize int) (AgentWorkAllowance, error) {
	if err := u.validate(); err != nil {
		return AgentWorkAllowance{}, err
	}
	if batchSize < 0 || (operation == AgentOptionalToolBatch) != (batchSize > 0) {
		return AgentWorkAllowance{}, errors.New("invalid Agent tool batch size")
	}

	allowance := AgentWorkAllowance{ProcessingLeft: AgentProcessingLimit - u.Processing}
	heldChecks := mandatoryAgentChecks
	switch operation {
	case AgentModelAttempt:
	case AgentOptionalToolBatch:
		allowance.ToolAttempts = batchSize
	case AgentRepairRound:
		allowance.RepairRounds = 1
	case AgentCostCheck:
		allowance.ToolAttempts = 1
		heldChecks = 1
	case AgentValidationCheck:
		allowance.ToolAttempts = 1
		heldChecks = 0
	default:
		return AgentWorkAllowance{}, errors.New("unknown Agent allowance operation")
	}

	if allowance.ProcessingLeft == 0 {
		return AgentWorkAllowance{}, AgentProcessingLimitReached
	}
	if allowance.RepairRounds > AgentRepairRoundLimit-u.RepairRounds {
		return AgentWorkAllowance{}, AgentRepairLimitReached
	}
	if allowance.ToolAttempts > AgentToolAttemptLimit-u.ToolAttempts-heldChecks {
		return AgentWorkAllowance{}, AgentToolLimitReached
	}
	return allowance, nil
}

func (u AgentUsage) validate() error {
	if u.ToolAttempts < 0 || u.ToolAttempts > AgentToolAttemptLimit ||
		u.RepairRounds < 0 || u.RepairRounds > AgentRepairRoundLimit ||
		u.Processing < 0 || u.Processing > AgentProcessingLimit {
		return errors.New("invalid cumulative Agent usage")
	}
	return nil
}

// AgentProviderFailure is classified by the adapter, independently of any
// raw provider message or response body.
type AgentProviderFailure uint8

const (
	AgentProviderThrottled AgentProviderFailure = iota + 1
	AgentProviderQuotaExhausted
	AgentProviderSpendCapReached
	AgentProviderUnavailable
)

type AgentProviderDecision struct {
	RetryAfter time.Duration
	RetryTime  time.Duration
	Progress   AgentProgress
}

// AfterProviderFailure returns either a terminal progress outcome or time for
// a new model attempt after a provider-directed wait. The caller must account
// for the actual wait and authorize the new dispatch again before sending it.
func (u AgentUsage) AfterProviderFailure(failure AgentProviderFailure, wait time.Duration) (AgentProviderDecision, error) {
	if err := u.validate(); err != nil {
		return AgentProviderDecision{}, err
	}
	if wait < 0 {
		return AgentProviderDecision{}, errors.New("invalid Agent provider retry wait")
	}
	switch failure {
	case AgentProviderQuotaExhausted, AgentProviderSpendCapReached:
		return AgentProviderDecision{Progress: AgentProviderLimitReached.Progress()}, nil
	case AgentProviderUnavailable:
		return AgentProviderDecision{
			Progress: AgentProgress{Milestone: "finished", State: "failed", Outcome: "providerUnavailable"},
		}, nil
	case AgentProviderThrottled:
		allowance, err := u.Allow(AgentModelAttempt, 0)
		if err != nil {
			var limit AgentLimit
			if errors.As(err, &limit) {
				return AgentProviderDecision{Progress: limit.Progress()}, nil
			}
			return AgentProviderDecision{}, err
		}
		if wait >= allowance.ProcessingLeft {
			return AgentProviderDecision{Progress: AgentProcessingLimitReached.Progress()}, nil
		}
		return AgentProviderDecision{RetryAfter: wait, RetryTime: allowance.ProcessingLeft - wait}, nil
	default:
		return AgentProviderDecision{}, errors.New("unknown Agent provider failure")
	}
}

// AgentAvailableResult carries a checked result or safe preview selected by the
// stage. A nil selection revision denotes a proposal-stage result.
type AgentAvailableResult[T any] struct {
	SelectionRevision *int64 `json:"selectionRevision"`
	Value             T      `json:"value"`
}

func (r *AgentAvailableResult[T]) ForSelection(revision *int64) *AgentAvailableResult[T] {
	if r == nil || (r.SelectionRevision == nil) != (revision == nil) {
		return nil
	}
	if revision != nil && *r.SelectionRevision != *revision {
		return nil
	}
	return r
}
