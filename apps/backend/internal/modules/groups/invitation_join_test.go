package groups

import (
	"context"
	"errors"
	"testing"
	"time"
)

type joinStoreStub struct {
	lookupStub
	joins   []InvitationJoinRequest
	result  JoinedGroup
	joinErr error
}

func (s *joinStoreStub) JoinGroup(_ context.Context, join InvitationJoinRequest) (JoinedGroup, error) {
	s.joins = append(s.joins, join)
	return s.result, s.joinErr
}

func newJoinStub() *joinStoreStub {
	return &joinStoreStub{
		lookupStub: lookupStub{groupID: viewedGroupID},
		result:     JoinedGroup{Group: Group{ID: viewedGroupID, Name: "Saigon Weekend"}, Created: true},
	}
}

// TestJoinAppliesTheJoinForTheResolvedGroup covers T04.2-AC-01 and AC-03.
func TestJoinAppliesTheJoinForTheResolvedGroup(t *testing.T) {
	store := newJoinStub()
	join := InvitationJoin{Store: store, Now: fixedClock(issueInstant.Add(789 * time.Millisecond))}

	got, err := join.Join(context.Background(), memberActor, validToken)
	if err != nil || !got.Created || got.Group.ID != viewedGroupID {
		t.Fatalf("Join = (%+v, %v), want the created membership", got, err)
	}
	if len(store.calls) != 1 || store.calls[0].digest != InvitationDigest(validToken) || !store.calls[0].at.Equal(issueInstant) {
		t.Fatalf("lookups = %+v, want the token's digest at the clock's whole-second instant", store.calls)
	}
	want := InvitationJoinRequest{GroupID: viewedGroupID, AccountID: "member-id", Digest: InvitationDigest(validToken), At: issueInstant}
	if len(store.joins) != 1 || store.joins[0] != want {
		t.Fatalf("joins = %+v, want %+v", store.joins, want)
	}

	store.result.Created = false
	if got, err := join.Join(context.Background(), memberActor, validToken); err != nil || got.Created {
		t.Fatalf("an existing member: Join = (%+v, %v), want Created false", got, err)
	}
}

// TestJoinChangesNothingForAnUnusableLink covers T04.2-AC-04 and AC-05.
func TestJoinChangesNothingForAnUnusableLink(t *testing.T) {
	store := newJoinStub()
	store.err = ErrInvitationUnusable
	got, err := InvitationJoin{Store: store}.Join(context.Background(), memberActor, validToken)
	if !errors.Is(err, ErrInvitationUnusable) || got.Group.ID != "" || len(store.joins) != 0 {
		t.Fatalf("Join = (%+v, %v), joins = %d; want the unusable error and no join", got, err, len(store.joins))
	}
}

// TestJoinPassesOnTheTransactionsAnswer covers the re-check inside the lock.
func TestJoinPassesOnTheTransactionsAnswer(t *testing.T) {
	for _, want := range []error{ErrInvitationUnusable, ErrAccessDenied, errors.New("database is down")} {
		store := newJoinStub()
		store.joinErr = want
		got, err := InvitationJoin{Store: store}.Join(context.Background(), memberActor, validToken)
		if !errors.Is(err, want) || got.Group.ID != "" {
			t.Errorf("join error %v: Join = (%+v, %v)", want, got, err)
		}
	}
}

// TestJoinDeniesIneligibleActorsBeforeAnyLookup covers T04.2-AC-06.
func TestJoinDeniesIneligibleActorsBeforeAnyLookup(t *testing.T) {
	for name, actor := range map[string]Actor{
		"pending":       {AccountID: "a", Role: "member", Status: "pending_activation"},
		"suspended":     {AccountID: "a", Role: "member", Status: "suspended"},
		"business":      {AccountID: "a", Role: "business", Status: "active"},
		"administrator": {AccountID: "a", Role: "admin", Status: "active"},
		"no account":    {Role: "member", Status: "active"},
	} {
		store := newJoinStub()
		_, err := InvitationJoin{Store: store}.Join(context.Background(), actor, validToken)
		if !errors.Is(err, ErrAccessDenied) || len(store.calls) != 0 || len(store.joins) != 0 {
			t.Errorf("%s: err = %v, lookups = %d, joins = %d; want denied before any lookup", name, err, len(store.calls), len(store.joins))
		}
	}
}

func TestJoinWithoutAStoreFails(t *testing.T) {
	if _, err := (InvitationJoin{}).Join(context.Background(), memberActor, validToken); err == nil || errors.Is(err, ErrInvitationUnusable) {
		t.Fatalf("err = %v, want a configuration error", err)
	}
}
