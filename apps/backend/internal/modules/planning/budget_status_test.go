package planning

import (
	"reflect"
	"testing"
)

func capOf(vnd int64) *int64 { return &vnd }

// FEAT-004-T05.3: a saved group schedule is over budget when its total exceeds
// the current group budget or an estimate exceeds the lowest cap set among the
// recorded participants who are still eligible. Nothing in the result is a cap.
func TestCurrentBudgetStatus(t *testing.T) {
	participants := []ScheduleParticipant{
		{ID: "linh", EstimateVnd: 1_400_000},
		{ID: "minh", EstimateVnd: 1_400_000},
	}
	members := func(linh, minh, an GroupMember) GroupInputs {
		linh.AccountID, minh.AccountID, an.AccountID = "linh", "minh", "an"
		return GroupInputs{Members: []GroupMember{linh, minh, an}}
	}
	eligible := GroupMember{Eligible: true}
	budget := func(inputs GroupInputs, vnd int64) GroupInputs { inputs.GroupBudgetVnd = &vnd; return inputs }

	tests := []struct {
		name    string
		current GroupInputs
		want    BudgetStatus
	}{
		{
			"within every limit",
			budget(members(eligible, eligible, eligible), 3_000_000),
			BudgetStatus{State: WithinLimits, CurrentGroupBudgetVnd: 3_000_000, ExceededLimits: []LimitKind{}, ParticipantsOverCap: []ParticipantID{}},
		},
		{
			"a budget cut below the total",
			budget(members(eligible, eligible, eligible), 2_500_000),
			BudgetStatus{State: OverBudget, CurrentGroupBudgetVnd: 2_500_000, ExceededLimits: []LimitKind{GroupBudgetLimit}, ParticipantsOverCap: []ParticipantID{}},
		},
		{
			"a cap below the estimates names everyone over it",
			budget(members(GroupMember{Eligible: true, PersonalCapVnd: capOf(1_000_000)}, eligible, eligible), 3_000_000),
			BudgetStatus{State: OverBudget, CurrentGroupBudgetVnd: 3_000_000, ExceededLimits: []LimitKind{ApplicableCapLimit}, ParticipantsOverCap: []ParticipantID{"linh", "minh"}},
		},
		{
			"the cap of a suspended participant lapses",
			budget(members(GroupMember{Eligible: false, PersonalCapVnd: capOf(1_000_000)}, eligible, eligible), 3_000_000),
			BudgetStatus{State: WithinLimits, CurrentGroupBudgetVnd: 3_000_000, ExceededLimits: []LimitKind{}, ParticipantsOverCap: []ParticipantID{}},
		},
		{
			"the cap of someone outside the schedule is ignored",
			budget(members(eligible, eligible, GroupMember{Eligible: true, PersonalCapVnd: capOf(100_000)}), 3_000_000),
			BudgetStatus{State: WithinLimits, CurrentGroupBudgetVnd: 3_000_000, ExceededLimits: []LimitKind{}, ParticipantsOverCap: []ParticipantID{}},
		},
		{
			"the lowest cap applies and both limits can be exceeded",
			budget(members(GroupMember{Eligible: true, PersonalCapVnd: capOf(1_500_000)}, GroupMember{Eligible: true, PersonalCapVnd: capOf(1_000_000)}, eligible), 2_500_000),
			BudgetStatus{State: OverBudget, CurrentGroupBudgetVnd: 2_500_000, ExceededLimits: []LimitKind{GroupBudgetLimit, ApplicableCapLimit}, ParticipantsOverCap: []ParticipantID{"linh", "minh"}},
		},
		{
			"an estimate equal to the cap is within it",
			budget(members(GroupMember{Eligible: true, PersonalCapVnd: capOf(1_400_000)}, eligible, eligible), 2_800_000),
			BudgetStatus{State: WithinLimits, CurrentGroupBudgetVnd: 2_800_000, ExceededLimits: []LimitKind{}, ParticipantsOverCap: []ParticipantID{}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CurrentBudgetStatus(participants, tc.current, 3_000_000); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("status = %+v, want %+v", got, tc.want)
			}
		})
	}
}
