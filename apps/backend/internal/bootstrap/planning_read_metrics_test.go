package bootstrap

import (
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/telemetry"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// FEAT-013-T02.5-AC-1, AC-2 and AC-3: the exported instruments.
func TestPlanningReadMetricsExportBoundedCounts(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	metrics := planningReadMetrics(tel.MeterProvider.Meter(planningMeter))
	for _, hook := range []func(){metrics.StreamOpened, metrics.StreamClosed, metrics.StreamReconnected} {
		if hook == nil {
			t.Fatal("a stream hook is missing")
		}
	}
	metrics.StreamOpened()
	metrics.StreamOpened()
	metrics.StreamClosed()
	metrics.StreamReconnected()
	for _, reason := range []string{"capacity", "capacity", "shutdown", "8f1c2a4b-1122-439d-9e0f-102030405060"} {
		metrics.StreamRefused(reason)
	}
	for _, result := range []string{"ok", "ok", "not_found", "denied", "error", "teapot"} {
		metrics.SnapshotRead(result)
	}

	collectedMetrics := collected(t, memory)
	open, ok := collectedMetrics["tripmind.planning.streams.open"].(metricdata.Sum[int64])
	if !ok || open.IsMonotonic || len(open.DataPoints) != 1 || open.DataPoints[0].Value != 1 {
		t.Errorf("open streams = %#v, want an up-down sum of 1", collectedMetrics["tripmind.planning.streams.open"])
	}
	for name, want := range map[string]map[string]int64{
		"tripmind.planning.streams.refused":       {"reason=capacity": 2, "reason=shutdown": 1, "reason=other": 1},
		"tripmind.planning.streams.reconnects":    {"": 1},
		"tripmind.planning.status.snapshot_reads": {"result=ok": 2, "result=not_found": 1, "result=denied": 1, "result=error": 1, "result=other": 1},
	} {
		if got := counts(t, collectedMetrics, name); got != nil && !sameCounts(got, want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
}
