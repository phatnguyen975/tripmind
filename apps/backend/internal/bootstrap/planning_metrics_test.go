package bootstrap

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/telemetry"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

const planningMeter = "tripmind/planning"

// collected reads every metric of the in-memory reader by name.
func collected(t *testing.T, memory *telemetry.Memory) map[string]metricdata.Aggregation {
	t.Helper()
	metrics, err := memory.Metrics(context.Background())
	if err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	byName := map[string]metricdata.Aggregation{}
	for _, scope := range metrics.ScopeMetrics {
		for _, m := range scope.Metrics {
			byName[m.Name] = m.Data
		}
	}
	return byName
}

// labels renders a data point's attributes as sorted k=v pairs.
func labels(set attribute.Set) string {
	var pairs []string
	for _, kv := range set.ToSlice() {
		pairs = append(pairs, string(kv.Key)+"="+kv.Value.AsString())
	}
	sort.Strings(pairs)
	return strings.Join(pairs, ",")
}

// counts returns an int64 counter's values by label set.
func counts(t *testing.T, metrics map[string]metricdata.Aggregation, name string) map[string]int64 {
	t.Helper()
	sum, ok := metrics[name].(metricdata.Sum[int64])
	if !ok {
		t.Errorf("metric %s = %T, want an int64 counter", name, metrics[name])
		return nil
	}
	values := map[string]int64{}
	for _, point := range sum.DataPoints {
		values[labels(point.Attributes)] = point.Value
	}
	return values
}

func sameCounts(got, want map[string]int64) bool {
	if len(got) != len(want) {
		return false
	}
	for key, value := range want {
		if got[key] != value {
			return false
		}
	}
	return true
}

func histogram(t *testing.T, metrics map[string]metricdata.Aggregation, name string) metricdata.HistogramDataPoint[float64] {
	t.Helper()
	data, ok := metrics[name].(metricdata.Histogram[float64])
	if !ok || len(data.DataPoints) != 1 {
		t.Fatalf("metric %s = %#v, want one float64 histogram point", name, metrics[name])
	}
	return data.DataPoints[0]
}

func scriptedRunEvents(runID string, queueWait time.Duration, dispatches []planning.AgentRunEvidence, terminal planning.AgentRunEvidence) []planning.AgentRunEvidence {
	events := []planning.AgentRunEvidence{{Kind: "queue_wait", Duration: queueWait}}
	for _, dispatch := range dispatches {
		dispatch.Kind = "dispatch"
		events = append(events, dispatch)
	}
	terminal.Kind = "terminal"
	events = append(events, terminal)
	for i := range events {
		events[i].RunID, events[i].Stage, events[i].At = runID, "generation", telemetryNow
	}
	return events
}

// FEAT-013-T02.4-AC-1
func TestPlanningMetricsDescribeScriptedRuns(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	emit := planningRunEvidence(tel.Logger, tel.TracerProvider.Tracer(planningMeter), tel.MeterProvider.Meter(planningMeter))
	violations := []planning.AgentEvidenceViolation{{Code: "closed_place"}, {Code: "over_budget"}}
	runs := [][]planning.AgentRunEvidence{
		scriptedRunEvents("8f1c2a4b-0000-439d-9e0f-000000000001", 2*time.Second, []planning.AgentRunEvidence{
			{Operation: "model", Model: "fixture-model", Outcome: "succeeded", Attempt: planning.AgentAttemptEvidence{
				InputTokens: int64Ref(1000), OutputTokens: int64Ref(200), CacheReadTokens: int64Ref(300), CostMicros: int64Ref(500)}},
			{Operation: "tools", Outcome: "succeeded", Attempt: planning.AgentAttemptEvidence{
				Tool: "search_places", Origin: "model", ArgumentsValid: boolRef(true)}},
			{Operation: "validation", Outcome: "rejected", Attempt: planning.AgentAttemptEvidence{
				Tool: "validate_plan", Origin: "backend", ArgumentsValid: boolRef(false), Violations: violations}},
			{Operation: "repair", Outcome: "succeeded"},
			{Operation: "model", Model: "fixture-model", Outcome: "succeeded", Attempt: planning.AgentAttemptEvidence{
				InputTokens: int64Ref(800), OutputTokens: int64Ref(100)}},
			{Operation: "validation", Outcome: "succeeded", Attempt: planning.AgentAttemptEvidence{
				Tool: "validate_plan", Origin: "backend", ArgumentsValid: boolRef(true)}},
		}, planning.AgentRunEvidence{State: "completed", Outcome: "", ActiveProcessing: 30 * time.Second}),
		scriptedRunEvents("8f1c2a4b-0000-439d-9e0f-000000000002", 5*time.Second, nil,
			planning.AgentRunEvidence{State: "limited", Outcome: "toolLimit", ActiveProcessing: 60 * time.Second}),
		scriptedRunEvents("8f1c2a4b-0000-439d-9e0f-000000000003", time.Second, []planning.AgentRunEvidence{
			{Operation: "model", Model: "fixture-model", Outcome: "failed", Failure: "unavailable"},
		}, planning.AgentRunEvidence{State: "failed", Outcome: "providerUnavailable", ActiveProcessing: 10 * time.Second}),
		// A timed-out run: its model call and a check run past their deadline.
		scriptedRunEvents("8f1c2a4b-0000-439d-9e0f-000000000004", 3*time.Second, []planning.AgentRunEvidence{
			{Operation: "model", Model: "fixture-model", Outcome: "failed", Failure: "timeout", TimedOut: true},
			{Operation: "cost_check", Outcome: "failed", TimedOut: true},
		}, planning.AgentRunEvidence{State: "limited", Outcome: "processingLimit", ActiveProcessing: 90 * time.Second}),
	}
	for _, run := range runs {
		for _, event := range run {
			emit(t.Context(), event)
		}
	}

	metrics := collected(t, memory)
	for name, want := range map[string]map[string]int64{
		"tripmind.planning.runs.finished":   {"state=completed": 1, "state=limited": 2, "state=failed": 1},
		"tripmind.planning.run.limit_exits": {"limit=toolLimit": 1, "limit=processingLimit": 1},
		"tripmind.planning.tool.attempts": {
			"arguments_valid=true,operation=tools": 1, "arguments_valid=false,operation=validation": 1,
			"arguments_valid=true,operation=validation": 1, "arguments_valid=unknown,operation=cost_check": 1,
		},
		"tripmind.planning.repair.rounds":            {"": 1},
		"tripmind.planning.violations.blocked":       {"": 2},
		"tripmind.planning.model.errors":             {"failure_kind=unavailable": 1, "failure_kind=timeout": 1},
		"tripmind.planning.dispatch.timeouts":        {"operation=model": 1, "operation=cost_check": 1},
		"tripmind.planning.model.tokens":             {"kind=input": 1800, "kind=output": 300, "kind=cache_read": 300},
		"tripmind.planning.model.spend":              {"": 500},
		"tripmind.planning.model.unknown_cost_calls": {"": 1},
	} {
		if got := counts(t, metrics, name); got != nil && !sameCounts(got, want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}

	active := histogram(t, metrics, "tripmind.planning.run.active_processing")
	edge := slices.Index(active.Bounds, 60)
	if active.Count != 4 || active.Sum != 190 || edge < 0 {
		t.Fatalf("active processing = count %d, sum %v, bounds %v; want 4, 190 and a 60 s edge", active.Count, active.Sum, active.Bounds)
	}
	var atOrBelowEdge uint64
	for _, count := range active.BucketCounts[:edge+1] {
		atOrBelowEdge += count
	}
	if atOrBelowEdge != 3 {
		t.Errorf("runs at or below 60 s = %d, want 3 (30 s, 10 s and exactly 60 s)", atOrBelowEdge)
	}
	if queue := histogram(t, metrics, "tripmind.planning.run.queue_delay"); queue.Count != 4 || queue.Sum != 11 {
		t.Errorf("queue delay = count %d, sum %v; want 4 and 11", queue.Count, queue.Sum)
	}
}

// BR-006: a cancelled run counts with its measured time, apart from the rest.
func TestPlanningMetricsCountCancelledRuns(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	emit := planningRunEvidence(tel.Logger, tel.TracerProvider.Tracer(planningMeter), tel.MeterProvider.Meter(planningMeter))
	emit(t.Context(), planning.AgentRunEvidence{RunID: "8f1c2a4b-0000-439d-9e0f-000000000005", Stage: "generation",
		Kind: "terminal", State: "cancelled", Outcome: "superseded", ActiveProcessing: 4 * time.Second, At: telemetryNow})

	metrics := collected(t, memory)
	if got, want := counts(t, metrics, "tripmind.planning.runs.finished"), map[string]int64{"state=cancelled": 1}; got != nil && !sameCounts(got, want) {
		t.Errorf("finished runs = %v, want %v", got, want)
	}
	if active := histogram(t, metrics, "tripmind.planning.run.active_processing"); active.Count != 1 || active.Sum != 4 {
		t.Errorf("active processing = count %d, sum %v; want 1 and 4", active.Count, active.Sum)
	}
}

// FEAT-013-T02.4-AC-2
func TestPlanningMetricsCountQuotaEvents(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	tracer, meter := tel.TracerProvider.Tracer(planningMeter), tel.MeterProvider.Meter(planningMeter)
	planningQuotaLimitChanged(tel.Logger, tracer, meter)(t.Context(), planning.AgentUsageLimitChangedEvent{
		Scope: planning.AgentUsageScopeIndividual, PreviousLimit: 5, NewLimit: 8, ChangedAt: telemetryNow})
	planningQuotaRejection(tel.Logger, tracer, meter)(t.Context(), planning.DailyAllowanceRejectedError{
		Scope: planning.AgentUsageScopeIndividual, DailyLimit: 8, AccountingDate: "2026-12-20", ResetAt: telemetryNow.Add(time.Hour)})

	want := map[string]int64{"event_type=limit_changed,scope=individual": 1, "event_type=quota_rejected,scope=individual": 1}
	if got := counts(t, collected(t, memory), "tripmind.planning.quota.events"); got != nil && !sameCounts(got, want) {
		t.Fatalf("quota events = %v, want %v", got, want)
	}
}

// FEAT-013-T02.4-AC-3: spend and calls of unknown cost.
func TestPlanningMetricsSumKnownSpend(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	emit := planningRunEvidence(tel.Logger, tel.TracerProvider.Tracer(planningMeter), tel.MeterProvider.Meter(planningMeter))
	for _, call := range []planning.AgentRunEvidence{
		{Outcome: "succeeded", Attempt: planning.AgentAttemptEvidence{CostMicros: int64Ref(410)}},
		{Outcome: "succeeded", Attempt: planning.AgentAttemptEvidence{CostMicros: int64Ref(90)}},
		{Outcome: "succeeded"},
		// A refused call is a model error and costs nothing known.
		{Outcome: "failed", Failure: "quota_exhausted"},
	} {
		call.RunID, call.Kind, call.Operation, call.Model, call.At = telemetryRunID, "dispatch", "model", "fixture-model", telemetryNow
		emit(t.Context(), call)
	}
	metrics := collected(t, memory)
	if got := counts(t, metrics, "tripmind.planning.model.spend"); got != nil && !sameCounts(got, map[string]int64{"": 500}) {
		t.Errorf("spend = %v, want 500 micro-USD", got)
	}
	if got := counts(t, metrics, "tripmind.planning.model.unknown_cost_calls"); got != nil && !sameCounts(got, map[string]int64{"": 1}) {
		t.Errorf("unknown-cost calls = %v, want 1", got)
	}
}

// FEAT-013-T02.4-AC-3: the cap gauge.
func TestPlanningMetricsReportTheSpendCap(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	if err := registerSpendCap(tel.MeterProvider.Meter(planningMeter), &config.AgentSpendCap{Micros: 100_000_000, Period: "month"}); err != nil {
		t.Fatal(err)
	}
	gauge, ok := collected(t, memory)["tripmind.planning.model.spend_cap"].(metricdata.Gauge[int64])
	if !ok || len(gauge.DataPoints) != 1 || gauge.DataPoints[0].Value != 100_000_000 || labels(gauge.DataPoints[0].Attributes) != "period=month" {
		t.Fatalf("spend cap gauge = %#v, want 100000000 micro-USD with period=month", gauge)
	}
}

// FEAT-013-T02.4-AC-4
func TestPlanningMetricsCountProviderLimitExits(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	for i, failure := range []planning.AgentProviderFailure{planning.AgentProviderQuotaExhausted, planning.AgentProviderSpendCapReached} {
		store := &scriptedRunStore{
			claim: planning.AgentClaim{RunID: telemetryRunID[:35] + string(rune('1'+i)), Stage: "generation", StageRevision: 1,
				ProfileVersion: telemetryProfile.Version, ExpiresAt: telemetryNow.Add(time.Hour)},
		}
		runner := planning.AgentStageRunner{
			Store: store, Now: func() time.Time { return telemetryNow },
			ResolveProfile: func(context.Context, string) (planning.AgentExecutionProfile, error) { return telemetryProfile, nil },
			Evidence:       planningRunEvidence(tel.Logger, tel.TracerProvider.Tracer(planningMeter), tel.MeterProvider.Meter(planningMeter)),
			Execute: func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
				err := stage.DispatchObserved(ctx, planning.AgentDispatchRequest{Operation: planning.AgentModelAttempt, Window: time.Second},
					func(context.Context) ([]planning.AgentAttemptReport, error) {
						return []planning.AgentAttemptReport{{Outcome: planning.AgentAttemptFailed}}, &planning.AgentModelError{Failure: failure}
					})
				var refused *planning.AgentModelError
				if !errors.As(err, &refused) {
					return planning.AgentStageOutput{}, err
				}
				return planning.AgentStageOutput{Progress: planning.AgentProviderLimitReached.Progress()}, nil
			},
		}
		if _, err := runner.RunOne(t.Context(), 1, time.Minute); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	metrics := collected(t, memory)
	if got := counts(t, metrics, "tripmind.planning.run.limit_exits"); got != nil && !sameCounts(got, map[string]int64{"limit=providerLimit": 2}) {
		t.Errorf("limit exits = %v, want two providerLimit", got)
	}
	want := map[string]int64{"failure_kind=quota_exhausted": 1, "failure_kind=spend_cap_reached": 1}
	if got := counts(t, metrics, "tripmind.planning.model.errors"); got != nil && !sameCounts(got, want) {
		t.Errorf("model errors = %v, want %v", got, want)
	}
}
