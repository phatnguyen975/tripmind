package domain_test

import (
	"reflect"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning/internal/domain"
)

func ineligibleOf(res domain.SpendingResult) []domain.Violation {
	return violationsOf(res, domain.ViolationParticipantIneligible)
}

// FEAT-004-T04.9-AC-05: a selected participant who is not an eligible member is
// reported once, naming only the participant.
func TestCalculateSpendingReportsASelectedParticipantWhoIsNoLongerEligible(t *testing.T) {
	limits := domain.SpendingLimits{Group: members(
		member("linh", true, nil), member("minh", true, nil), member("an", false, nil),
	)}
	order := []domain.ParticipantID{"linh", "minh", "an"}
	res := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 1000, "minh": 1000, "an": 1000}, order, limits))

	got := ineligibleOf(res)
	want := []domain.Violation{{Code: domain.ViolationParticipantIneligible, ParticipantID: "an"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("participantIneligible violations = %+v, want %+v", got, want)
	}
}

// A participant the group no longer lists is no longer an eligible member
// either.
func TestCalculateSpendingReportsASelectedParticipantTheGroupNoLongerLists(t *testing.T) {
	limits := domain.SpendingLimits{Group: members(member("linh", true, nil))}
	res := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 1000, "bao": 1000}, []domain.ParticipantID{"linh", "bao"}, limits))

	got := ineligibleOf(res)
	want := []domain.Violation{{Code: domain.ViolationParticipantIneligible, ParticipantID: "bao"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("participantIneligible violations = %+v, want %+v", got, want)
	}
}

// A member who is not selected never matters, and neither does an individual
// trip.
func TestCalculateSpendingIgnoresIneligibleMembersWhoAreNotSelected(t *testing.T) {
	limits := domain.SpendingLimits{Group: members(member("linh", true, nil), member("an", false, nil))}
	res := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 1000}, []domain.ParticipantID{"linh"}, limits))
	if got := ineligibleOf(res); len(got) != 0 {
		t.Fatalf("participantIneligible violations = %+v, want none", got)
	}

	individual := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 1000}, []domain.ParticipantID{"linh"}, domain.SpendingLimits{IndividualBudgetVnd: ptr(5000)}))
	if got := ineligibleOf(individual); len(got) != 0 {
		t.Fatalf("an individual trip reports %+v, want none", got)
	}
}

// The violation follows the budget and cap violations, in participant order,
// and the estimate of the ineligible participant is still calculated.
func TestCalculateSpendingListsIneligibleParticipantsAfterTheLimitViolations(t *testing.T) {
	limits := domain.SpendingLimits{Group: &domain.GroupLimits{
		BudgetVnd: ptr(1500),
		Members:   []domain.MemberLimit{member("linh", true, ptr(900)), member("minh", false, nil), member("an", false, nil)},
	}}
	order := []domain.ParticipantID{"linh", "minh", "an"}
	res := domain.CalculateSpending(tripWith(map[domain.ParticipantID]domain.Vnd{"linh": 1000, "minh": 500, "an": 500}, order, limits))

	var codes []domain.ViolationCode
	for _, v := range res.Violations {
		codes = append(codes, v.Code)
	}
	want := []domain.ViolationCode{
		domain.ViolationGroupBudgetExceeded, domain.ViolationParticipantCapExceeded,
		domain.ViolationParticipantIneligible, domain.ViolationParticipantIneligible,
	}
	if !reflect.DeepEqual(codes, want) {
		t.Fatalf("violation codes = %v, want %v", codes, want)
	}
	if got := ineligibleOf(res); got[0].ParticipantID != "minh" || got[1].ParticipantID != "an" {
		t.Fatalf("ineligible participants = %+v, want minh then an", got)
	}
	if got := estimateOf(t, res, "minh"); got != 500 {
		t.Fatalf("estimate of the ineligible participant = %d, want 500", got)
	}
}
