package planning

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestAgentAllowanceCountsTheWholeToolBatch(t *testing.T) {
	usage := AgentUsage{ToolAttempts: 9, Processing: 10 * time.Second}
	// One accepted lookup and one rejected request both need allowance.
	decision, err := usage.Allow(AgentOptionalToolBatch, 2)
	if !errors.Is(err, AgentToolLimitReached) || decision != (AgentWorkAllowance{}) {
		t.Fatalf("oversized batch = %+v, %v, want zero authorized attempts", decision, err)
	}

	usage.ToolAttempts--
	decision, err = usage.Allow(AgentOptionalToolBatch, 2)
	if err != nil || decision.ToolAttempts != 2 || decision.ProcessingLeft != 80*time.Second {
		t.Fatalf("batch that leaves both checks = %+v, %v", decision, err)
	}
	if _, err := usage.Allow(AgentOptionalToolBatch, math.MaxInt); !errors.Is(err, AgentToolLimitReached) {
		t.Fatalf("oversized tool count = %v", err)
	}
}

func TestAgentAllowanceAllowsTheLastRequiredChecks(t *testing.T) {
	usage := AgentUsage{ToolAttempts: 10, RepairRounds: 2, Processing: 89 * time.Second}
	start := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
	cost, err := usage.Allow(AgentCostCheck, 0)
	if err != nil || cost != (AgentWorkAllowance{ToolAttempts: 1, ProcessingLeft: time.Second}) {
		t.Fatalf("cost check = %+v, %v", cost, err)
	}
	usage.ToolAttempts += cost.ToolAttempts
	costDone := start.Add(250 * time.Millisecond)
	usage, err = usage.WithProcessingSince(start, costDone)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := usage.Allow(AgentCostCheck, 0); !errors.Is(err, AgentToolLimitReached) {
		t.Fatalf("started a new check pair with one slot: %v", err)
	}
	validation, err := usage.Allow(AgentValidationCheck, 0)
	if err != nil || validation != (AgentWorkAllowance{ToolAttempts: 1, ProcessingLeft: 750 * time.Millisecond}) {
		t.Fatalf("last validation = %+v, %v", validation, err)
	}
	usage.ToolAttempts += validation.ToolAttempts
	if usage.ToolAttempts != 12 {
		t.Fatalf("completed checks used %d attempts, want 12", usage.ToolAttempts)
	}
	if decision, err := usage.Allow(AgentValidationCheck, 0); !errors.Is(err, AgentToolLimitReached) || decision != (AgentWorkAllowance{}) {
		t.Fatalf("additional validation = %+v, %v", decision, err)
	}
	// A validation that returned successfully may complete at the deadline.
	// Only an additional dispatch is blocked once the time is charged.
	usage, err = usage.WithProcessingSince(costDone, start.Add(time.Second))
	if err != nil || usage.Processing != AgentProcessingLimit {
		t.Fatalf("usage after final validation = %+v, %v", usage, err)
	}
	completed := AgentProgress{Milestone: "finished", State: "completed"}
	if err := completed.ValidateFor("generation"); err != nil {
		t.Fatal(err)
	}
}

func TestAgentAllowanceGuardsRepairAndModelWork(t *testing.T) {
	usage := AgentUsage{ToolAttempts: 10, RepairRounds: 1}
	repair, err := usage.Allow(AgentRepairRound, 0)
	if err != nil || repair.ToolAttempts != 0 || repair.RepairRounds != 1 {
		t.Fatalf("second repair = %+v, %v", repair, err)
	}
	if model, err := usage.Allow(AgentModelAttempt, 0); err != nil || model.ToolAttempts != 0 ||
		model.ProcessingLeft != AgentProcessingLimit {
		t.Fatalf("model with both checks still available = %+v, %v", model, err)
	}
	usage.RepairRounds += repair.RepairRounds
	if _, err := usage.Allow(AgentRepairRound, 0); !errors.Is(err, AgentRepairLimitReached) {
		t.Fatalf("third repair = %v", err)
	}
	usage = AgentUsage{ToolAttempts: 11}
	for _, operation := range []AgentOperation{AgentRepairRound, AgentModelAttempt} {
		if _, err := usage.Allow(operation, 0); !errors.Is(err, AgentToolLimitReached) {
			t.Errorf("operation %d with one check slot = %v", operation, err)
		}
	}
}

func TestAgentAllowanceCountsOnlyActiveProcessingAcrossRecovery(t *testing.T) {
	start := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
	proposalEnd := start.Add(10 * time.Second)
	stored, err := (AgentUsage{ToolAttempts: 4}).WithProcessingSince(start, proposalEnd)
	if err != nil || stored.Processing != 10*time.Second {
		t.Fatalf("proposal usage = %+v, %v", stored, err)
	}
	// Reload the committed usage after confirmation and a capacity wait.
	resume := proposalEnd.Add(5 * time.Minute)
	waiting, err := stored.WithProcessingSince(time.Time{}, resume)
	if err != nil || waiting != stored {
		t.Fatalf("confirmation/capacity wait usage = %+v, %v", waiting, err)
	}
	// Six optional calls and the required pair can still fit in eight slots.
	remaining, err := waiting.Allow(AgentOptionalToolBatch, 6)
	if err != nil || remaining.ProcessingLeft != 80*time.Second {
		t.Fatalf("resumed budget = %+v, %v", remaining, err)
	}
	// Active work and a dependency wait run against the same active interval.
	active, err := waiting.WithProcessingSince(resume, resume.Add(79*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	check, err := active.Allow(AgentCostCheck, 0)
	if err != nil || check.ProcessingLeft != time.Second {
		t.Fatalf("active processing left = %+v, %v", check, err)
	}
	for _, elapsed := range []time.Duration{80 * time.Second, 81 * time.Second} {
		exhausted, err := waiting.WithProcessingSince(resume, resume.Add(elapsed))
		if err != nil || exhausted.Processing != AgentProcessingLimit {
			t.Fatalf("exhausted usage = %+v, %v", exhausted, err)
		}
		if _, err := exhausted.Allow(AgentCostCheck, 0); !errors.Is(err, AgentProcessingLimitReached) {
			t.Fatalf("check after deadline = %v", err)
		}
	}
}

func TestAgentAllowanceClassifiesProviderFailures(t *testing.T) {
	usage := AgentUsage{Processing: 85 * time.Second}
	for _, tc := range []struct {
		name    string
		failure AgentProviderFailure
		wait    time.Duration
		retry   time.Duration
		state   string
		reason  string
	}{
		{name: "throttle fits", failure: AgentProviderThrottled, wait: 2 * time.Second, retry: 3 * time.Second},
		{name: "retry immediately", failure: AgentProviderThrottled, retry: 5 * time.Second},
		{name: "throttle exactly consumes time", failure: AgentProviderThrottled, wait: 5 * time.Second, state: "limited", reason: "processingLimit"},
		{name: "throttle exceeds time", failure: AgentProviderThrottled, wait: 6 * time.Second, state: "limited", reason: "processingLimit"},
		{name: "provider quota", failure: AgentProviderQuotaExhausted, state: "limited", reason: "providerLimit"},
		{name: "spending cap", failure: AgentProviderSpendCapReached, state: "limited", reason: "providerLimit"},
		{name: "recoverable dependency failure", failure: AgentProviderUnavailable, state: "failed", reason: "providerUnavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := usage.AfterProviderFailure(tc.failure, tc.wait)
			if err != nil || got.RetryTime != tc.retry || got.Progress.State != tc.state || got.Progress.Outcome != tc.reason {
				t.Fatalf("decision = %+v, %v", got, err)
			}
			if tc.retry > 0 && got.RetryAfter != tc.wait {
				t.Fatalf("provider wait = %v, want %v", got.RetryAfter, tc.wait)
			}
		})
	}
	usage.ToolAttempts = 11
	got, err := usage.AfterProviderFailure(AgentProviderThrottled, time.Second)
	if err != nil || got.RetryTime != 0 || got.Progress != AgentToolLimitReached.Progress() {
		t.Fatalf("throttle with one tool slot left = %+v, %v", got, err)
	}
}

func TestAgentLimitOutcomeKeepsOnlyTheCurrentSelectionResult(t *testing.T) {
	current, revised, same := int64(3), int64(4), int64(3)
	outcome := AgentToolLimitReached.Progress()
	if outcome != (AgentProgress{State: "limited", Milestone: "finished", Outcome: "toolLimit"}) ||
		outcome.ValidateFor("generation") != nil {
		t.Fatalf("unsafe or invalid limit outcome: %+v", outcome)
	}
	available := &AgentAvailableResult[string]{SelectionRevision: &current, Value: "checked draft supplied by the stage"}
	if got := available.ForSelection(&same); got != available {
		t.Fatalf("current selection did not retain the stage result: %+v", got)
	}
	if got := available.ForSelection(&revised); got != nil {
		t.Fatalf("new selection retained a prior result: %+v", got)
	}
	if got := available.ForSelection(nil); got != nil {
		t.Fatalf("proposal retained a selection-bound result: %+v", got)
	}
	partial := &AgentAvailableResult[string]{Value: "safe proposal preview"}
	if partial.ForSelection(nil) != partial || partial.ForSelection(&current) != nil {
		t.Fatal("proposal preview must stay in the unconfirmed stage")
	}
	var missing *AgentAvailableResult[string]
	if missing.ForSelection(nil) != nil {
		t.Fatal("an absent result must stay absent")
	}
}

func TestAgentAllowanceRejectsInvalidInputs(t *testing.T) {
	for _, usage := range []AgentUsage{
		{ToolAttempts: -1}, {ToolAttempts: 13}, {RepairRounds: -1},
		{RepairRounds: 3}, {Processing: -1}, {Processing: 91 * time.Second},
	} {
		if _, err := usage.Allow(AgentModelAttempt, 0); err == nil {
			t.Errorf("accepted invalid usage %+v", usage)
		}
	}
	var usage AgentUsage
	if _, err := usage.WithProcessingSince(time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC), time.Time{}); err == nil {
		t.Error("accepted a clock before processing started")
	}
	if _, err := usage.Allow(AgentOptionalToolBatch, 0); err == nil {
		t.Error("accepted an empty tool batch")
	}
	if _, err := usage.Allow(AgentModelAttempt, -1); err == nil {
		t.Error("accepted a negative tool count")
	}
	if _, err := usage.Allow(0, 0); err == nil {
		t.Error("accepted an unknown operation")
	}
	if _, err := usage.AfterProviderFailure(AgentProviderThrottled, -1); err == nil {
		t.Error("accepted a negative retry wait")
	}
}
