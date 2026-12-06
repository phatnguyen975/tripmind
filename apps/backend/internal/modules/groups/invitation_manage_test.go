package groups

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStatusReportsALiveLinkWithItsExpiry(t *testing.T) {
	expiry := issueInstant.AddDate(0, 0, 7)
	locker := &lockerStub{change: &changeStub{organizer: true, live: true, expiry: expiry}}
	// The clock carries sub-second detail the judging instant drops.
	read := InvitationStatusRead{Store: locker, Now: fixedClock(issueInstant.Add(time.Hour + 500*time.Millisecond))}

	got, err := read.Status(context.Background(), memberActor, viewedGroupID)
	if err != nil || !got.Live || !got.ExpiresAt.Equal(expiry) {
		t.Fatalf("Status = (%+v, %v), want a live link expiring %v", got, err, expiry)
	}
	if len(locker.calls) != 1 || locker.calls[0] != [2]string{viewedGroupID, "member-id"} {
		t.Fatalf("lock calls = %v, want one lock for the requester", locker.calls)
	}
	if want := issueInstant.Add(time.Hour); len(locker.change.liveAt) != 1 || !locker.change.liveAt[0].Equal(want) {
		t.Fatalf("judged at %v, want the clock's whole-second UTC instant %v", locker.change.liveAt, want)
	}
}

func TestStatusReportsNoLiveLinkWithoutAnExpiry(t *testing.T) {
	// The store may hand back a stale expiry with live false; it is not shown.
	locker := &lockerStub{change: &changeStub{organizer: true, live: false, expiry: issueInstant}}
	got, err := InvitationStatusRead{Store: locker, Now: fixedClock(issueInstant)}.Status(context.Background(), memberActor, viewedGroupID)
	if err != nil || got.Live || !got.ExpiresAt.IsZero() {
		t.Fatalf("Status = (%+v, %v), want not live and no expiry", got, err)
	}
}

func TestStatusAndRevokeAreOrganizerOnly(t *testing.T) {
	locker := &lockerStub{change: &changeStub{organizer: false, live: true, expiry: issueInstant}}
	if _, err := (InvitationStatusRead{Store: locker}).Status(context.Background(), memberActor, viewedGroupID); !errors.Is(err, ErrOrganizerRequired) {
		t.Fatalf("Status error = %v, want ErrOrganizerRequired", err)
	}
	if err := (InvitationRevoke{Store: locker}).Revoke(context.Background(), memberActor, viewedGroupID); !errors.Is(err, ErrOrganizerRequired) {
		t.Fatalf("Revoke error = %v, want ErrOrganizerRequired", err)
	}
	if len(locker.change.revokedAt) != 0 {
		t.Fatalf("a non-organizer revoked a link: %v", locker.change.revokedAt)
	}
}

func TestStatusAndRevokeCheckAccessBeforeTouchingStorage(t *testing.T) {
	for _, test := range []struct {
		name    string
		actor   Actor
		groupID string
		want    error
	}{
		{"business account", Actor{AccountID: "a", Role: "business", Status: "active"}, viewedGroupID, ErrAccessDenied},
		{"suspended member", Actor{AccountID: "a", Role: "member", Status: "suspended"}, viewedGroupID, ErrAccessDenied},
		{"malformed identifier", memberActor, "not-a-uuid", ErrGroupNotFound},
	} {
		locker := &lockerStub{change: &changeStub{organizer: true}}
		_, statusErr := InvitationStatusRead{Store: locker}.Status(context.Background(), test.actor, test.groupID)
		revokeErr := InvitationRevoke{Store: locker}.Revoke(context.Background(), test.actor, test.groupID)
		if !errors.Is(statusErr, test.want) || !errors.Is(revokeErr, test.want) || len(locker.calls) != 0 {
			t.Errorf("%s: errors = %v, %v, lock calls = %d; want %v and none", test.name, statusErr, revokeErr, len(locker.calls), test.want)
		}
	}
}

func TestStatusAndRevokeHideAGroupTheRequesterDoesNotBelongTo(t *testing.T) {
	locker := &lockerStub{err: ErrGroupNotFound}
	if _, err := (InvitationStatusRead{Store: locker}).Status(context.Background(), memberActor, viewedGroupID); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("Status error = %v, want ErrGroupNotFound", err)
	}
	if err := (InvitationRevoke{Store: locker}).Revoke(context.Background(), memberActor, viewedGroupID); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("Revoke error = %v, want ErrGroupNotFound", err)
	}
}

func TestRevokeRevokesTheOpenLinkAtTheClockInstant(t *testing.T) {
	locker := &lockerStub{change: &changeStub{organizer: true}}
	err := InvitationRevoke{Store: locker, Now: fixedClock(issueInstant.Add(250 * time.Millisecond))}.Revoke(context.Background(), memberActor, viewedGroupID)
	if err != nil {
		t.Fatal(err)
	}
	if len(locker.calls) != 1 || len(locker.change.revokedAt) != 1 || !locker.change.revokedAt[0].Equal(issueInstant) {
		t.Fatalf("lock calls = %v, revoked at %v; want one revocation at %v", locker.calls, locker.change.revokedAt, issueInstant)
	}
}

func TestStatusAndRevokePropagateStorageFailures(t *testing.T) {
	failure := errors.New("storage failed")
	failing := &lockerStub{change: &changeStub{organizer: true, setErr: failure}}
	if _, err := (InvitationStatusRead{Store: failing}).Status(context.Background(), memberActor, viewedGroupID); !errors.Is(err, failure) {
		t.Fatalf("Status error = %v, want the failure", err)
	}
	if err := (InvitationRevoke{Store: failing}).Revoke(context.Background(), memberActor, viewedGroupID); !errors.Is(err, failure) {
		t.Fatalf("Revoke error = %v, want the failure", err)
	}
	if _, err := (InvitationStatusRead{}).Status(context.Background(), memberActor, viewedGroupID); err == nil {
		t.Fatal("Status succeeded without a store")
	}
	if err := (InvitationRevoke{}).Revoke(context.Background(), memberActor, viewedGroupID); err == nil {
		t.Fatal("Revoke succeeded without a store")
	}
}
