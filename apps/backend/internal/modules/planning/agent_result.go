package planning

import (
	"cmp"
	"math"
	"reflect"
	"slices"
)

// AgentResultProjection is the safe record of one checked draft or unchecked
// preview. It names travelers by run-local reference and holds no display name,
// account or cap.
type AgentResultProjection struct {
	// CheckOrder numbers the results of a selection revision as checked.
	CheckOrder int `json:"checkOrder"`
	// ReleaseID is the pinned release the result was checked against.
	ReleaseID string             `json:"releaseId"`
	Stops     []AgentCheckedStop `json:"stops"`
	// Spending is nil unless both mandatory checks finished.
	Spending   *AgentResultSpending   `json:"spending,omitempty"`
	Violations []AgentResultViolation `json:"violations,omitempty"`
	Warnings   []AgentResultWarning   `json:"warnings,omitempty"`
}

// AgentResultSpending is what a draft costs against the run's evidence.
type AgentResultSpending struct {
	Participants []AgentResultEstimate `json:"participants"`
	Stops        []AgentResultStopCost `json:"stops"`
	TotalVnd     Vnd                   `json:"totalVnd"`
}

// AgentResultEstimate is one traveler's estimate.
type AgentResultEstimate struct {
	Ref                  string `json:"ref"`
	EstimateVnd          Vnd    `json:"estimateVnd"`
	Complete             bool   `json:"complete"`
	ExceedsApplicableCap bool   `json:"exceedsApplicableCap"`
}

// AgentResultStopCost is the cost of one stop, by its index in the draft.
type AgentResultStopCost struct {
	StopIndex int               `json:"stopIndex"`
	Costs     []AgentResultCost `json:"costs"`
}

// AgentResultCost is one traveler's cost at a stop. A nil amount could not be
// established.
type AgentResultCost struct {
	Ref            string `json:"ref"`
	VisitChargeVnd *Vnd   `json:"visitChargeVnd"`
	AddOnsVnd      Vnd    `json:"addOnsVnd"`
	TotalVnd       *Vnd   `json:"totalVnd"`
}

// AgentResultViolation is one broken rule, by draft position and reference.
type AgentResultViolation struct {
	Code      ViolationCode `json:"code"`
	StopIndex *int          `json:"stopIndex,omitempty"`
	Ref       string        `json:"ref,omitempty"`
	Item      OptionID      `json:"item,omitempty"`
	Date      string        `json:"date,omitempty"`
	CivilDate string        `json:"civilDate,omitempty"`
}

// AgentResultWarning is uncertain evidence about a draft.
type AgentResultWarning struct {
	Code      WarningCode `json:"code"`
	StopIndex *int        `json:"stopIndex,omitempty"`
	Date      string      `json:"date,omitempty"`
	CivilDate string      `json:"civilDate,omitempty"`
}

// AgentRejectedOutput is why an output was refused as a draft, as rules and
// positions without any model text. A reclaimed claim repairs from it.
type AgentRejectedOutput struct {
	SelectionRevision int64                  `json:"selectionRevision"`
	OutputErrors      []AgentSchemaViolation `json:"outputErrors,omitempty"`
	DraftErrors       []AgentDraftProblem    `json:"draftErrors,omitempty"`
}

func (r *AgentRejectedOutput) forSelection(revision *int64) *AgentRejectedOutput {
	if r == nil || revision == nil || r.SelectionRevision != *revision {
		return nil
	}
	rejected := *r
	rejected.OutputErrors, rejected.DraftErrors = slices.Clone(r.OutputErrors), slices.Clone(r.DraftErrors)
	return &rejected
}

// Keep records a draft or preview just checked for a selection revision, next
// in check order, and makes Result the one the run can offer. Results of another
// revision are dropped, and so are the errors of an earlier rejected output.
func (d *AgentStageData) Keep(revision int64, validation string, projection AgentResultProjection) {
	d.Results, d.Rejected = agentResultsOf(d.Results, &revision), nil
	projection.CheckOrder = 1
	if last := len(d.Results) - 1; last >= 0 {
		projection.CheckOrder = agentCheckOrder(d.Results[last].Value) + 1
	}
	var places []string
	for _, stop := range projection.Stops {
		if !slices.Contains(places, stop.Place) {
			places = append(places, stop.Place)
		}
	}
	kept := cloneAgentResult(AgentAvailableResult[AgentStageResult]{SelectionRevision: &revision,
		Value: AgentStageResult{Validation: validation, PlaceIDs: places, Projection: &projection}})
	d.Results = append(d.Results, kept)
	d.Result = preferredAgentResult(d.Result.ForSelection(&revision), &kept)
}

// retain puts back the saved results of the same selection revision that d
// left out, and offers the preferred of the two available ones.
func (d *AgentStageData) retain(saved AgentStageData) {
	results := slices.Clone(saved.Results)
	for _, result := range d.Results {
		if !slices.ContainsFunc(saved.Results, func(s AgentAvailableResult[AgentStageResult]) bool {
			return reflect.DeepEqual(s, result)
		}) {
			results = append(results, result)
		}
	}
	d.Results, d.Result = results, preferredAgentResult(saved.Result, d.Result)
}

var agentValidationRank = map[string]int{"unchecked": 0, "invalid": 1, "valid": 2}

// preferredAgentResult is what a run offers of two results of one selection
// revision: a valid draft, else the checked draft with the fewest violations,
// else a preview, and among equals the one checked later.
func preferredAgentResult(current, next *AgentAvailableResult[AgentStageResult]) *AgentAvailableResult[AgentStageResult] {
	if current == nil {
		return next
	}
	if next == nil {
		return current
	}
	if cmp.Or(
		cmp.Compare(agentValidationRank[next.Value.Validation], agentValidationRank[current.Value.Validation]),
		cmp.Compare(agentViolationCount(current.Value), agentViolationCount(next.Value)),
		cmp.Compare(agentCheckOrder(next.Value), agentCheckOrder(current.Value)),
	) < 0 {
		return current
	}
	return next
}

// agentViolationCount ranks checked drafts that break rules. An earlier result
// that kept no count ranks behind any counted one. A preview's violations are
// not exhaustive, so they do not rank it.
func agentViolationCount(result AgentStageResult) int {
	switch {
	case result.Validation != "invalid":
		return 0
	case result.Projection == nil:
		return math.MaxInt
	}
	return len(result.Projection.Violations)
}

func agentCheckOrder(result AgentStageResult) int {
	if result.Projection == nil {
		return 0
	}
	return result.Projection.CheckOrder
}

// agentResultsOf copies the results of a selection revision.
func agentResultsOf(results []AgentAvailableResult[AgentStageResult], revision *int64) []AgentAvailableResult[AgentStageResult] {
	var matching []AgentAvailableResult[AgentStageResult]
	for i := range results {
		if result := results[i].ForSelection(revision); result != nil {
			matching = append(matching, cloneAgentResult(*result))
		}
	}
	return matching
}

// cloneAgentResult copies a result so that no list is shared with it.
func cloneAgentResult(result AgentAvailableResult[AgentStageResult]) AgentAvailableResult[AgentStageResult] {
	if result.SelectionRevision != nil {
		revision := *result.SelectionRevision
		result.SelectionRevision = &revision
	}
	result.Value.PlaceIDs = slices.Clone(result.Value.PlaceIDs)
	if result.Value.Projection != nil {
		result.Value.Projection = result.Value.Projection.clone()
	}
	return result
}

func (p AgentResultProjection) clone() *AgentResultProjection {
	p.Stops = slices.Clone(p.Stops)
	for i := range p.Stops {
		p.Stops[i].Selections = slices.Clone(p.Stops[i].Selections)
		for j := range p.Stops[i].Selections {
			p.Stops[i].Selections[j].Options = slices.Clone(p.Stops[i].Selections[j].Options)
		}
	}
	if p.Spending != nil {
		spending := *p.Spending
		spending.Participants = slices.Clone(spending.Participants)
		spending.Stops = slices.Clone(spending.Stops)
		for i := range spending.Stops {
			spending.Stops[i].Costs = slices.Clone(spending.Stops[i].Costs)
		}
		p.Spending = &spending
	}
	p.Violations, p.Warnings = slices.Clone(p.Violations), slices.Clone(p.Warnings)
	return &p
}

// validateAgentResult refuses a result whose fields contradict each other. One
// without a projection was written before results kept one, so only its state
// and places can be judged.
func validateAgentResult(result AgentAvailableResult[AgentStageResult]) error {
	if result.SelectionRevision != nil && *result.SelectionRevision <= 0 {
		return ErrAgentCheckpointInvalid
	}
	for _, id := range result.Value.PlaceIDs {
		if !placeIDPattern.MatchString(id) {
			return ErrAgentCheckpointInvalid
		}
	}
	projection := result.Value.Projection
	var consistent bool
	switch result.Value.Validation {
	case "valid":
		consistent = projection == nil || projection.Spending != nil && len(projection.Violations) == 0
	case "invalid":
		consistent = projection == nil || projection.Spending != nil && len(projection.Violations) > 0
	case "unchecked":
		consistent = projection == nil || projection.Spending == nil
	}
	if !consistent || (projection != nil && (projection.CheckOrder <= 0 || projection.ReleaseID == "")) {
		return ErrAgentCheckpointInvalid
	}
	return nil
}
