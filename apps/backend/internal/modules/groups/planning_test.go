package groups

import (
	"context"
	"errors"
	"testing"
)

type planningStoreStub struct {
	calls  [][2]string
	result PlanningInputs
	err    error

	groupIDs   []string
	groupCalls []string
	groupErr   error
}

func (s *planningStoreStub) MemberGroupIDs(_ context.Context, accountID string) ([]string, error) {
	s.groupCalls = append(s.groupCalls, accountID)
	return s.groupIDs, s.groupErr
}

func (s *planningStoreStub) PlanningInputsForMember(_ context.Context, groupID, accountID string) (PlanningInputs, error) {
	s.calls = append(s.calls, [2]string{groupID, accountID})
	return s.result, s.err
}

func int64Ptr(v int64) *int64 { return &v }

func TestPlanningReturnsMembershipBudgetAndEligibleCaps(t *testing.T) {
	store := &planningStoreStub{result: PlanningInputs{
		GroupBudgetVnd: int64Ptr(3_000_000),
		Members: []PlanningMember{
			{AccountID: "linh", DisplayName: "Linh", IsOrganizer: true, Eligible: true},
			{AccountID: "minh", DisplayName: "Minh", Eligible: true, PersonalCapVnd: int64Ptr(800_000)},
			{AccountID: "an", DisplayName: "An", Eligible: true, PersonalCapVnd: int64Ptr(600_000)},
		},
	}}

	got, err := GroupPlanning{Store: store}.Read(context.Background(), memberActor, viewedGroupID)
	if err != nil {
		t.Fatal(err)
	}
	if got.GroupBudgetVnd == nil || *got.GroupBudgetVnd != 3_000_000 || len(got.Members) != 3 {
		t.Fatalf("Read = %+v, want the budget and three members", got)
	}
	if got.Members[0].AccountID != "linh" || !got.Members[0].IsOrganizer || got.Members[0].PersonalCapVnd != nil ||
		got.Members[1].PersonalCapVnd == nil || *got.Members[1].PersonalCapVnd != 800_000 ||
		got.Members[2].PersonalCapVnd == nil || *got.Members[2].PersonalCapVnd != 600_000 {
		t.Fatalf("members = %+v, want Linh organizer without a cap, then Minh 800000 and An 600000", got.Members)
	}
	if len(store.calls) != 1 || store.calls[0] != [2]string{viewedGroupID, "member-id"} {
		t.Fatalf("store calls = %v, want one membership-checked read for the actor", store.calls)
	}
}

func TestPlanningNeverCarriesACapForAMemberWhoIsNotEligible(t *testing.T) {
	store := &planningStoreStub{result: PlanningInputs{Members: []PlanningMember{
		{AccountID: "an", DisplayName: "An", Eligible: false, PersonalCapVnd: int64Ptr(600_000)},
		{AccountID: "minh", DisplayName: "Minh", Eligible: true, PersonalCapVnd: int64Ptr(800_000)},
	}}}

	got, err := GroupPlanning{Store: store}.Read(context.Background(), memberActor, viewedGroupID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Members[0].Eligible || got.Members[0].PersonalCapVnd != nil {
		t.Fatalf("ineligible member = %+v, want no cap", got.Members[0])
	}
	if got.Members[1].PersonalCapVnd == nil || *got.Members[1].PersonalCapVnd != 800_000 {
		t.Fatalf("eligible member = %+v, want the cap kept", got.Members[1])
	}
	if got.GroupBudgetVnd != nil {
		t.Fatalf("GroupBudgetVnd = %v, want none for a group without a budget", *got.GroupBudgetVnd)
	}
}

func TestPlanningCanonicalizesTheGroupIdentifier(t *testing.T) {
	store := &planningStoreStub{}
	if _, err := (GroupPlanning{Store: store}).Read(context.Background(), memberActor, "0B9C3C1E-6F2A-4D5E-9A87-2F1C7D3E4B51"); err != nil {
		t.Fatal(err)
	}
	if len(store.calls) != 1 || store.calls[0][0] != viewedGroupID {
		t.Fatalf("store calls = %v, want the lower-case identifier", store.calls)
	}
}

func TestPlanningDeniesAnIneligibleActorWithoutReadingTheStore(t *testing.T) {
	for _, actor := range []Actor{
		{},
		{AccountID: "a", Role: "member", Status: "suspended"},
		{AccountID: "a", Role: "member", Status: "pending_activation"},
		{AccountID: "a", Role: "business", Status: "active"},
		{AccountID: "a", Role: "admin", Status: "active"},
	} {
		store := &planningStoreStub{}
		_, err := GroupPlanning{Store: store}.Read(context.Background(), actor, viewedGroupID)
		if !errors.Is(err, ErrAccessDenied) || len(store.calls) != 0 {
			t.Errorf("%+v: error = %v, store calls = %d; want ErrAccessDenied and no store call", actor, err, len(store.calls))
		}
	}
}

func TestPlanningTreatsAMalformedIdentifierAsNotFoundWithoutReading(t *testing.T) {
	for _, id := range []string{"", "not-a-uuid", "0b9c3c1e6f2a4d5e9a872f1c7d3e4b51", "{0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51}"} {
		store := &planningStoreStub{}
		got, err := GroupPlanning{Store: store}.Read(context.Background(), memberActor, id)
		if !errors.Is(err, ErrGroupNotFound) || len(store.calls) != 0 || len(got.Members) != 0 || got.GroupBudgetVnd != nil {
			t.Errorf("%q: (%+v, %v), store calls = %d; want ErrGroupNotFound, no data and no read", id, got, err, len(store.calls))
		}
	}
}

func TestPlanningPassesThroughNotFoundAndStorageErrorsWithoutData(t *testing.T) {
	leaked := PlanningInputs{GroupBudgetVnd: int64Ptr(1_000), Members: []PlanningMember{{AccountID: "x"}}}
	store := &planningStoreStub{result: leaked, err: ErrGroupNotFound}
	if got, err := (GroupPlanning{Store: store}).Read(context.Background(), memberActor, viewedGroupID); !errors.Is(err, ErrGroupNotFound) || len(got.Members) != 0 || got.GroupBudgetVnd != nil {
		t.Fatalf("Read = (%+v, %v), want ErrGroupNotFound and no data", got, err)
	}
	failure := errors.New("connection refused")
	store.err = failure
	if got, err := (GroupPlanning{Store: store}).Read(context.Background(), memberActor, viewedGroupID); !errors.Is(err, failure) || len(got.Members) != 0 {
		t.Fatalf("Read = (%+v, %v), want the storage error and no data", got, err)
	}
	if _, err := (GroupPlanning{}).Read(context.Background(), memberActor, viewedGroupID); err == nil {
		t.Fatal("a missing store must fail")
	}
}

func TestEligibleGroupIDsReturnsTheStoreIdentifiersForTheActor(t *testing.T) {
	store := &planningStoreStub{groupIDs: []string{viewedGroupID, "5d1f0a7c-2b3e-4c49-8e16-7a9b3c2d1e40"}}

	got, err := GroupPlanning{Store: store}.EligibleGroupIDs(context.Background(), memberActor)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != viewedGroupID || got[1] != "5d1f0a7c-2b3e-4c49-8e16-7a9b3c2d1e40" {
		t.Fatalf("EligibleGroupIDs = %v, want both identifiers in store order", got)
	}
	if len(store.groupCalls) != 1 || store.groupCalls[0] != "member-id" || len(store.calls) != 0 {
		t.Fatalf("group reads = %v, planning reads = %v; want one read for the actor", store.groupCalls, store.calls)
	}
}

func TestEligibleGroupIDsIsEmptyAndNotNilForAMemberWithoutGroups(t *testing.T) {
	for label, ids := range map[string][]string{"nil": nil, "empty": {}} {
		store := &planningStoreStub{groupIDs: ids}
		got, err := GroupPlanning{Store: store}.EligibleGroupIDs(context.Background(), memberActor)
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("%s: (%#v, %v), want an empty non-nil list", label, got, err)
		}
	}
}

func TestEligibleGroupIDsDeniesAnIneligibleActorWithoutReadingTheStore(t *testing.T) {
	for _, actor := range []Actor{
		{},
		{AccountID: "a", Role: "member", Status: "suspended"},
		{AccountID: "a", Role: "member", Status: "pending_activation"},
		{AccountID: "a", Role: "business", Status: "active"},
		{AccountID: "a", Role: "admin", Status: "active"},
	} {
		store := &planningStoreStub{groupIDs: []string{viewedGroupID}}
		got, err := GroupPlanning{Store: store}.EligibleGroupIDs(context.Background(), actor)
		_, readErr := GroupPlanning{Store: &planningStoreStub{}}.Read(context.Background(), actor, viewedGroupID)
		if !errors.Is(err, ErrAccessDenied) || err != readErr || len(got) != 0 || len(store.groupCalls) != 0 {
			t.Errorf("%+v: (%v, %v), store calls = %d; want the denial of Read, no data and no store call", actor, got, err, len(store.groupCalls))
		}
	}
}

func TestEligibleGroupIDsPassesStorageErrorsThroughWithoutData(t *testing.T) {
	failure := errors.New("connection refused")
	store := &planningStoreStub{groupIDs: []string{viewedGroupID}, groupErr: failure}
	if got, err := (GroupPlanning{Store: store}).EligibleGroupIDs(context.Background(), memberActor); !errors.Is(err, failure) || len(got) != 0 {
		t.Fatalf("EligibleGroupIDs = (%v, %v), want the storage error and no data", got, err)
	}
	if _, err := (GroupPlanning{}).EligibleGroupIDs(context.Background(), memberActor); err == nil {
		t.Fatal("a missing store must fail")
	}
}
