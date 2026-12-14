package bootstrap

import (
	"context"
	"log/slog"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// planningRunEvidence projects only approved evidence into product telemetry.
// The composition root supplies the tracer and structured log destination.
func planningRunEvidence(logger *slog.Logger, tracer trace.Tracer) func(context.Context, planning.AgentRunEvidence) {
	return func(ctx context.Context, event planning.AgentRunEvidence) {
		fields := []attribute.KeyValue{
			attribute.String("run_id", event.RunID), attribute.String("stage", event.Stage),
			attribute.Int64("stage_revision", event.StageRevision), attribute.Int64("event_no", event.EventNo),
			attribute.String("kind", event.Kind), attribute.String("outcome", event.Outcome),
			attribute.Int64("duration_ms", event.Duration.Milliseconds()),
		}
		if event.SelectionRevision != nil {
			fields = append(fields, attribute.Int64("selection_revision", *event.SelectionRevision))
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
		}{{"input_tokens", attempt.InputTokens}, {"output_tokens", attempt.OutputTokens}, {"cost_micros", attempt.CostMicros}} {
			if usage.value != nil {
				fields = append(fields, attribute.Int64(usage.key, *usage.value))
			}
		}
		if tracer != nil {
			_, span := tracer.Start(ctx, "planning.run.evidence", trace.WithTimestamp(event.At), trace.WithAttributes(fields...))
			span.End(trace.WithTimestamp(event.At))
		}
		if logger != nil && logger.Enabled(ctx, slog.LevelInfo) {
			record := slog.NewRecord(event.At, slog.LevelInfo, "Agent run evidence", 0)
			record.AddAttrs(slog.String("service", "tripmind-backend"))
			for _, field := range fields {
				record.AddAttrs(slog.Any(string(field.Key), field.Value.AsInterface()))
			}
			_ = logger.Handler().Handle(ctx, record)
		}
	}
}

// planningQuotaRejection emits a sanitized operational event for a rejected daily-allowance start.
func planningQuotaRejection(logger *slog.Logger, tracer trace.Tracer) func(context.Context, planning.DailyAllowanceRejectedError) {
	return func(ctx context.Context, rejected planning.DailyAllowanceRejectedError) {
		now := time.Now().UTC()
		fields := []attribute.KeyValue{
			attribute.String("scope", string(rejected.Scope)),
			attribute.Int("daily_limit", rejected.DailyLimit),
			attribute.String("accounting_date", rejected.AccountingDate),
			attribute.Bool("disabled", rejected.Disabled()),
		}
		if tracer != nil {
			_, span := tracer.Start(ctx, "planning.quota.rejected", trace.WithTimestamp(now), trace.WithAttributes(fields...))
			span.End(trace.WithTimestamp(now))
		}
		if logger != nil && logger.Enabled(ctx, slog.LevelInfo) {
			record := slog.NewRecord(now, slog.LevelInfo, "Agent daily allowance rejected", 0)
			record.AddAttrs(slog.String("service", "tripmind-backend"))
			for _, field := range fields {
				record.AddAttrs(slog.Any(string(field.Key), field.Value.AsInterface()))
			}
			_ = logger.Handler().Handle(ctx, record)
		}
	}
}

// planningQuotaLimitChanged emits a sanitized operational event for a committed admin limit change.
func planningQuotaLimitChanged(logger *slog.Logger, tracer trace.Tracer) func(context.Context, planning.AgentUsageLimitChangedEvent) {
	return func(ctx context.Context, changed planning.AgentUsageLimitChangedEvent) {
		fields := []attribute.KeyValue{
			attribute.String("scope", string(changed.Scope)),
			attribute.Int("previous_limit", changed.PreviousLimit),
			attribute.Int("new_limit", changed.NewLimit),
			attribute.String("changed_at", changed.ChangedAt.UTC().Format(time.RFC3339)),
		}
		if tracer != nil {
			_, span := tracer.Start(ctx, "planning.quota.limit_changed", trace.WithTimestamp(changed.ChangedAt), trace.WithAttributes(fields...))
			span.End(trace.WithTimestamp(changed.ChangedAt))
		}
		if logger != nil && logger.Enabled(ctx, slog.LevelInfo) {
			record := slog.NewRecord(changed.ChangedAt, slog.LevelInfo, "Agent daily usage limit changed", 0)
			record.AddAttrs(slog.String("service", "tripmind-backend"))
			for _, field := range fields {
				record.AddAttrs(slog.Any(string(field.Key), field.Value.AsInterface()))
			}
			_ = logger.Handler().Handle(ctx, record)
		}
	}
}
