package bootstrap

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/telemetry"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// spanEmitter returns an evidence sink and the memory it records into.
func spanEmitter(t *testing.T) (func(planning.AgentRunEvidence), *telemetry.Memory) {
	t.Helper()
	tel, memory := telemetry.NewInMemory(nil, "dev")
	emit := planningRunEvidence(tel.Logger, tel.TracerProvider.Tracer("tripmind/planning"), nil)
	return func(event planning.AgentRunEvidence) {
		event.RunID, event.Stage, event.StageRevision = telemetryRunID, "generation", 3
		emit(t.Context(), event)
	}, memory
}

func spanNamed(t *testing.T, spans tracetest.SpanStubs, name string) tracetest.SpanStub {
	t.Helper()
	for _, span := range spans {
		if span.Name == name {
			return span
		}
	}
	t.Fatalf("no span named %s among %d spans", name, len(spans))
	return tracetest.SpanStub{}
}

// A step that took time ends at its evidence time and starts that long
// before, so the trace waterfall shows how long each step took.
func TestPlanningStepSpansLastAsLongAsTheStep(t *testing.T) {
	emit, memory := spanEmitter(t)
	emit(planning.AgentRunEvidence{Kind: "queue_wait", At: telemetryNow, Duration: 3 * time.Second})
	emit(planning.AgentRunEvidence{Kind: "confirmation_wait", At: telemetryNow.Add(time.Second), Duration: 95 * time.Second})
	emit(planning.AgentRunEvidence{Kind: "dispatch", Operation: "model", Outcome: "succeeded",
		At: telemetryNow.Add(20 * time.Second), Duration: 12633 * time.Millisecond})
	emit(planning.AgentRunEvidence{Kind: "dispatch", Operation: "tools", Outcome: "succeeded",
		At: telemetryNow.Add(21 * time.Second), Duration: 84 * time.Millisecond})
	emit(planning.AgentRunEvidence{Kind: "dispatch", Operation: "repair", Outcome: "succeeded",
		At: telemetryNow.Add(22 * time.Second), Duration: 2 * time.Millisecond})
	// Processing carries the run's committed processing so far, not an
	// interval that just ended, and a checkpoint is a moment.
	emit(planning.AgentRunEvidence{Kind: "processing", At: telemetryNow.Add(23 * time.Second), Duration: 11 * time.Second})
	emit(planning.AgentRunEvidence{Kind: "checkpoint", Outcome: "checkingSchedule", At: telemetryNow.Add(24 * time.Second)})

	spans := memory.Spans()
	for _, want := range []struct {
		name       string
		start, end time.Time
	}{
		{"planning.run.queue_wait", telemetryNow.Add(-3 * time.Second), telemetryNow},
		{"planning.run.confirmation_wait", telemetryNow.Add(-94 * time.Second), telemetryNow.Add(time.Second)},
		{"planning.model_call", telemetryNow.Add(20*time.Second - 12633*time.Millisecond), telemetryNow.Add(20 * time.Second)},
		{"planning.tool_attempt", telemetryNow.Add(21*time.Second - 84*time.Millisecond), telemetryNow.Add(21 * time.Second)},
		{"planning.repair", telemetryNow.Add(22*time.Second - 2*time.Millisecond), telemetryNow.Add(22 * time.Second)},
		{"planning.run.processing", telemetryNow.Add(23 * time.Second), telemetryNow.Add(23 * time.Second)},
		{"planning.run.checkpoint", telemetryNow.Add(24 * time.Second), telemetryNow.Add(24 * time.Second)},
	} {
		span := spanNamed(t, spans, want.name)
		if !span.StartTime.Equal(want.start) || !span.EndTime.Equal(want.end) {
			t.Errorf("%s spans %s to %s, want %s to %s", want.name,
				span.StartTime.Format(time.StampMilli), span.EndTime.Format(time.StampMilli),
				want.start.Format(time.StampMilli), want.end.Format(time.StampMilli))
		}
	}
}

// Every step of a run, recorded by any process, sits under the run's root
// span, so the trace shows the steps nested in the run.
func TestPlanningStepSpansNestUnderTheRunSpan(t *testing.T) {
	runTrace := trace.TraceID(uuid.MustParse(telemetryRunID))
	wantParent := telemetry.RunSpanID(runTrace)
	for process := range 2 {
		emit, memory := spanEmitter(t)
		emit(planning.AgentRunEvidence{Kind: "queue_wait", At: telemetryNow, Duration: time.Second})
		emit(planning.AgentRunEvidence{Kind: "dispatch", Operation: "model", Outcome: "succeeded", At: telemetryNow, Duration: time.Second})
		emit(planning.AgentRunEvidence{Kind: "checkpoint", Outcome: "repairingDraft", At: telemetryNow})
		for _, span := range memory.Spans() {
			if span.Parent.TraceID() != runTrace || span.Parent.SpanID() != wantParent {
				t.Errorf("process %d: %s parent = %s/%s, want %s/%s", process, span.Name,
					span.Parent.TraceID(), span.Parent.SpanID(), runTrace, wantParent)
			}
			if span.SpanContext.SpanID() == wantParent {
				t.Errorf("process %d: step %s reuses the run span ID", process, span.Name)
			}
		}
	}
}

// When the run ends, the root span that its steps name as parent is recorded
// with that span ID, covering the run's waits and processing, and without a
// log line of its own.
func TestPlanningTerminalEventRecordsTheRunSpan(t *testing.T) {
	runTrace := trace.TraceID(uuid.MustParse(telemetryRunID))
	emit, memory := spanEmitter(t)
	emit(planning.AgentRunEvidence{Kind: "terminal", State: "completed", At: telemetryNow,
		ActiveProcessing: 41210 * time.Millisecond, QueueWait: 40 * time.Millisecond, ConfirmationWait: 291 * time.Millisecond})

	run := spanNamed(t, memory.Spans(), "planning.run")
	if run.SpanContext.TraceID() != runTrace || run.SpanContext.SpanID() != telemetry.RunSpanID(runTrace) || run.Parent.IsValid() {
		t.Errorf("run span = %s/%s with parent %v, want %s/%s as a root", run.SpanContext.TraceID(), run.SpanContext.SpanID(),
			run.Parent.SpanID(), runTrace, telemetry.RunSpanID(runTrace))
	}
	wantStart := telemetryNow.Add(-(41210 + 40 + 291) * time.Millisecond)
	if !run.StartTime.Equal(wantStart) || !run.EndTime.Equal(telemetryNow) {
		t.Errorf("run span spans %s to %s, want %s to %s", run.StartTime.Format(time.StampMilli),
			run.EndTime.Format(time.StampMilli), wantStart.Format(time.StampMilli), telemetryNow.Format(time.StampMilli))
	}
	if attributes := spanAttributes(run); attributes["run_id"].AsString() != telemetryRunID ||
		attributes["state"].AsString() != "completed" || attributes["active_processing_ms"].AsInt64() != 41210 {
		t.Errorf("run span attributes = %v", attributes)
	}
	finished := spanNamed(t, memory.Spans(), "planning.run.finished")
	if finished.Parent.SpanID() != telemetry.RunSpanID(runTrace) {
		t.Errorf("finished span parent = %s, want the run span", finished.Parent.SpanID())
	}
	if logs := memory.Logs(); len(logs) != 1 || logs[0].Body().AsString() != "Agent run finished" {
		t.Errorf("terminal logs = %d, want only Agent run finished", len(logs))
	}
}
