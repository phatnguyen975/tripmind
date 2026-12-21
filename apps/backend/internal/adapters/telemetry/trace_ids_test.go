package telemetry

import (
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestContextTraceIDNamesTheRootSpanTrace(t *testing.T) {
	runTrace := trace.TraceID{0x8f, 0x1c, 0x2a, 0x4b, 0x11, 0x22, 0x43, 0x9d, 0x9e, 0x0f, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60}
	for range 2 { // a second process builds its own providers
		tel, memory := NewInMemory(nil, testRevision)
		tracer := tel.TracerProvider.Tracer("telemetry-test")
		ctx, root := tracer.Start(ContextWithTraceID(t.Context(), runTrace), "run evidence")
		_, child := tracer.Start(ctx, "child")
		child.End()
		root.End()
		_, other := tracer.Start(t.Context(), "unrelated")
		other.End()

		spans := memory.Spans()
		if len(spans) != 3 {
			t.Fatalf("spans = %d, want 3", len(spans))
		}
		for _, span := range spans[:2] {
			if span.SpanContext.TraceID() != runTrace {
				t.Errorf("%s trace = %s, want %s", span.Name, span.SpanContext.TraceID(), runTrace)
			}
		}
		if unrelated := spans[2].SpanContext.TraceID(); unrelated == runTrace || !unrelated.IsValid() {
			t.Errorf("unrelated span trace = %s, want a fresh random trace", unrelated)
		}
	}
}

func TestRunSpanIDIsStablePerRunAndValid(t *testing.T) {
	run := trace.TraceID{0x8f, 0x1c, 0x2a, 0x4b, 0x11, 0x22, 0x43, 0x9d, 0x9e, 0x0f, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60}
	other := trace.TraceID{0x8f, 0x1c, 0x2a, 0x4b, 0x11, 0x22, 0x43, 0x9d, 0x9e, 0x0f, 0x10, 0x20, 0x30, 0x40, 0x50, 0x61}
	first, again := RunSpanID(run), RunSpanID(run)
	if !first.IsValid() || first != again {
		t.Fatalf("RunSpanID = %s then %s, want one valid ID", first, again)
	}
	if RunSpanID(other) == first {
		t.Errorf("two runs share the span ID %s", first)
	}
}
