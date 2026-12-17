package evaluation_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestPlansKeepTheCheckedSelectionsAndTheCalculatorsCosts(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	batch.Requests = batch.Requests[:1]
	batch.Requests[0].Budget = evaluation.Budget{Kind: evaluation.GroupBudget, LimitVnd: 900000,
		Members: []evaluation.Member{{ID: "Anh"}, {ID: "BINH"}}}
	batch.Items = append(batch.Items, evaluation.Item{ID: "p001-tea", PlaceID: "p001", Name: "Tea", Kind: "drink", PriceVnd: 10000})
	model.members = []string{"Anh", "BINH"}
	model.draft = `{"stops":[{"date":"2026-12-15","place":"p001","start":"09:00","end":"10:00",` +
		`"items":[{"item":"p001-ticket"},{"item":"p001-tea","qty":2,"for":["BINH"]}]}]}`
	runs, err := model.planner().Run(t.Context(), batch)
	if err != nil {
		t.Fatal(err)
	}

	wantLines(t, written(t, evaluation.WritePlans, runs), []string{
		`{"requestId":"first","stops":[{"date":"2026-12-15","place":"p001","start":"09:00","end":"10:00",` +
			`"items":[{"item":"p001-ticket","qty":1,"for":["Anh","BINH"]},{"item":"p001-tea","qty":2,"for":["BINH"]}]}],` +
			`"perPersonCost":{"Anh":40000,"BINH":60000},"toolCalls":7,"seconds":10}`,
	})
}

func TestPlanCountsMatchTheLogAndTimeExcludesTheWaits(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	planner := evaluation.Intercepting(model.planner(),
		func(request planning.AgentDispatchRequest, reports []planning.AgentAttemptReport) []planning.AgentAttemptReport {
			if request.Operation != planning.AgentModelAttempt {
				model.now = model.now.Add(7 * time.Second)
			}
			return reports
		})
	// The wait for confirmation. The isolated store claims queued work at once.
	planner = evaluation.Reviewing(planner, func(current int64) int64 {
		model.now = model.now.Add(10 * time.Minute)
		return current
	})
	runs := runPlanner(t, planner, batch)

	rows := written(t, evaluation.WriteToolLog, runs)
	for i, run := range runs {
		// Two model turns and five tool dispatches.
		if run.Plan == nil || run.Plan.Seconds != 45 || run.Plan.ToolCalls != run.Usage.ToolAttempts ||
			run.Plan.ToolCalls != len(rows)/2 {
			t.Errorf("run %d = %+v, want 45 seconds and %d tool calls", i, run.Plan, len(rows)/2)
		}
	}
}

func TestElapsedTimeKeepsTheMeasuredValuePastTheAllowance(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	model.turns = []time.Duration{100 * time.Second}
	got := runPlanner(t, model.planner(), batch)[0]

	if got.Outcome != "processingLimit" || got.Usage.Processing != 90*time.Second || got.Elapsed != 100*time.Second ||
		got.Plan != nil || got.Reason != "processingLimit" {
		t.Errorf("run = %+v, want 100s measured, 90s charged and no plan", got)
	}
}

func TestOnlyACompletedOrLimitedCheckedResultHasAPlan(t *testing.T) {
	tests := map[string]struct {
		places  int
		change  func(*scriptedModel)
		outcome string
		reason  string
		stops   []string
		rows    int
	}{
		"a limited checked result": {
			places: 9, change: func(m *scriptedModel) { m.refused = 3 },
			outcome: "repairLimit", stops: []string{"06:00-07:00"}, rows: 11,
		},
		"a failure after a checked draft": {
			places: 9, change: func(m *scriptedModel) { m.refused, m.outage = 1, true },
			outcome: "providerUnavailable", reason: "providerUnavailable", rows: 7,
		},
		"a shortfall": {
			places: 7, change: func(*scriptedModel) {},
			outcome: "candidateShortfall", reason: "candidateShortfall", rows: 3,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			batch, model := plannerBatch(t, tc.places)
			batch.Requests = batch.Requests[:1]
			tc.change(model)
			runs, err := model.planner().Run(t.Context(), batch)
			if err != nil {
				t.Fatal(err)
			}
			got := runs[0]
			var stops []string
			if got.Plan != nil {
				for _, stop := range got.Plan.Stops {
					stops = append(stops, stop.Start+"-"+stop.End)
				}
			}
			if got.Outcome != tc.outcome || got.Reason != tc.reason || !slices.Equal(stops, tc.stops) || len(got.Attempts) != tc.rows {
				t.Errorf("run = %+v with stops %v and %d rows, want %+v", got, stops, len(got.Attempts), tc)
			}
			if lines := written(t, evaluation.WritePlans, runs); len(lines) != min(1, len(tc.stops)) {
				t.Errorf("plan lines = %v", lines)
			}
		})
	}
}

// A limit that cuts off a mandatory check leaves a preview that no calculator
// priced, so there is no cost to export.
func TestAnUncheckedPreviewHasNoPlan(t *testing.T) {
	batch, model := plannerBatch(t, 9)
	batch.Requests = batch.Requests[:1]
	planner := evaluation.Intercepting(model.planner(),
		func(request planning.AgentDispatchRequest, reports []planning.AgentAttemptReport) []planning.AgentAttemptReport {
			if request.Operation == planning.AgentCostCheck {
				model.now = model.now.Add(90 * time.Second)
			}
			return reports
		})
	runs, err := planner.Run(t.Context(), batch)
	if err != nil {
		t.Fatal(err)
	}

	got := runs[0]
	if got.State != "limited" || got.Plan != nil || got.Reason != "processingLimit" ||
		got.Result == nil || got.Result.Value.Validation != "unchecked" || len(got.Attempts) != proposalTool+evidenceTool+1 {
		t.Errorf("run = %+v, want an unchecked preview without a plan after %d rows", got, proposalTool+evidenceTool+1)
	}
}

// checkedRun is a completed run with one checked stop and no tool attempt.
func checkedRun(start, end int) evaluation.RequestRun {
	return evaluation.RequestRun{
		RequestID: "r", State: "completed",
		Result: &planning.AgentAvailableResult[planning.AgentStageResult]{Value: planning.AgentStageResult{
			Validation: "valid",
			Projection: &planning.AgentResultProjection{
				Stops:    []planning.AgentCheckedStop{{Date: "2026-12-31", Place: "p001", StartMinute: start, EndMinute: end}},
				Spending: &planning.AgentResultSpending{Participants: []planning.AgentResultEstimate{{Ref: "me"}}},
			},
		}},
	}
}

func TestPlanStopsUseTheCivilClock(t *testing.T) {
	stop := func(date, start, end string) []evaluation.PlanStop {
		return []evaluation.PlanStop{{Date: date, Place: "p001", Start: start, End: end, Items: []evaluation.PlanItem{}}}
	}
	for name, tc := range map[string]struct {
		start, end int
		stops      []evaluation.PlanStop
		reason     string
	}{
		"ends at midnight":        {start: 1380, end: 1440, stops: stop("2026-12-31", "23:00", "24:00")},
		"starts after midnight":   {start: 1470, end: 1530, stops: stop("2027-01-01", "00:30", "01:30")},
		"starts at midnight":      {start: 1440, end: 1500, stops: stop("2027-01-01", "00:00", "01:00")},
		"continues past midnight": {start: 1380, end: 1500, reason: "unrepresentable"},
	} {
		plan, reason, err := evaluation.PlanOf(checkedRun(tc.start, tc.end))
		var stops []evaluation.PlanStop
		if plan != nil {
			stops = plan.Stops
		}
		if err != nil || reason != tc.reason || !reflect.DeepEqual(stops, tc.stops) {
			t.Errorf("%s = %+v, %q, %v, want %+v, %q", name, stops, reason, err, tc.stops, tc.reason)
		}
	}
}

func TestAPlanThatDoesNotReconcileFailsIntegrity(t *testing.T) {
	run := checkedRun(540, 600)
	run.Usage.ToolAttempts = 2

	plan, _, err := evaluation.PlanOf(run)

	if plan != nil || !errors.Is(err, evaluation.ErrEvidenceIntegrity) {
		t.Errorf("plan = %+v, error = %v, want an evidence integrity failure", plan, err)
	}
}
