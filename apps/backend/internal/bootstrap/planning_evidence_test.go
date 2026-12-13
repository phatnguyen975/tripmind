package bootstrap

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestPlanningEvidenceCorrelatesSanitizedLogAndTrace(t *testing.T) {
	var logs bytes.Buffer
	export := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(export))
	t.Cleanup(func() { _ = provider.Shutdown(t.Context()) })
	observe := planningRunEvidence(slog.New(slog.NewJSONHandler(&logs, nil)), provider.Tracer("planning"))
	observe(t.Context(), planning.AgentRunEvidence{RunID: "fixture-run", Stage: "generation", Kind: "dispatch",
		EventNo: 7, Outcome: "rejected", At: time.Now(),
		Attempt: planning.AgentAttemptEvidence{Tool: "private@example.test", Origin: "model"}})
	for _, want := range []string{`"run_id":"fixture-run"`, `"level":"INFO"`, `"service":"tripmind-backend"`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log missing %s: %s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), "private@example.test") {
		t.Fatal("log leaked an unrecognized tool name")
	}
	spans := export.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("exported spans = %d", len(spans))
	}
	found := false
	for _, field := range spans[0].Attributes {
		found = found || (field.Key == "run_id" && field.Value.AsString() == "fixture-run")
		if strings.Contains(field.Value.String(), "private@example.test") {
			t.Fatal("trace leaked an unrecognized tool name")
		}
	}
	if !found {
		t.Fatal("trace has no run correlation")
	}
}
