package planning

import (
	"context"
	"fmt"
	"testing"
	"time"
)

var evidenceProfile = AgentExecutionProfile{Version: "pinned", Provider: "fake", Model: "fixture-model",
	PromptRevision: "prompt-1", ToolSchemaRevision: "tools-1"}

// committedUsageStore reports a committed usage that differs from the
// usage loaded at the claim, as a store that charges time at commit does.
type committedUsageStore struct {
	isolatedAgentStageStore
	committed AgentUsage
}

func (s *committedUsageStore) CommitAgentStage(ctx context.Context, claim AgentClaim, data *AgentStageData, progress AgentProgress) (AgentUsage, error) {
	if _, err := s.isolatedAgentStageStore.CommitAgentStage(ctx, claim, data, progress); err != nil {
		return AgentUsage{}, err
	}
	return s.committed, nil
}

func runEvidenceStage(t *testing.T, store AgentStageStore, execute func(context.Context, AgentStage) (AgentStageOutput, error)) []AgentRunEvidence {
	t.Helper()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	var events []AgentRunEvidence
	runner := AgentStageRunner{
		Store: store, Now: func() time.Time { return now }, Execute: execute,
		ResolveProfile: func(context.Context, string) (AgentExecutionProfile, error) { return evidenceProfile, nil },
		Evidence:       func(_ context.Context, event AgentRunEvidence) { events = append(events, event) },
	}
	if _, err := runner.RunOne(t.Context(), 1, time.Minute); err != nil {
		t.Fatalf("run the stage: %v", err)
	}
	return events
}

func evidenceClaim() AgentClaim {
	return AgentClaim{RunID: "run", Stage: "generation", StageRevision: 1, ProfileVersion: evidenceProfile.Version,
		ExpiresAt: time.Date(2026, 12, 20, 9, 1, 0, 0, time.UTC)}
}

func TestAgentDispatchEvidenceNamesOperationAndModel(t *testing.T) {
	cached, negative := int64(120), int64(-1)
	store := &isolatedAgentStageStore{claim: evidenceClaim()}
	work := []struct {
		operation AgentOperation
		cache     *int64
	}{{AgentModelAttempt, &cached}, {AgentRepairRound, nil}, {AgentModelAttempt, &negative}, {AgentValidationCheck, nil}, {AgentCostCheck, nil}}
	events := runEvidenceStage(t, store, func(ctx context.Context, stage AgentStage) (AgentStageOutput, error) {
		for _, item := range work {
			err := stage.DispatchObserved(ctx, AgentDispatchRequest{Operation: item.operation, Window: time.Second},
				func(context.Context) ([]AgentAttemptReport, error) {
					return []AgentAttemptReport{{Outcome: AgentAttemptSucceeded, Evidence: AgentAttemptEvidence{CacheReadTokens: item.cache}}}, nil
				})
			if err != nil {
				return AgentStageOutput{}, err
			}
		}
		return AgentStageOutput{Progress: AgentRepairLimitReached.Progress()}, nil
	})

	var dispatches []AgentRunEvidence
	for _, event := range events {
		if event.Kind == "dispatch" {
			dispatches = append(dispatches, event)
		}
	}
	want := []struct{ operation, model string }{
		{"model", "fixture-model"}, {"repair", ""}, {"model", "fixture-model"}, {"validation", ""}, {"cost_check", ""},
	}
	if len(dispatches) != len(want) {
		t.Fatalf("dispatch evidence = %d events, want %d", len(dispatches), len(want))
	}
	for i, event := range dispatches {
		if event.Operation != want[i].operation || event.Model != want[i].model {
			t.Errorf("dispatch %d = (%q, %q), want (%q, %q)", i, event.Operation, event.Model, want[i].operation, want[i].model)
		}
	}
	if got := dispatches[0].Attempt.CacheReadTokens; got == nil || *got != cached {
		t.Errorf("reported cache reads = %v, want %d", got, cached)
	}
	if got := dispatches[2].Attempt.CacheReadTokens; got != nil {
		t.Errorf("negative cache reads = %d, want them dropped", *got)
	}
}

func TestAgentTerminalEvidenceCarriesCommittedUsageAndWaits(t *testing.T) {
	for _, tc := range []struct {
		name     string
		progress AgentProgress
	}{
		{"limited", AgentRepairLimitReached.Progress()},
		{"failed", AgentProgress{Milestone: "finished", State: "failed", Outcome: "invalidModelOutput"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claim := evidenceClaim()
			claim.QueueWait = 3 * time.Second
			store := &committedUsageStore{
				isolatedAgentStageStore: isolatedAgentStageStore{claim: claim,
					input: AgentStageInput{ConfirmationWait: 90 * time.Second, Usage: AgentUsage{Processing: 2 * time.Second}}},
				committed: AgentUsage{Processing: 41500 * time.Millisecond},
			}
			events := runEvidenceStage(t, store, func(context.Context, AgentStage) (AgentStageOutput, error) {
				return AgentStageOutput{Progress: tc.progress}, nil
			})
			var terminal []AgentRunEvidence
			for _, event := range events {
				if event.Kind == "terminal" {
					terminal = append(terminal, event)
				}
			}
			if len(terminal) != 1 {
				t.Fatalf("terminal evidence = %d events, want 1", len(terminal))
			}
			got := terminal[0]
			if got.State != tc.progress.State || got.Outcome != tc.progress.Outcome || got.ActiveProcessing != 41500*time.Millisecond ||
				got.QueueWait != 3*time.Second || got.ConfirmationWait != 90*time.Second || got.RunID != "run" {
				t.Fatalf("terminal evidence = %+v", got)
			}
		})
	}
}

// settlingStore accepts any dispatch outcome.
type settlingStore struct{ isolatedAgentStageStore }

func (*settlingStore) SettleDispatch(context.Context, AgentClaim, AgentDispatchReservation, AgentDispatchSettlement) error {
	return nil
}

// FEAT-013-T02.4-AC-4
func TestAgentDispatchEvidenceNamesFailuresAndTimeouts(t *testing.T) {
	deadline := fmt.Errorf("model request: %w", context.DeadlineExceeded)
	work := []struct {
		operation AgentOperation
		outcome   AgentAttemptOutcome
		err       error
		failure   string
		timedOut  bool
	}{
		{AgentModelAttempt, AgentAttemptSucceeded, nil, "", false},
		{AgentModelAttempt, AgentAttemptFailed, &AgentModelError{Failure: AgentProviderQuotaExhausted}, "quota_exhausted", false},
		{AgentModelAttempt, AgentAttemptFailed, &AgentModelError{Failure: AgentProviderSpendCapReached}, "spend_cap_reached", false},
		{AgentModelAttempt, AgentAttemptFailed, &AgentModelError{Failure: AgentProviderThrottled}, "throttled", false},
		{AgentModelAttempt, AgentAttemptFailed, &AgentModelError{Failure: AgentProviderUnavailable}, "unavailable", false},
		{AgentModelAttempt, AgentAttemptFailed, deadline, "timeout", true},
		{AgentCostCheck, AgentAttemptFailed, deadline, "", true},
	}
	store := &settlingStore{isolatedAgentStageStore{claim: evidenceClaim()}}
	events := runEvidenceStage(t, store, func(ctx context.Context, stage AgentStage) (AgentStageOutput, error) {
		for _, item := range work {
			_ = stage.DispatchObserved(ctx, AgentDispatchRequest{Operation: item.operation, Window: time.Second},
				func(context.Context) ([]AgentAttemptReport, error) {
					return []AgentAttemptReport{{Outcome: item.outcome}}, item.err
				})
		}
		return AgentStageOutput{Progress: AgentProviderLimitReached.Progress()}, nil
	})
	var dispatches []AgentRunEvidence
	for _, event := range events {
		if event.Kind == "dispatch" {
			dispatches = append(dispatches, event)
		}
	}
	if len(dispatches) != len(work) {
		t.Fatalf("dispatch evidence = %d events, want %d", len(dispatches), len(work))
	}
	for i, event := range dispatches {
		if event.Failure != work[i].failure || event.TimedOut != work[i].timedOut {
			t.Errorf("dispatch %d = (%q, %v), want (%q, %v)", i, event.Failure, event.TimedOut, work[i].failure, work[i].timedOut)
		}
	}
}

// A timed-out batch is one timed-out dispatch, however many attempts it holds.
func TestAgentDispatchEvidenceMarksOneTimeoutPerBatch(t *testing.T) {
	store := &settlingStore{isolatedAgentStageStore{claim: evidenceClaim()}}
	events := runEvidenceStage(t, store, func(ctx context.Context, stage AgentStage) (AgentStageOutput, error) {
		_ = stage.DispatchObserved(ctx, AgentDispatchRequest{Operation: AgentOptionalToolBatch, BatchSize: 2, Window: time.Second},
			func(context.Context) ([]AgentAttemptReport, error) {
				return []AgentAttemptReport{{Outcome: AgentAttemptFailed}, {Outcome: AgentAttemptFailed}},
					fmt.Errorf("tool batch: %w", context.DeadlineExceeded)
			})
		return AgentStageOutput{Progress: AgentProcessingLimitReached.Progress()}, nil
	})
	var marked []bool
	for _, event := range events {
		if event.Kind == "dispatch" {
			marked = append(marked, event.TimedOut)
		}
	}
	if len(marked) != 2 || !marked[0] || marked[1] {
		t.Fatalf("batch timeout marks = %v, want [true false]", marked)
	}
}

// A claim of an expired lease did not wait in the queue, so it reports no
// queue wait; a claim from the queue reports its wait.
func TestAgentQueueWaitEvidenceOnlyForQueuedClaims(t *testing.T) {
	for _, tc := range []struct {
		name   string
		queued bool
		want   int
	}{{"from the queue", true, 1}, {"expired lease", false, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			claim := evidenceClaim()
			claim.Queued, claim.QueueWait = tc.queued, 2*time.Second
			events := runEvidenceStage(t, &isolatedAgentStageStore{claim: claim}, func(context.Context, AgentStage) (AgentStageOutput, error) {
				return AgentStageOutput{Progress: AgentRepairLimitReached.Progress()}, nil
			})
			var waits []AgentRunEvidence
			for _, event := range events {
				if event.Kind == "queue_wait" {
					waits = append(waits, event)
				}
			}
			if len(waits) != tc.want || (tc.want == 1 && waits[0].Duration != 2*time.Second) {
				t.Fatalf("queue wait evidence = %+v, want %d", waits, tc.want)
			}
		})
	}
}
