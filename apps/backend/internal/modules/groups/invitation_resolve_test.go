package groups

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"
)

type lookupStub struct {
	calls   []lookupCall
	groupID string
	err     error
}

type lookupCall struct {
	digest [sha256.Size]byte
	at     time.Time
}

func (s *lookupStub) UsableInvitationGroup(_ context.Context, digest [sha256.Size]byte, at time.Time) (string, error) {
	s.calls = append(s.calls, lookupCall{digest, at})
	return s.groupID, s.err
}

var validToken = strings.Repeat("a", 43)

func TestResolveLooksUpTheDigestOfTheTokenAtTheGivenInstant(t *testing.T) {
	store := &lookupStub{groupID: viewedGroupID}
	got, err := InvitationResolver{Store: store}.Resolve(context.Background(), validToken, issueInstant)
	if err != nil || got != viewedGroupID {
		t.Fatalf("Resolve = (%q, %v), want the group", got, err)
	}
	if len(store.calls) != 1 || store.calls[0].digest != InvitationDigest(validToken) || !store.calls[0].at.Equal(issueInstant) {
		t.Fatalf("lookups = %+v, want the issue digest at the given instant", store.calls)
	}
}

func TestResolveAnswersEveryUnusableCaseTheSameWay(t *testing.T) {
	store := &lookupStub{err: ErrInvitationUnusable}
	for name, token := range map[string]string{
		"unknown":         validToken,
		"empty":           "",
		"too short":       strings.Repeat("a", 15),
		"too long":        strings.Repeat("a", 129),
		"invalid chars":   strings.Repeat("a", 42) + "!",
		"padding":         strings.Repeat("a", 42) + "=",
		"space":           strings.Repeat("a", 42) + " ",
		"standard base64": strings.Repeat("a", 42) + "+",
		"newline":         validToken + "\n",
		"non-ASCII":       strings.Repeat("a", 42) + "é",
	} {
		got, err := InvitationResolver{Store: store}.Resolve(context.Background(), token, issueInstant)
		if got != "" || err != ErrInvitationUnusable {
			t.Errorf("%s: Resolve = (%q, %v), want the unusable result", name, got, err)
		}
	}
}

func TestResolveRefusesAMalformedTokenWithoutALookup(t *testing.T) {
	store := &lookupStub{groupID: viewedGroupID}
	for _, token := range []string{"", "short", strings.Repeat("a", 129), strings.Repeat("a", 42) + "!", validToken + "\x00"} {
		if got, err := (InvitationResolver{Store: store}).Resolve(context.Background(), token, issueInstant); got != "" || err != ErrInvitationUnusable {
			t.Errorf("%q: Resolve = (%q, %v), want the unusable result", token, got, err)
		}
	}
	if len(store.calls) != 0 {
		t.Fatalf("%d lookups for malformed tokens, want none", len(store.calls))
	}
}

func TestResolvePassesOtherFailuresThrough(t *testing.T) {
	failure := errors.New("database is down")
	if got, err := (InvitationResolver{Store: &lookupStub{err: failure}}).Resolve(context.Background(), validToken, issueInstant); !errors.Is(err, failure) || got != "" {
		t.Fatalf("Resolve = (%q, %v), want the failure", got, err)
	}
	if _, err := (InvitationResolver{}).Resolve(context.Background(), validToken, issueInstant); err == nil || errors.Is(err, ErrInvitationUnusable) {
		t.Fatalf("an unconfigured store gave %v, want a configuration error", err)
	}
}

func TestResolveAcceptsTheTokensIssuingProduces(t *testing.T) {
	issued, err := InvitationIssue{Store: organizerLocker(), Now: fixedClock(issueInstant)}.Issue(context.Background(), memberActor, viewedGroupID, nil)
	if err != nil {
		t.Fatal(err)
	}
	store := &lookupStub{groupID: viewedGroupID}
	if got, err := (InvitationResolver{Store: store}).Resolve(context.Background(), issued.Token, issueInstant); err != nil || got != viewedGroupID || len(store.calls) != 1 {
		t.Fatalf("Resolve = (%q, %v) with %d lookups, want a lookup that returns the group", got, err, len(store.calls))
	}
}
