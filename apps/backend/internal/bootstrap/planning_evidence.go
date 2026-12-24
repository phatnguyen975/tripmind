package bootstrap

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/telemetry"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// planningRunEvidence projects only approved evidence into product telemetry.
// The composition root supplies the tracer and structured log destination.
// Every span of a run uses the run UUID as its trace ID and the run's root span
// as its parent, so stage claims and restarts in any process join one trace.
func planningRunEvidence(logger *slog.Logger, tracer trace.Tracer, meter metric.Meter) func(context.Context, planning.AgentRunEvidence) {
	metrics := newPlanningMetrics(meter)
	return func(ctx context.Context, event planning.AgentRunEvidence) {
		metrics.record(ctx, event)
		fields := []attribute.KeyValue{
			attribute.String("run_id", event.RunID), attribute.String("stage", event.Stage),
			attribute.Int64("stage_revision", event.StageRevision), attribute.Int64("event_no", event.EventNo),
			attribute.String("kind", event.Kind), attribute.String("outcome", event.Outcome),
			attribute.Int64("duration_ms", event.Duration.Milliseconds()),
		}
		if event.SelectionRevision != nil {
			fields = append(fields, attribute.Int64("selection_revision", *event.SelectionRevision))
		}
		name, message := "planning.run."+event.Kind, "Agent run evidence"
		switch event.Kind {
		case "dispatch":
			name = dispatchSpanName(event.Operation)
			fields = append(fields, dispatchFields(event)...)
		case "terminal":
			name, message = "planning.run.finished", "Agent run finished"
			fields = append(fields, terminalFields(event)...)
		}
		if runID, err := uuid.Parse(event.RunID); err == nil {
			runTrace := trace.TraceID(runID)
			ctx = trace.ContextWithRemoteSpanContext(telemetry.ContextWithTraceID(ctx, runTrace), runSpanContext(runTrace))
			fields = append(fields, attribute.String("trace_id", runTrace.String()))
		}
		emitOperationalEvent(ctx, logger, tracer, name, message, stepStart(event), event.At, fields)
		if event.Kind == "terminal" {
			recordRunSpan(ctx, tracer, event)
		}
	}
}

// recordRunSpan records the root span that every step of the run names as its
// parent. It covers the run's queue wait, confirmation wait and processing,
// ending with the run. It has no log record: the terminal event logs the run.
func recordRunSpan(ctx context.Context, tracer trace.Tracer, event planning.AgentRunEvidence) {
	runID, err := uuid.Parse(event.RunID)
	if tracer == nil || err != nil {
		return
	}
	runTrace := trace.TraceID(runID)
	fields := append([]attribute.KeyValue{
		attribute.String("run_id", event.RunID), attribute.String("trace_id", runTrace.String()),
		attribute.String("stage", event.Stage),
	}, terminalFields(event)...)
	start := event.At.Add(-(event.QueueWait + event.ConfirmationWait + event.ActiveProcessing))
	ctx = telemetry.ContextWithSpanID(telemetry.ContextWithTraceID(ctx, runTrace), telemetry.RunSpanID(runTrace))
	_, span := tracer.Start(ctx, "planning.run", trace.WithNewRoot(), trace.WithTimestamp(start), trace.WithAttributes(fields...))
	span.End(trace.WithTimestamp(event.At))
}

// runSpanContext names the run's root span as a remote parent. The root span
// is recorded when the run ends, possibly by another process, and has a span
// ID that every process derives from the run ID.
func runSpanContext(runTrace trace.TraceID) trace.SpanContext {
	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: runTrace, SpanID: telemetry.RunSpanID(runTrace), TraceFlags: trace.FlagsSampled, Remote: true,
	})
}

// stepStart is when the step behind an event began. A dispatch, a queue wait
// and a confirmation wait each end at the event time after their duration.
// Processing reports the run's committed processing so far, and other events
// are moments, so their spans start and end at the event time.
func stepStart(event planning.AgentRunEvidence) time.Time {
	switch event.Kind {
	case "dispatch", "queue_wait", "confirmation_wait":
		return event.At.Add(-event.Duration)
	default:
		return event.At
	}
}

func dispatchSpanName(operation string) string {
	switch operation {
	case "model":
		return "planning.model_call"
	case "repair":
		return "planning.repair"
	case "tools", "validation", "cost_check":
		return "planning.tool_attempt"
	default:
		return "planning.dispatch"
	}
}

func dispatchFields(event planning.AgentRunEvidence) []attribute.KeyValue {
	var fields []attribute.KeyValue
	if event.Operation != "" {
		fields = append(fields, attribute.String("operation", event.Operation))
	}
	attempt := event.Attempt.Sanitized()
	if attempt.Tool != "" {
		fields = append(fields, attribute.String("tool", attempt.Tool))
	}
	if attempt.Origin != "" {
		fields = append(fields, attribute.String("origin", attempt.Origin))
	}
	if attempt.ArgumentsValid != nil {
		fields = append(fields, attribute.Bool("arguments_valid", *attempt.ArgumentsValid))
	}
	for _, usage := range []struct {
		key   string
		value *int64
	}{
		{"input_tokens", attempt.InputTokens}, {"output_tokens", attempt.OutputTokens},
		{"cache_read_tokens", attempt.CacheReadTokens}, {"cost_micros", attempt.CostMicros},
	} {
		if usage.value != nil {
			fields = append(fields, attribute.Int64(usage.key, *usage.value))
		}
	}
	if n := len(attempt.Violations); n > 0 {
		fields = append(fields, attribute.Int("violations", n))
	}
	if event.Operation == "model" {
		fields = append(fields, attribute.String("model", event.Model))
		if attempt.CostMicros == nil {
			fields = append(fields, attribute.Bool("cost_unknown", true))
		}
	}
	return fields
}

// terminalFields carry the per-run values from which the SLO takes its
// nearest-rank p90. The limit is set only when a limit ended the run.
func terminalFields(event planning.AgentRunEvidence) []attribute.KeyValue {
	fields := []attribute.KeyValue{
		attribute.String("state", event.State),
		attribute.Int64("active_processing_ms", event.ActiveProcessing.Milliseconds()),
		attribute.Int64("queue_wait_ms", event.QueueWait.Milliseconds()),
		attribute.Int64("confirmation_wait_ms", event.ConfirmationWait.Milliseconds()),
	}
	if event.State == "limited" {
		fields = append(fields, attribute.String("limit", event.Outcome))
	}
	return fields
}

// planningSessionEvents logs each committed planning event of a session, in
// either mode, so the time from planning_started to save_accepted can be read
// from the logs by session_id.
func planningSessionEvents(logger *slog.Logger) func(context.Context, planning.SessionEvent) {
	return func(ctx context.Context, event planning.SessionEvent) {
		fields := []attribute.KeyValue{
			attribute.String("session_id", event.SessionID), attribute.String("kind", event.Kind),
			attribute.Int64("input_revision", event.InputRevision), attribute.Int64("draft_revision", event.DraftRevision),
		}
		if event.Mode != "" {
			fields = append(fields, attribute.String("mode", event.Mode))
		}
		if event.Reason != "" {
			fields = append(fields, attribute.String("reason", event.Reason))
		}
		if len(event.Codes) > 0 {
			fields = append(fields, attribute.String("violation_codes", strings.Join(event.Codes, ",")))
		}
		emitOperationalEvent(ctx, logger, nil, "", "Planning session event", event.At, event.At, fields)
	}
}

// planningQuotaRejection emits a sanitized operational event for a rejected daily-allowance start.
func planningQuotaRejection(logger *slog.Logger, tracer trace.Tracer, meter metric.Meter) func(context.Context, planning.DailyAllowanceRejectedError) {
	metrics := newPlanningMetrics(meter)
	return func(ctx context.Context, rejected planning.DailyAllowanceRejectedError) {
		metrics.quotaEvent(ctx, "quota_rejected", rejected.Scope)
		now := time.Now().UTC()
		emitOperationalEvent(ctx, logger, tracer, "planning.quota.rejected", "Agent daily allowance rejected", now, now,
			[]attribute.KeyValue{
				attribute.String("event_type", "quota_rejected"),
				attribute.String("scope", string(rejected.Scope)),
				attribute.Int("daily_limit", rejected.DailyLimit),
				attribute.String("accounting_date", rejected.AccountingDate),
				attribute.Bool("disabled", rejected.Disabled()),
			})
	}
}

// planningQuotaLimitChanged emits a sanitized operational event for a committed admin limit change.
func planningQuotaLimitChanged(logger *slog.Logger, tracer trace.Tracer, meter metric.Meter) func(context.Context, planning.AgentUsageLimitChangedEvent) {
	metrics := newPlanningMetrics(meter)
	return func(ctx context.Context, changed planning.AgentUsageLimitChangedEvent) {
		metrics.quotaEvent(ctx, "limit_changed", changed.Scope)
		emitOperationalEvent(ctx, logger, tracer, "planning.quota.limit_changed", "Agent daily usage limit changed", changed.ChangedAt, changed.ChangedAt,
			[]attribute.KeyValue{
				attribute.String("event_type", "limit_changed"),
				attribute.String("scope", string(changed.Scope)),
				attribute.Int("previous_limit", changed.PreviousLimit),
				attribute.Int("new_limit", changed.NewLimit),
				attribute.String("changed_at", changed.ChangedAt.UTC().Format(time.RFC3339)),
			})
	}
}

// emitOperationalEvent records one span from start to at and one log record
// at at, with the same fields. The log is handled in the span's context, so
// the OTLP record carries its trace and span IDs. The logger adds the service
// name.
func emitOperationalEvent(ctx context.Context, logger *slog.Logger, tracer trace.Tracer, name, message string, start, at time.Time, fields []attribute.KeyValue) {
	if tracer != nil {
		var span trace.Span
		ctx, span = tracer.Start(ctx, name, trace.WithTimestamp(start), trace.WithAttributes(fields...))
		span.End(trace.WithTimestamp(at))
	}
	if logger != nil && logger.Enabled(ctx, slog.LevelInfo) {
		record := slog.NewRecord(at, slog.LevelInfo, message, 0)
		for _, field := range fields {
			record.AddAttrs(slog.Any(string(field.Key), field.Value.AsInterface()))
		}
		_ = logger.Handler().Handle(ctx, record)
	}
}
