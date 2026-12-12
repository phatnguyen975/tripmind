package planning

import (
	"errors"
	"time"
)

const (
	AgentToolAttemptLimit = 12
	AgentRepairRoundLimit = 2
	AgentProcessingLimit  = 90 * time.Second
)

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

type AgentWorkAllowance struct {
	ToolAttempts   int
	RepairRounds   int
	ProcessingLeft time.Duration
}

type AgentLimit string

const (
	AgentToolLimitReached       AgentLimit = "toolLimit"
	AgentRepairLimitReached     AgentLimit = "repairLimit"
	AgentProcessingLimitReached AgentLimit = "processingLimit"
	AgentProviderLimitReached   AgentLimit = "providerLimit"
)

func (l AgentLimit) Error() string { return string(l) }

func (l AgentLimit) Progress() AgentProgress { return AgentProgress{} }

func (u AgentUsage) WithProcessingSince(activeSince, now time.Time) (AgentUsage, error) {
	return AgentUsage{}, errors.New("agent processing allowance is unavailable")
}

func (u AgentUsage) Allow(operation AgentOperation, batchSize int) (AgentWorkAllowance, error) {
	return AgentWorkAllowance{}, errors.New("agent work allowance is unavailable")
}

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

func (u AgentUsage) AfterProviderFailure(failure AgentProviderFailure, wait time.Duration) (AgentProviderDecision, error) {
	return AgentProviderDecision{}, errors.New("agent provider allowance is unavailable")
}

type AgentAvailableResult[T any] struct {
	SelectionRevision *int64
	Value             T
}

func (r *AgentAvailableResult[T]) ForSelection(revision *int64) *AgentAvailableResult[T] {
	return nil
}
