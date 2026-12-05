package accounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestGoogleLinkRejectsIneligibleActorsBeforeStorage(t *testing.T) {
	now := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	continuations := NewGoogleContinuations(testContinuationKey())
	proof, err := continuations.Issue(GoogleLinkContinuationPurpose, "subject", "account", nil, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range []Authority{
		{},
		{AccountID: "account", Role: RoleBusiness, Status: StatusActive},
		{AccountID: "account", Role: RoleAdmin, Status: StatusActive},
		{AccountID: "account", Role: RoleMember, Status: StatusSuspended},
		{AccountID: "account", Role: RoleMember, Status: StatusPendingActivation},
	} {
		store := &googleAttemptStoreStub{}
		service := GoogleLink{Store: store, Continuations: continuations}
		if err := service.Link(context.Background(), actor, proof, now); !errors.Is(err, ErrGoogleAccessDenied) {
			t.Fatalf("actor %#v error = %v", actor, err)
		}
		if len(store.issued) != 0 {
			t.Fatal("ineligible actor reached storage")
		}
	}
}

func TestGoogleLinkRejectsInvalidContinuationBeforeTransaction(t *testing.T) {
	now := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	continuations := NewGoogleContinuations(testContinuationKey())
	actor := Authority{AccountID: "account", Role: RoleMember, Status: StatusActive}
	wrongPurpose, err := continuations.Issue(GoogleContactContinuationPurpose, "subject", "", nil, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	otherAccount, err := continuations.Issue(GoogleLinkContinuationPurpose, "subject", "other-account", nil, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	expired, err := continuations.Issue(GoogleLinkContinuationPurpose, "subject", "account", nil, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		proof string
		at    time.Time
	}{
		{"wrong purpose", wrongPurpose, now},
		{"different account", otherAccount, now},
		{"expired", expired, now.Add(time.Minute)},
		{"tampered", expired + "x", now},
		{"empty", "", now},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := GoogleLink{Store: &googleAttemptStoreStub{}, Continuations: continuations}
			if err := service.Link(context.Background(), actor, tc.proof, tc.at); !errors.Is(err, ErrGoogleLinkRejected) {
				t.Fatalf("link error = %v", err)
			}
		})
	}
}

func TestGoogleLinkRequiresConfiguration(t *testing.T) {
	now := time.Now()
	actor := Authority{AccountID: "account", Role: RoleMember, Status: StatusActive}
	if err := (GoogleLink{}).Link(context.Background(), actor, "proof", now); err == nil {
		t.Fatal("unconfigured linking accepted a request")
	}
}
