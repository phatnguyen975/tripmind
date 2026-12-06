package groups

import (
	"context"
	"errors"
	"testing"
)

func TestReplaceStoresTheRequestersCapAndReturnsTheirLimits(t *testing.T) {
	budget, mine, effective := int64(2_000_000), int64(700_000), int64(700_000)
	locker := &lockerStub{change: &changeStub{group: Group{Limits: Limits{GroupBudgetVnd: &budget, MyCapVnd: &mine, EffectiveCapVnd: &effective}}}}

	got, err := GroupMyCap{Store: locker}.Replace(context.Background(), memberActor, viewedGroupID, ptr(int64(700_000)))
	if err != nil || got.GroupBudgetVnd != &budget || got.MyCapVnd != &mine || got.EffectiveCapVnd != &effective {
		t.Fatalf("Replace = (%+v, %v), want the limits read after the change", got, err)
	}
	if len(locker.calls) != 1 || locker.calls[0] != [2]string{viewedGroupID, "member-id"} {
		t.Fatalf("lock calls = %v, want one lock for the requester only", locker.calls)
	}
	if len(locker.change.caps) != 1 || locker.change.caps[0] == nil || *locker.change.caps[0] != 700_000 {
		t.Fatalf("stored caps = %v, want 700000 once", locker.change.caps)
	}
}

func TestReplaceAnyMemberMayChangeTheirOwnCapAndNullClearsIt(t *testing.T) {
	for name, organizer := range map[string]bool{"organizer": true, "member": false} {
		locker := &lockerStub{change: &changeStub{organizer: organizer}}
		if _, err := (GroupMyCap{Store: locker}).Replace(context.Background(), memberActor, viewedGroupID, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(locker.change.caps) != 1 || locker.change.caps[0] != nil {
			t.Fatalf("%s: stored caps = %v, want one clear", name, locker.change.caps)
		}
	}
}

func TestReplaceAcceptsTheCapBoundsAndACapAboveTheBudget(t *testing.T) {
	for _, vnd := range []int64{BudgetMinVnd, BudgetMaxVnd, 3_000_000} {
		locker := &lockerStub{change: &changeStub{}}
		if _, err := (GroupMyCap{Store: locker}).Replace(context.Background(), memberActor, viewedGroupID, &vnd); err != nil || len(locker.change.caps) != 1 {
			t.Errorf("%d: error = %v, caps = %v", vnd, err, locker.change.caps)
		}
	}
}

func TestReplaceRejectsInvalidCapsBeforeLocking(t *testing.T) {
	for _, vnd := range []int64{0, -5_000, BudgetMinVnd - 1, BudgetMaxVnd + 1} {
		locker := &lockerStub{change: &changeStub{}}
		_, err := GroupMyCap{Store: locker}.Replace(context.Background(), memberActor, viewedGroupID, &vnd)
		if !errors.Is(err, ErrInvalidCap) || len(locker.calls) != 0 || len(locker.change.caps) != 0 {
			t.Errorf("%d: error = %v, lock calls = %d; want ErrInvalidCap, no lock and no write", vnd, err, len(locker.calls))
		}
	}
}

func TestReplaceDeniesAnIneligibleActorAndHidesAnUnknownGroup(t *testing.T) {
	for _, test := range []struct {
		name  string
		actor Actor
		id    string
		want  error
	}{
		{"suspended", Actor{AccountID: "a", Role: "member", Status: "suspended"}, viewedGroupID, ErrAccessDenied},
		{"administrator", Actor{AccountID: "a", Role: "admin", Status: "active"}, viewedGroupID, ErrAccessDenied},
		{"malformed identifier", memberActor, "not-a-uuid", ErrGroupNotFound},
	} {
		locker := &lockerStub{change: &changeStub{}}
		_, err := GroupMyCap{Store: locker}.Replace(context.Background(), test.actor, test.id, ptr(int64(900_000)))
		if !errors.Is(err, test.want) || len(locker.calls) != 0 {
			t.Errorf("%s: error = %v, lock calls = %d; want %v and no lock", test.name, err, len(locker.calls), test.want)
		}
	}
	locker := &lockerStub{err: ErrGroupNotFound, change: &changeStub{}}
	if _, err := (GroupMyCap{Store: locker}).Replace(context.Background(), memberActor, viewedGroupID, ptr(int64(900_000))); !errors.Is(err, ErrGroupNotFound) || len(locker.change.caps) != 0 {
		t.Fatalf("non-member: error = %v, caps = %v", err, locker.change.caps)
	}
}

func TestReplacePassesThroughFailures(t *testing.T) {
	failure := errors.New("write failed")
	for name, locker := range map[string]*lockerStub{
		"lock failure":  {err: failure},
		"write failure": {change: &changeStub{setErr: failure}},
		"read failure":  {change: &changeStub{readErr: failure}},
	} {
		if _, err := (GroupMyCap{Store: locker}).Replace(context.Background(), memberActor, viewedGroupID, ptr(int64(900_000))); !errors.Is(err, failure) {
			t.Errorf("%s: error = %v, want the failure", name, err)
		}
	}
	if _, err := (GroupMyCap{}).Replace(context.Background(), memberActor, viewedGroupID, nil); err == nil {
		t.Error("a missing store was accepted")
	}
}
