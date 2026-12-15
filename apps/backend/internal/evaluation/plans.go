package evaluation

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// Plan is one line of the published plans file.
type Plan struct {
	RequestID string     `json:"requestId"`
	Stops     []PlanStop `json:"stops"`
	// PerPersonCost is the calculator's estimate of each participant.
	PerPersonCost map[string]planning.Vnd `json:"perPersonCost"`
	ToolCalls     int                     `json:"toolCalls"`
	Seconds       float64                 `json:"seconds"`
}

// PlanStop is one visit on a civil date.
type PlanStop struct {
	Date  string     `json:"date"`
	Place string     `json:"place"`
	Start string     `json:"start"`
	End   string     `json:"end"`
	Items []PlanItem `json:"items"`
}

// PlanItem is one menu item, the units each listed member has of it.
type PlanItem struct {
	Item string   `json:"item"`
	Qty  int64    `json:"qty"`
	For  []string `json:"for"`
}

// reasonUnrepresentable is why a schedule that the published format cannot
// state has no plan.
const reasonUnrepresentable = "unrepresentable"

// planOf is the plan a run exports, or the reason it has none. Only a run that
// completed or met a limit has one, and only for a result that both mandatory
// checks priced, so the exporter computes no cost.
func planOf(run RequestRun) (*Plan, string, error) {
	if (run.State != "completed" && run.State != "limited") || run.Result == nil ||
		run.Result.Value.Projection == nil || run.Result.Value.Projection.Spending == nil {
		return nil, run.Outcome, nil
	}
	if len(run.Attempts) != run.Usage.ToolAttempts {
		return nil, "", fmt.Errorf("%w: %d tool log rows for %d counted attempts",
			ErrEvidenceIntegrity, len(run.Attempts), run.Usage.ToolAttempts)
	}
	checked := run.Result.Value.Projection
	plan := &Plan{
		RequestID: run.RequestID, Stops: make([]PlanStop, len(checked.Stops)), PerPersonCost: map[string]planning.Vnd{},
		ToolCalls: run.Usage.ToolAttempts, Seconds: run.Elapsed.Seconds(),
	}
	for i, stop := range checked.Stops {
		exported, ok, err := planStop(stop)
		if err != nil {
			return nil, "", err
		}
		if !ok {
			return nil, reasonUnrepresentable, nil
		}
		plan.Stops[i] = exported
	}
	for _, person := range checked.Spending.Participants {
		plan.PerPersonCost[person.Ref] = person.EstimateVnd
	}
	return plan, "", nil
}

const minutesPerDay = 24 * 60

// planStop states a checked stop on the civil date it starts on, where 24:00
// is the end of that day. A visit that continues into the next day cannot be
// stated without splitting it, which would change its charge and travel.
func planStop(stop planning.AgentCheckedStop) (PlanStop, bool, error) {
	date, err := time.Parse(time.DateOnly, stop.Date)
	if err != nil {
		return PlanStop{}, false, fmt.Errorf("read the date of a checked stop: %w", err)
	}
	// Minutes count from the midnight of the trip date.
	days := stop.StartMinute / minutesPerDay
	start, end := stop.StartMinute-days*minutesPerDay, stop.EndMinute-days*minutesPerDay
	if end > minutesPerDay {
		return PlanStop{}, false, nil
	}
	clock := func(minute int) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }
	return PlanStop{
		Date: date.AddDate(0, 0, days).Format(time.DateOnly), Place: stop.Place,
		Start: clock(start), End: clock(end), Items: planItems(stop.Selections),
	}, true, nil
}

// planItems lists each item once for every quantity of it, with the members
// who have that many.
func planItems(selections []planning.AgentDraftSelection) []PlanItem {
	items := []PlanItem{}
	for _, selection := range selections {
		for _, option := range selection.Options {
			i := slices.IndexFunc(items, func(item PlanItem) bool {
				return item.Item == option.OptionID && item.Qty == option.Quantity
			})
			if i < 0 {
				i, items = len(items), append(items, PlanItem{Item: option.OptionID, Qty: option.Quantity})
			}
			items[i].For = append(items[i].For, selection.Ref)
		}
	}
	return items
}

// WritePlans writes the plans file: one line for each request that has a plan.
func WritePlans(w io.Writer, runs []RequestRun) error {
	lines := json.NewEncoder(w)
	for _, run := range runs {
		if run.Plan == nil {
			continue
		}
		if err := lines.Encode(run.Plan); err != nil {
			return err
		}
	}
	return nil
}
