package bootstrap

import (
	"context"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/planningapi"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
)

var (
	metricStreamRefusals = []string{"capacity", "shutdown"}
	metricReadResults    = []string{"ok", "not_found", "denied", "error"}
)

// planningReadMetrics exports stream and snapshot-read counts with bounded
// labels. A nil meter records nothing.
func planningReadMetrics(meter metric.Meter) planningapi.AgentReadMetrics {
	if meter == nil {
		meter = noop.NewMeterProvider().Meter("")
	}
	open, err := meter.Int64UpDownCounter("tripmind.planning.streams.open", metric.WithUnit("{stream}"),
		metric.WithDescription("Progress streams open now."))
	if err != nil {
		otel.Handle(err)
	}
	var refused, reconnects, reads metric.Int64Counter
	for _, c := range []struct {
		dest              *metric.Int64Counter
		name, unit, about string
	}{
		{&refused, "tripmind.planning.streams.refused", "{stream}", "Refused progress streams, by reason."},
		{&reconnects, "tripmind.planning.streams.reconnects", "{stream}", "Progress streams opened again for a run in this process."},
		// The web reads the snapshot on every load as well as after a stream
		// fails, so this counts all snapshot reads; fallback reads are a part.
		{&reads, "tripmind.planning.status.snapshot_reads", "{read}", "All run snapshot reads, fallback ones included, by result."},
	} {
		counter, err := meter.Int64Counter(c.name, metric.WithUnit(c.unit), metric.WithDescription(c.about))
		if err != nil {
			otel.Handle(err)
		}
		*c.dest = counter
	}
	// The routes report no request context of their own, so these counts
	// carry none.
	ctx := context.Background()
	return planningapi.AgentReadMetrics{
		StreamOpened:      func() { open.Add(ctx, 1) },
		StreamClosed:      func() { open.Add(ctx, -1) },
		StreamReconnected: func() { reconnects.Add(ctx, 1) },
		StreamRefused: func(reason string) {
			refused.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", bounded(reason, metricStreamRefusals))))
		},
		SnapshotRead: func(result string) {
			reads.Add(ctx, 1, metric.WithAttributes(attribute.String("result", bounded(result, metricReadResults))))
		},
	}
}
