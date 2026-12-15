package evaluation

import (
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// Intercepting makes the planner pass the reports of every dispatched call
// through intercept.
func Intercepting(p Planner, intercept func(planning.AgentDispatchRequest, []planning.AgentAttemptReport) []planning.AgentAttemptReport) Planner {
	p.intercept = intercept
	return p
}

// Reviewing makes the planner confirm the revision that reviewed returns.
func Reviewing(p Planner, reviewed func(current int64) int64) Planner {
	p.reviewed = reviewed
	return p
}

// PlanOf is what a run exports.
var PlanOf = planOf
