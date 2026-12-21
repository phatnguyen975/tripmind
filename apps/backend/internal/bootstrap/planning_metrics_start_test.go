package bootstrap

import (
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/telemetry"
)

// A counter series exists from startup at 0, so the first run after a
// restart is an increase that rate() and increase() can count.
func TestPlanningCountersStartAtZero(t *testing.T) {
	tel, memory := telemetry.NewInMemory(nil, "dev")
	startPlanningCounters(t.Context(), tel.MeterProvider.Meter(planningMeter))

	metrics := collected(t, memory)
	for name, series := range map[string][]string{
		"tripmind.planning.runs.finished": {"state=completed", "state=limited", "state=failed", "state=cancelled"},
		"tripmind.planning.run.limit_exits": {"limit=toolLimit", "limit=repairLimit", "limit=processingLimit",
			"limit=providerLimit", "limit=candidateShortfall"},
		"tripmind.planning.tool.attempts": {
			"arguments_valid=true,operation=tools", "arguments_valid=false,operation=tools",
			"arguments_valid=true,operation=validation", "arguments_valid=false,operation=validation",
			"arguments_valid=true,operation=cost_check", "arguments_valid=false,operation=cost_check"},
		"tripmind.planning.repair.rounds":      {""},
		"tripmind.planning.violations.blocked": {""},
		"tripmind.planning.model.errors": {"failure_kind=throttled", "failure_kind=quota_exhausted",
			"failure_kind=spend_cap_reached", "failure_kind=unavailable", "failure_kind=timeout"},
		"tripmind.planning.dispatch.timeouts": {"operation=model", "operation=tools", "operation=repair",
			"operation=cost_check", "operation=validation"},
		"tripmind.planning.model.tokens":             {"kind=input", "kind=output", "kind=cache_read"},
		"tripmind.planning.model.spend":              {""},
		"tripmind.planning.model.unknown_cost_calls": {""},
		"tripmind.planning.quota.events": {"event_type=limit_changed,scope=individual", "event_type=limit_changed,scope=group",
			"event_type=quota_rejected,scope=individual", "event_type=quota_rejected,scope=group"},
	} {
		want := map[string]int64{}
		for _, labelSet := range series {
			want[labelSet] = 0
		}
		if got := counts(t, metrics, name); got != nil && !sameCounts(got, want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
}
