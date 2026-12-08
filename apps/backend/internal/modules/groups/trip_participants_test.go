package groups

import (
	"context"
	"errors"
	"testing"
)

func tripGroup() Group {
	budget, myCap, effective := int64(3_000_000), int64(800_000), int64(600_000)
	return Group{
		ID: viewedGroupID, Name: "Da Lat Trip",
		Members: []Member{
			{ID: "linh", DisplayName: "Linh", IsOrganizer: true, AvailableForTrips: true},
			{ID: "minh", DisplayName: "Minh", AvailableForTrips: true},
			{ID: "an", DisplayName: "An", AvailableForTrips: false},
			{ID: "bao", DisplayName: "Bao", AvailableForTrips: true},
		},
		Limits: Limits{GroupBudgetVnd: &budget, MyCapVnd: &myCap, EffectiveCapVnd: &effective},
	}
}

func TestTripParticipantsSplitsMembersByEligibilityKeepingOrder(t *testing.T) {
	store := &viewStoreStub{group: tripGroup()}

	got, err := GroupTripParticipants{Store: store}.Read(context.Background(), memberActor, viewedGroupID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Da Lat Trip" {
		t.Fatalf("Name = %q, want the group's name from the same read", got.Name)
	}
	if len(got.Eligible) != 3 || got.Eligible[0].ID != "linh" || got.Eligible[1].ID != "minh" || got.Eligible[2].ID != "bao" {
		t.Fatalf("Eligible = %+v, want Linh, Minh and Bao in stored order", got.Eligible)
	}
	if len(got.Unavailable) != 1 || got.Unavailable[0].ID != "an" || got.Unavailable[0].DisplayName != "An" {
		t.Fatalf("Unavailable = %+v, want An only", got.Unavailable)
	}
	limits := got.Limits
	if limits.GroupBudgetVnd == nil || *limits.GroupBudgetVnd != 3_000_000 || limits.MyCapVnd == nil || *limits.MyCapVnd != 800_000 ||
		limits.EffectiveCapVnd == nil || *limits.EffectiveCapVnd != 600_000 {
		t.Fatalf("Limits = %+v, want the group's limits from the same read", limits)
	}
	if len(store.calls) != 1 || store.calls[0] != [2]string{viewedGroupID, "member-id"} {
		t.Fatalf("store calls = %v, want one membership-checked read for the requester", store.calls)
	}
}

func TestTripParticipantsListsNoOneAsEligibleWhenNobodyIs(t *testing.T) {
	store := &viewStoreStub{group: Group{ID: viewedGroupID, Members: []Member{{ID: "an", DisplayName: "An"}}}}
	got, err := GroupTripParticipants{Store: store}.Read(context.Background(), memberActor, viewedGroupID)
	if err != nil || got.Eligible == nil || len(got.Eligible) != 0 || len(got.Unavailable) != 1 {
		t.Fatalf("Read = (%+v, %v), want empty non-nil Eligible and one unavailable member", got, err)
	}
	empty, err := GroupTripParticipants{Store: &viewStoreStub{group: Group{ID: viewedGroupID}}}.Read(context.Background(), memberActor, viewedGroupID)
	if err != nil || empty.Eligible == nil || empty.Unavailable == nil {
		t.Fatalf("Read = (%+v, %v), want empty non-nil lists", empty, err)
	}
}

func TestTripParticipantsDeniesAndHidesLikeTheGroupView(t *testing.T) {
	for _, actor := range []Actor{
		{},
		{AccountID: "a", Role: "member", Status: "suspended"},
		{AccountID: "a", Role: "member", Status: "pending_activation"},
		{AccountID: "a", Role: "business", Status: "active"},
		{AccountID: "a", Role: "admin", Status: "active"},
	} {
		store := &viewStoreStub{}
		_, err := GroupTripParticipants{Store: store}.Read(context.Background(), actor, viewedGroupID)
		if !errors.Is(err, ErrAccessDenied) || len(store.calls) != 0 {
			t.Errorf("%+v: error = %v, store calls = %d; want ErrAccessDenied and no read", actor, err, len(store.calls))
		}
	}
	for _, id := range []string{"", "not-a-uuid", "0b9c3c1e6f2a4d5e9a872f1c7d3e4b51"} {
		store := &viewStoreStub{}
		_, err := GroupTripParticipants{Store: store}.Read(context.Background(), memberActor, id)
		if !errors.Is(err, ErrGroupNotFound) || len(store.calls) != 0 {
			t.Errorf("%q: error = %v, store calls = %d; want ErrGroupNotFound and no read", id, err, len(store.calls))
		}
	}
	store := &viewStoreStub{err: ErrGroupNotFound}
	if _, err := (GroupTripParticipants{Store: store}).Read(context.Background(), memberActor, viewedGroupID); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("error = %v, want ErrGroupNotFound", err)
	}
	failure := errors.New("connection refused")
	store.err = failure
	if _, err := (GroupTripParticipants{Store: store}).Read(context.Background(), memberActor, viewedGroupID); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want the storage error", err)
	}
	if _, err := (GroupTripParticipants{}).Read(context.Background(), memberActor, viewedGroupID); err == nil {
		t.Fatal("a missing store must fail")
	}
}
