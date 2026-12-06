package groups

import (
	"context"
	"errors"
	"testing"
)

type viewStoreStub struct {
	calls [][2]string
	group Group
	err   error
}

func (s *viewStoreStub) GroupForMember(_ context.Context, groupID, accountID string) (Group, error) {
	s.calls = append(s.calls, [2]string{groupID, accountID})
	return s.group, s.err
}

const viewedGroupID = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"

func TestViewReturnsTheGroupToAnEligibleMember(t *testing.T) {
	budget := int64(3_500_000)
	want := Group{ID: viewedGroupID, Name: "Saigon Weekend", Limits: Limits{GroupBudgetVnd: &budget}}
	store := &viewStoreStub{group: want}

	got, err := GroupView{Store: store}.View(context.Background(), memberActor, viewedGroupID)
	if err != nil || got.ID != want.ID || got.Limits.GroupBudgetVnd != &budget {
		t.Fatalf("View = (%+v, %v), want the stored group", got, err)
	}
	if len(store.calls) != 1 || store.calls[0] != [2]string{viewedGroupID, "member-id"} {
		t.Fatalf("store calls = %v, want one lookup for the requester's own membership", store.calls)
	}
}

func TestViewCanonicalizesTheGroupIdentifier(t *testing.T) {
	store := &viewStoreStub{}
	upper := "0B9C3C1E-6F2A-4D5E-9A87-2F1C7D3E4B51"
	if _, err := (GroupView{Store: store}).View(context.Background(), memberActor, upper); err != nil {
		t.Fatal(err)
	}
	if len(store.calls) != 1 || store.calls[0][0] != viewedGroupID {
		t.Fatalf("store calls = %v, want the lower-case identifier", store.calls)
	}
}

func TestViewDeniesAnIneligibleActorBeforeReadingAnything(t *testing.T) {
	for _, actor := range []Actor{
		{AccountID: "a", Role: "member", Status: "suspended"},
		{AccountID: "a", Role: "member", Status: "pending_activation"},
		{AccountID: "a", Role: "business", Status: "active"},
		{AccountID: "a", Role: "admin", Status: "active"},
	} {
		store := &viewStoreStub{}
		_, err := GroupView{Store: store}.View(context.Background(), actor, viewedGroupID)
		if !errors.Is(err, ErrAccessDenied) || len(store.calls) != 0 {
			t.Errorf("%+v: error = %v, store calls = %d; want ErrAccessDenied and no read", actor, err, len(store.calls))
		}
	}
}

func TestViewTreatsAMalformedIdentifierAsNotFoundWithoutReading(t *testing.T) {
	for _, id := range []string{
		"", "not-a-uuid", "0b9c3c1e6f2a4d5e9a872f1c7d3e4b51", "{0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51}",
		" 0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b5", "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b5g",
		"0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51-extra", "../groups",
	} {
		store := &viewStoreStub{}
		_, err := GroupView{Store: store}.View(context.Background(), memberActor, id)
		if !errors.Is(err, ErrGroupNotFound) || len(store.calls) != 0 {
			t.Errorf("%q: error = %v, store calls = %d; want ErrGroupNotFound and no read", id, err, len(store.calls))
		}
	}
}

func TestViewPassesThroughNotFoundAndStorageErrors(t *testing.T) {
	store := &viewStoreStub{err: ErrGroupNotFound}
	if _, err := (GroupView{Store: store}).View(context.Background(), memberActor, viewedGroupID); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("error = %v, want ErrGroupNotFound", err)
	}
	failure := errors.New("connection refused")
	store.err = failure
	if _, err := (GroupView{Store: store}).View(context.Background(), memberActor, viewedGroupID); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want the storage error", err)
	}
	if _, err := (GroupView{}).View(context.Background(), memberActor, viewedGroupID); err == nil {
		t.Fatal("a missing store must fail")
	}
}
