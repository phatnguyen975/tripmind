package planning

import (
	"reflect"
	"testing"
)

// FEAT-006-T06.8-AC-01: generation checks a run against the budget and caps
// pinned at its admission, naming travelers by reference only.
func TestAgentAdmissionSnapshotLimits(t *testing.T) {
	budget, capVnd := Vnd(900_000), Vnd(200_000)
	pinned := int64(200_000)
	participants := []AgentAdmissionParticipant{
		{Ref: "traveler-1", AccountID: "a", PersonalCapVnd: &pinned}, {Ref: "traveler-2", AccountID: "b"},
	}
	group := AgentAdmissionSnapshot{Scope: GroupTrip, BudgetVnd: 900_000, Participants: participants}
	want := AgentSpendingLimits{Mode: GroupTrip, BudgetVnd: &budget, Members: []AgentMemberLimit{
		{Ref: "traveler-1", Eligible: true, CapVnd: &capVnd}, {Ref: "traveler-2", Eligible: true},
	}}
	if got := group.SpendingLimits(); !reflect.DeepEqual(got, want) {
		t.Errorf("group limits = %+v, want %+v", got, want)
	}
	alone := AgentAdmissionSnapshot{Scope: IndividualTrip, BudgetVnd: 900_000, Participants: participants[1:]}
	if got := alone.SpendingLimits(); !reflect.DeepEqual(got, AgentSpendingLimits{Mode: IndividualTrip, BudgetVnd: &budget}) {
		t.Errorf("individual limits = %+v", got)
	}
}
