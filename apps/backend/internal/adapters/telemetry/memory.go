package telemetry

import (
	"context"
	"io"
	"sync"

	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// Memory holds telemetry captured by NewInMemory.
type Memory struct {
	spans   *tracetest.InMemoryExporter
	metrics *sdkmetric.ManualReader
	logs    *logRecorder
}

// NewInMemory builds providers that keep every log record, span and metric in
// memory, for tests that must not make network calls. Local JSON log lines
// still go to stdout.
func NewInMemory(stdout io.Writer, version string) (*Telemetry, *Memory) {
	memory := &Memory{spans: tracetest.NewInMemoryExporter(), metrics: sdkmetric.NewManualReader(), logs: &logRecorder{}}
	tel := build(stdout, version, sdktrace.NewSimpleSpanProcessor(memory.spans), memory.metrics,
		sdklog.NewSimpleProcessor(memory.logs))
	return tel, memory
}

// Spans returns the ended spans.
func (m *Memory) Spans() tracetest.SpanStubs { return m.spans.GetSpans() }

// Logs returns the emitted log records.
func (m *Memory) Logs() []sdklog.Record { return m.logs.snapshot() }

// Metrics collects the current metric values.
func (m *Memory) Metrics(ctx context.Context) (metricdata.ResourceMetrics, error) {
	var metrics metricdata.ResourceMetrics
	err := m.metrics.Collect(ctx, &metrics)
	return metrics, err
}

type logRecorder struct {
	mu      sync.Mutex
	records []sdklog.Record
}

func (r *logRecorder) Export(_ context.Context, records []sdklog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, record := range records {
		r.records = append(r.records, record.Clone())
	}
	return nil
}

func (r *logRecorder) snapshot() []sdklog.Record {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sdklog.Record(nil), r.records...)
}

func (*logRecorder) Shutdown(context.Context) error   { return nil }
func (*logRecorder) ForceFlush(context.Context) error { return nil }
