package planning

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
)

type agentDebugKey struct{}

// AgentDebug records a diagnostic from a debug-enabled planning stage.
// Callers supply only fixed categories and numeric metrics.
func AgentDebug(ctx context.Context, code string, attrs ...slog.Attr) {
	if logger, ok := ctx.Value(agentDebugKey{}).(*slog.Logger); ok {
		logger.LogAttrs(ctx, slog.LevelInfo, code, attrs...)
	}
}

func agentDebugContext(ctx context.Context, attrs ...any) context.Context {
	if logger, ok := ctx.Value(agentDebugKey{}).(*slog.Logger); ok {
		return context.WithValue(ctx, agentDebugKey{}, logger.With(attrs...))
	}
	return ctx
}

func agentDebugSchema(ctx context.Context, code string, violations []AgentSchemaViolation) {
	if _, enabled := ctx.Value(agentDebugKey{}).(*slog.Logger); !enabled {
		return
	}
	AgentDebug(ctx, code, slog.Int("violation_count", len(violations)))
	for _, issue := range violations[:min(len(violations), 16)] {
		fields := strings.Split(strings.TrimPrefix(issue.Path, "/"), "/")
		for i, field := range fields {
			switch field {
			case "", "candidates", "scores", "score", "rationale", "member", "place",
				"dayFrame", "date", "period", "placeIds", "stops", "start", "end", "items",
				"item", "qty", "for", "startDayOffset", "endDayOffset":
			default:
				index, err := strconv.Atoi(field)
				arrayIndex := i > 0 && slices.Contains([]string{"candidates", "scores", "dayFrame", "placeIds", "stops", "items", "for"}, fields[i-1])
				if !arrayIndex || err != nil || index < 0 || index >= 400 || strconv.Itoa(index) != field {
					fields[i] = "*"
				}
			}
		}
		AgentDebug(ctx, code, slog.String("field", strings.Join(fields, "/")), slog.String("rule", issue.Rule))
	}
}
