package groups

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"
)

type previewStoreStub struct {
	lookupStub
	previews []string
	preview  InvitationGroupPreview
	readErr  error
}

func (s *previewStoreStub) GroupPreview(_ context.Context, groupID string) (InvitationGroupPreview, error) {
	s.previews = append(s.previews, groupID)
	return s.preview, s.readErr
}

func newPreviewStub() *previewStoreStub {
	return &previewStoreStub{
		lookupStub: lookupStub{groupID: viewedGroupID},
		preview:    InvitationGroupPreview{GroupName: "Saigon Weekend", MemberCount: 3},
	}
}

// TestPreviewResolvesTheTokenAtTheClockInstant covers T04.1-AC-01.
func TestPreviewResolvesTheTokenAtTheClockInstant(t *testing.T) {
	store := newPreviewStub()
	preview := InvitationPreview{Store: store, Now: fixedClock(issueInstant.Add(789 * time.Millisecond))}

	got, err := preview.Preview(context.Background(), memberActor, validToken)
	if err != nil || got != (InvitationGroupPreview{GroupName: "Saigon Weekend", MemberCount: 3}) {
		t.Fatalf("Preview = (%+v, %v), want the group name and member count", got, err)
	}
	if len(store.calls) != 1 || store.calls[0].digest != sha256.Sum256([]byte(validToken)) || !store.calls[0].at.Equal(issueInstant) {
		t.Fatalf("lookups = %+v, want the token's digest at the clock's whole-second instant", store.calls)
	}
	if len(store.previews) != 1 || store.previews[0] != viewedGroupID {
		t.Fatalf("previews read = %v, want the resolved group only", store.previews)
	}
}

// TestPreviewReadsNothingForAnUnusableLink covers T04.1-AC-02 and AC-03.
func TestPreviewReadsNothingForAnUnusableLink(t *testing.T) {
	store := newPreviewStub()
	store.err = ErrInvitationUnusable
	got, err := InvitationPreview{Store: store, Now: fixedClock(issueInstant)}.Preview(context.Background(), memberActor, validToken)
	if !errors.Is(err, ErrInvitationUnusable) || got != (InvitationGroupPreview{}) {
		t.Fatalf("Preview = (%+v, %v), want the unusable error and no group details", got, err)
	}
	if len(store.previews) != 0 {
		t.Fatalf("group details were read for an unusable link: %v", store.previews)
	}
}

// TestPreviewDeniesIneligibleActorsBeforeAnyLookup covers T04.1-AC-04.
func TestPreviewDeniesIneligibleActorsBeforeAnyLookup(t *testing.T) {
	for name, actor := range map[string]Actor{
		"pending":       {AccountID: "a", Role: "member", Status: "pending_activation"},
		"suspended":     {AccountID: "a", Role: "member", Status: "suspended"},
		"business":      {AccountID: "a", Role: "business", Status: "active"},
		"administrator": {AccountID: "a", Role: "admin", Status: "active"},
		"no account":    {Role: "member", Status: "active"},
	} {
		store := newPreviewStub()
		_, err := InvitationPreview{Store: store}.Preview(context.Background(), actor, validToken)
		if !errors.Is(err, ErrAccessDenied) || len(store.calls) != 0 || len(store.previews) != 0 {
			t.Errorf("%s: err = %v, lookups = %d, previews = %d; want denied before any lookup", name, err, len(store.calls), len(store.previews))
		}
	}
}

func TestPreviewWithoutAStoreFails(t *testing.T) {
	if _, err := (InvitationPreview{}).Preview(context.Background(), memberActor, validToken); err == nil || errors.Is(err, ErrInvitationUnusable) {
		t.Fatalf("err = %v, want a configuration error", err)
	}
}

func TestPreviewPassesOnAReadFailure(t *testing.T) {
	store := newPreviewStub()
	store.readErr = errors.New("database is down")
	if _, err := (InvitationPreview{Store: store}).Preview(context.Background(), memberActor, validToken); err == nil || errors.Is(err, ErrInvitationUnusable) {
		t.Fatalf("err = %v, want the read failure", err)
	}
}

func TestValidInvitationTokenIsThePublishedShape(t *testing.T) {
	for token, want := range map[string]bool{
		validToken:                true,
		"abcdefghijklmnop":        true,
		"abcdefghijklmno":         false,
		"A-_" + validToken[3:]:    true,
		validToken[:42] + "=":     false,
		"":                        false,
		validToken[:42] + "é":     false,
		string(make([]byte, 129)): false,
	} {
		if got := ValidInvitationToken(token); got != want {
			t.Errorf("ValidInvitationToken(%q) = %v, want %v", token, got, want)
		}
	}
}
