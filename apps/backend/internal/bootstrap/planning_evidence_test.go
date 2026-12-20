package bootstrap

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestPlanningQuotaLimitChangedTelemetryIsSanitized(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	emit := planningQuotaLimitChanged(logger, noop.NewTracerProvider().Tracer("test"), nil)

	emit(context.Background(), planning.AgentUsageLimitChangedEvent{
		Scope:         planning.AgentUsageScopeIndividual,
		PreviousLimit: 5,
		NewLimit:      8,
		ChangedAt:     time.Date(2026, 12, 20, 2, 15, 0, 0, time.UTC),
	})

	out := buf.String()
	for _, want := range []string{`"scope":"individual"`, `"previous_limit":5`, `"new_limit":8`, `"changed_at":"2026-12-20T02:15:00Z"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("telemetry log %s missing %s", out, want)
		}
	}
	for _, forbidden := range []string{"email", "display_name", "secret", "token"} {
		if strings.Contains(strings.ToLower(out), forbidden) {
			t.Fatalf("telemetry log %s leaked forbidden field %q", out, forbidden)
		}
	}
}
