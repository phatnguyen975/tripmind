package planning

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestAgentDebugSchemaOnlyEmitsRecognizedFields(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	ctx := context.WithValue(t.Context(), agentDebugKey{}, logger)
	agentDebugSchema(ctx, "draft schema rejected", []AgentSchemaViolation{
		{Path: "/stops/0/sentinel-private-key", Rule: "type"},
		{Path: "/stops/0/123", Rule: "additionalProperties"},
	})
	if got := output.String(); strings.Contains(got, "sentinel-private-key") || strings.Contains(got, "/123") ||
		!strings.Contains(got, `"field":"stops/0/*"`) || !strings.Contains(got, `"rule":"type"`) {
		t.Fatal("schema debug output failed to redact an unknown field")
	}
}
