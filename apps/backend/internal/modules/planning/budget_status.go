package planning

// BudgetState says whether a saved group schedule is within the group's
// current limits.
type BudgetState string

const (
	// WithinLimits means no current limit is exceeded.
	WithinLimits BudgetState = "withinLimits"
	// OverBudget means the group budget or the applicable cap is exceeded.
	OverBudget BudgetState = "overBudget"
)

// LimitKind is a kind of limit a saved schedule can exceed.
type LimitKind string

const (
	// GroupBudgetLimit is the group's current budget.
	GroupBudgetLimit LimitKind = "groupBudget"
	// ApplicableCapLimit is the lowest cap that applies to the schedule.
	ApplicableCapLimit LimitKind = "applicableCap"
)

// BudgetStatus is a saved group schedule's status against the group's current
// limits. It names who is over the applicable cap and never carries a cap, its
// value or its holder.
type BudgetStatus struct {
	State                 BudgetState
	CurrentGroupBudgetVnd int64
	ExceededLimits        []LimitKind
	ParticipantsOverCap   []ParticipantID
}

// CurrentBudgetStatus compares the accepted estimates with the group's current
// limits. The schedule is over budget when the sum of the estimates exceeds the
// current group budget, or an estimate exceeds the applicable cap: the lowest
// cap set among the recorded participants who are currently eligible members.
//
// A group keeps the budget it was given once it has one, so a saved group
// schedule always has a current budget. Should it ever be missing, the budget at
// acceptance stands in for it.
func CurrentBudgetStatus(participants []ScheduleParticipant, current GroupInputs, acceptedBudgetVnd int64) BudgetStatus {
	budget := acceptedBudgetVnd
	if current.GroupBudgetVnd != nil {
		budget = *current.GroupBudgetVnd
	}
	status := BudgetStatus{State: WithinLimits, CurrentGroupBudgetVnd: budget, ExceededLimits: []LimitKind{}, ParticipantsOverCap: []ParticipantID{}}

	var total Vnd
	recorded := make(map[string]bool, len(participants))
	for _, participant := range participants {
		total += participant.EstimateVnd
		recorded[string(participant.ID)] = true
	}
	if int64(total) > budget {
		status.ExceededLimits = append(status.ExceededLimits, GroupBudgetLimit)
	}

	var applicable *int64
	for _, member := range current.Members {
		if recorded[member.AccountID] && member.Eligible && member.PersonalCapVnd != nil && (applicable == nil || *member.PersonalCapVnd < *applicable) {
			applicable = member.PersonalCapVnd
		}
	}
	if applicable != nil {
		for _, participant := range participants {
			if int64(participant.EstimateVnd) > *applicable {
				status.ParticipantsOverCap = append(status.ParticipantsOverCap, participant.ID)
			}
		}
		if len(status.ParticipantsOverCap) > 0 {
			status.ExceededLimits = append(status.ExceededLimits, ApplicableCapLimit)
		}
	}
	if len(status.ExceededLimits) > 0 {
		status.State = OverBudget
	}
	return status
}
