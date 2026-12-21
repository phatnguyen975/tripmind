package bootstrap

import (
	"context"
	"slices"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
)

// activeProcessingBounds keep a bucket edge at exactly 60 s, the planning
// objective, and end at the 90 s processing limit.
var activeProcessingBounds = []float64{5, 10, 15, 20, 30, 40, 50, 60, 75, 90}

var queueDelayBounds = []float64{0.1, 0.5, 1, 2, 5, 10, 30, 60, 120, 300}

// Bounded label values. Anything else is reported as "other".
var (
	metricStates       = []string{"completed", "limited", "failed", "cancelled"}
	metricLimits       = []string{"toolLimit", "repairLimit", "processingLimit", "providerLimit", "candidateShortfall"}
	metricOperations   = []string{"model", "tools", "repair", "cost_check", "validation"}
	metricFailureKinds = []string{"throttled", "quota_exhausted", "spend_cap_reached", "unavailable", "timeout"}
	metricScopes       = []string{string(planning.AgentUsageScopeIndividual), string(planning.AgentUsageScopeGroup)}
	metricQuotaEvents  = []string{"limit_changed", "quota_rejected"}
)

func bounded(value string, allowed []string) string {
	if slices.Contains(allowed, value) {
		return value
	}
	return "other"
}

// planningMetrics records planner, quota and spend metrics. Every label value
// comes from a fixed set; run IDs, account identifiers, model names, tool
// names and violation codes are never labels.
type planningMetrics struct {
	finished, limitExits, toolAttempts, repairs, violations  metric.Int64Counter
	modelErrors, timeouts, tokens, spend, unknownCost, quota metric.Int64Counter
	activeProcessing, queueDelay                             metric.Float64Histogram
}

// newPlanningMetrics creates the instruments once. A nil meter records nothing.
func newPlanningMetrics(meter metric.Meter) *planningMetrics {
	if meter == nil {
		meter = noop.NewMeterProvider().Meter("")
	}
	m := &planningMetrics{}
	for _, c := range []struct {
		dest              *metric.Int64Counter
		name, unit, about string
	}{
		{&m.finished, "tripmind.planning.runs.finished", "{run}", "Agent runs that finished, by state."},
		{&m.limitExits, "tripmind.planning.run.limit_exits", "{run}", "Agent runs that a limit ended, by limit."},
		{&m.toolAttempts, "tripmind.planning.tool.attempts", "{attempt}", "Tool attempts by operation and argument validity."},
		{&m.repairs, "tripmind.planning.repair.rounds", "{round}", "Repair rounds dispatched."},
		{&m.violations, "tripmind.planning.violations.blocked", "{violation}", "Violations that plan validation blocked."},
		{&m.modelErrors, "tripmind.planning.model.errors", "{call}", "Failed model calls by failure kind."},
		{&m.timeouts, "tripmind.planning.dispatch.timeouts", "{dispatch}", "Dispatches that ran past their deadline, by operation."},
		{&m.tokens, "tripmind.planning.model.tokens", "{token}", "Model tokens by kind, where the provider reports them."},
		{&m.spend, "tripmind.planning.model.spend", "{microUSD}", "Model spend summed from known per-call costs."},
		{&m.unknownCost, "tripmind.planning.model.unknown_cost_calls", "{call}", "Successful model calls whose cost is unknown."},
		{&m.quota, "tripmind.planning.quota.events", "{event}", "Daily-limit changes and exhausted-allowance rejections."},
	} {
		counter, err := meter.Int64Counter(c.name, metric.WithUnit(c.unit), metric.WithDescription(c.about))
		if err != nil {
			otel.Handle(err)
		}
		*c.dest = counter
	}
	var err error
	if m.activeProcessing, err = meter.Float64Histogram("tripmind.planning.run.active_processing", metric.WithUnit("s"),
		metric.WithDescription("Active processing time of finished Agent runs."),
		metric.WithExplicitBucketBoundaries(activeProcessingBounds...)); err != nil {
		otel.Handle(err)
	}
	if m.queueDelay, err = meter.Float64Histogram("tripmind.planning.run.queue_delay", metric.WithUnit("s"),
		metric.WithDescription("Queue wait before each Agent stage claim."),
		metric.WithExplicitBucketBoundaries(queueDelayBounds...)); err != nil {
		otel.Handle(err)
	}
	return m
}

func (m *planningMetrics) record(ctx context.Context, event planning.AgentRunEvidence) {
	switch event.Kind {
	case "queue_wait":
		m.queueDelay.Record(ctx, event.Duration.Seconds())
	case "dispatch":
		m.dispatch(ctx, event)
	case "terminal":
		m.finished.Add(ctx, 1, metric.WithAttributes(attribute.String("state", bounded(event.State, metricStates))))
		m.activeProcessing.Record(ctx, event.ActiveProcessing.Seconds())
		if event.State == "limited" {
			m.limitExits.Add(ctx, 1, metric.WithAttributes(attribute.String("limit", bounded(event.Outcome, metricLimits))))
		}
	}
}

func (m *planningMetrics) dispatch(ctx context.Context, event planning.AgentRunEvidence) {
	operation := bounded(event.Operation, metricOperations)
	attempt := event.Attempt.Sanitized()
	if event.TimedOut {
		m.timeouts.Add(ctx, 1, metric.WithAttributes(attribute.String("operation", operation)))
	}
	switch event.Operation {
	case "model":
		if event.Failure != "" {
			m.modelErrors.Add(ctx, 1, metric.WithAttributes(attribute.String("failure_kind", bounded(event.Failure, metricFailureKinds))))
		}
		for _, usage := range []struct {
			kind  string
			value *int64
		}{{"input", attempt.InputTokens}, {"output", attempt.OutputTokens}, {"cache_read", attempt.CacheReadTokens}} {
			if usage.value != nil {
				m.tokens.Add(ctx, *usage.value, metric.WithAttributes(attribute.String("kind", usage.kind)))
			}
		}
		switch {
		case attempt.CostMicros != nil:
			m.spend.Add(ctx, *attempt.CostMicros)
		case event.Outcome == string(planning.AgentAttemptSucceeded):
			m.unknownCost.Add(ctx, 1)
		}
	case "repair":
		m.repairs.Add(ctx, 1)
	case "tools", "validation", "cost_check":
		valid := "unknown"
		if attempt.ArgumentsValid != nil {
			valid = map[bool]string{true: "true", false: "false"}[*attempt.ArgumentsValid]
		}
		m.toolAttempts.Add(ctx, 1, metric.WithAttributes(attribute.String("operation", operation), attribute.String("arguments_valid", valid)))
		if n := len(attempt.Violations); n > 0 {
			m.violations.Add(ctx, int64(n))
		}
	}
}

func (m *planningMetrics) quotaEvent(ctx context.Context, eventType string, scope planning.AgentUsageScope) {
	m.quota.Add(ctx, 1, metric.WithAttributes(attribute.String("event_type", bounded(eventType, metricQuotaEvents)),
		attribute.String("scope", bounded(string(scope), metricScopes))))
}

// startPlanningCounters adds 0 to every bounded series of the planning
// counters once at startup. A series that first appears with a non-zero value
// hides that first increase from rate() and increase(), so without this the
// first run after a restart would be missing from the dashboard and alerts.
// Histograms cannot be started this way without recording a fake value.
func startPlanningCounters(ctx context.Context, meter metric.Meter) {
	m := newPlanningMetrics(meter)
	with := func(pairs ...string) metric.AddOption {
		attributes := make([]attribute.KeyValue, 0, len(pairs)/2)
		for i := 0; i+1 < len(pairs); i += 2 {
			attributes = append(attributes, attribute.String(pairs[i], pairs[i+1]))
		}
		return metric.WithAttributes(attributes...)
	}
	for _, state := range metricStates {
		m.finished.Add(ctx, 0, with("state", state))
	}
	for _, limit := range metricLimits {
		m.limitExits.Add(ctx, 0, with("limit", limit))
	}
	for _, operation := range []string{"tools", "validation", "cost_check"} {
		for _, valid := range []string{"true", "false"} {
			m.toolAttempts.Add(ctx, 0, with("operation", operation, "arguments_valid", valid))
		}
	}
	for _, failure := range metricFailureKinds {
		m.modelErrors.Add(ctx, 0, with("failure_kind", failure))
	}
	for _, operation := range metricOperations {
		m.timeouts.Add(ctx, 0, with("operation", operation))
	}
	for _, kind := range []string{"input", "output", "cache_read"} {
		m.tokens.Add(ctx, 0, with("kind", kind))
	}
	for _, event := range metricQuotaEvents {
		for _, scope := range metricScopes {
			m.quota.Add(ctx, 0, with("event_type", event, "scope", scope))
		}
	}
	for _, counter := range []metric.Int64Counter{m.repairs, m.violations, m.spend, m.unknownCost} {
		counter.Add(ctx, 0)
	}
}

// registerSpendCap reports the recorded cap as a gauge in micro-USD, the unit
// of the spend counter, when there is one.
func registerSpendCap(meter metric.Meter, spendCap *config.AgentSpendCap) error {
	if spendCap == nil {
		return nil
	}
	period := metric.WithAttributes(attribute.String("period", bounded(spendCap.Period, []string{"day", "month"})))
	_, err := meter.Int64ObservableGauge("tripmind.planning.model.spend_cap", metric.WithUnit("{microUSD}"),
		metric.WithDescription("Spending cap recorded for the model credential."),
		metric.WithInt64Callback(func(_ context.Context, observer metric.Int64Observer) error {
			observer.Observe(spendCap.Micros, period)
			return nil
		}))
	return err
}
