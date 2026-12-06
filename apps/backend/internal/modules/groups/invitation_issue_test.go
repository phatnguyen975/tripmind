package groups

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"testing"
	"testing/iotest"
	"time"
)

var issueInstant = time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)

func fixedClock(at time.Time) func() time.Time { return func() time.Time { return at } }

func organizerLocker() *lockerStub { return &lockerStub{change: &changeStub{organizer: true}} }

func intPtr(v int) *int { return &v }

func TestInvitationDigestIsTheSHA256OfTheTokenString(t *testing.T) {
	got := InvitationDigest("abc")
	want := sha256.Sum256([]byte("abc"))
	if got != want || got[0] != 0xba || got[31] != 0xad {
		t.Fatalf("digest = %x, want the SHA-256 of the token string", got)
	}
}

func TestIssueStoresOnlyTheDigestOfA43CharacterToken(t *testing.T) {
	random := bytes.Repeat([]byte{0xfb, 0x00, 0xff, 0x10}, 8)
	locker := organizerLocker()
	// The clock carries sub-second detail the stored instant must drop.
	issue := InvitationIssue{Store: locker, Now: fixedClock(issueInstant.Add(789 * time.Millisecond)), Random: bytes.NewReader(random)}

	got, err := issue.Issue(context.Background(), memberActor, viewedGroupID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := base64.RawURLEncoding.EncodeToString(random); got.Token != want || len(got.Token) != 43 {
		t.Fatalf("token = %q, want %q", got.Token, want)
	}
	if want := time.Date(2026, 12, 13, 2, 0, 0, 0, time.UTC); !got.ExpiresAt.Equal(want) {
		t.Fatalf("expiresAt = %v, want %v", got.ExpiresAt, want)
	}
	if len(locker.calls) != 1 || locker.calls[0] != [2]string{viewedGroupID, "member-id"} {
		t.Fatalf("lock calls = %v, want one lock for the requester", locker.calls)
	}
	stored := locker.change.invitations
	if len(stored) != 1 {
		t.Fatalf("stored %d invitations, want 1", len(stored))
	}
	if stored[0].TokenDigest != sha256.Sum256([]byte(got.Token)) || !stored[0].IssuedAt.Equal(issueInstant) || !stored[0].ExpiresAt.Equal(got.ExpiresAt) {
		t.Fatalf("stored = %+v, want the digest of %q issued at %v", stored[0], got.Token, issueInstant)
	}
}

func TestIssueTokensAreUniqueUrlSafeAnd43Characters(t *testing.T) {
	pattern := regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	seen := map[string]bool{}
	for range 50 {
		got, err := InvitationIssue{Store: organizerLocker(), Now: fixedClock(issueInstant)}.Issue(context.Background(), memberActor, viewedGroupID, nil)
		if err != nil || !pattern.MatchString(got.Token) || seen[got.Token] {
			t.Fatalf("token %q (err %v) is malformed or repeated", got.Token, err)
		}
		seen[got.Token] = true
	}
}

func TestIssueExpiryIsExactly24HoursPerDay(t *testing.T) {
	for days, want := range map[int]time.Time{
		1:  time.Date(2026, 12, 7, 2, 0, 0, 0, time.UTC),
		7:  time.Date(2026, 12, 13, 2, 0, 0, 0, time.UTC),
		30: time.Date(2027, 1, 5, 2, 0, 0, 0, time.UTC),
	} {
		got, err := InvitationIssue{Store: organizerLocker(), Now: fixedClock(issueInstant)}.Issue(context.Background(), memberActor, viewedGroupID, intPtr(days))
		if err != nil || !got.ExpiresAt.Equal(want) {
			t.Errorf("%d days: expiresAt = %v, err %v, want %v", days, got.ExpiresAt, err, want)
		}
	}
}

func TestIssueUsesTheUTCInstantOfAZonedClock(t *testing.T) {
	zone := time.FixedZone("ICT", 7*3600)
	got, err := InvitationIssue{Store: organizerLocker(), Now: fixedClock(issueInstant.In(zone))}.Issue(context.Background(), memberActor, viewedGroupID, nil)
	if err != nil || got.ExpiresAt.Location() != time.UTC || got.ExpiresAt.Hour() != 2 {
		t.Fatalf("expiresAt = %v (err %v), want 02:00 UTC", got.ExpiresAt, err)
	}
}

func TestIssueRejectsAnUnsupportedExpiryBeforeTouchingStorage(t *testing.T) {
	for _, days := range []int{0, 2, -7, 8, 31, 365} {
		locker := organizerLocker()
		_, err := InvitationIssue{Store: locker, Now: fixedClock(issueInstant)}.Issue(context.Background(), memberActor, viewedGroupID, intPtr(days))
		if !errors.Is(err, ErrInvalidExpiry) || len(locker.calls) != 0 {
			t.Errorf("%d days: error = %v, lock calls = %d; want ErrInvalidExpiry and none", days, err, len(locker.calls))
		}
	}
}

func TestIssueChecksAccessAndIdentifierBeforeTouchingStorage(t *testing.T) {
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
		locker := organizerLocker()
		_, err := InvitationIssue{Store: locker}.Issue(context.Background(), test.actor, test.groupID, nil)
		if !errors.Is(err, test.want) || len(locker.calls) != 0 {
			t.Errorf("%s: error = %v, lock calls = %d; want %v and none", test.name, err, len(locker.calls), test.want)
		}
	}
}

func TestIssueRefusesANonOrganizerAndStoresNothing(t *testing.T) {
	locker := &lockerStub{change: &changeStub{organizer: false}}
	_, err := InvitationIssue{Store: locker, Now: fixedClock(issueInstant)}.Issue(context.Background(), memberActor, viewedGroupID, nil)
	if !errors.Is(err, ErrOrganizerRequired) || len(locker.change.invitations) != 0 {
		t.Fatalf("error = %v, stored = %d; want ErrOrganizerRequired and nothing stored", err, len(locker.change.invitations))
	}
}

func TestIssueHidesAGroupTheRequesterDoesNotBelongTo(t *testing.T) {
	locker := &lockerStub{err: ErrGroupNotFound}
	if _, err := (InvitationIssue{Store: locker}).Issue(context.Background(), memberActor, viewedGroupID, nil); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("error = %v, want ErrGroupNotFound", err)
	}
}

func TestIssueFailsWithoutALinkWhenRandomnessOrStorageFails(t *testing.T) {
	locker := organizerLocker()
	if _, err := (InvitationIssue{Store: locker, Random: iotest.ErrReader(errors.New("entropy"))}).Issue(context.Background(), memberActor, viewedGroupID, nil); err == nil || len(locker.calls) != 0 {
		t.Fatalf("randomness failure: error = %v, lock calls = %d; want an error before locking", err, len(locker.calls))
	}
	if _, err := (InvitationIssue{Store: locker, Random: bytes.NewReader(make([]byte, 31))}).Issue(context.Background(), memberActor, viewedGroupID, nil); err == nil {
		t.Fatal("a short random read produced a token")
	}
	failure := errors.New("insert failed")
	failing := &lockerStub{change: &changeStub{organizer: true, setErr: failure}}
	if got, err := (InvitationIssue{Store: failing}).Issue(context.Background(), memberActor, viewedGroupID, nil); !errors.Is(err, failure) || got.Token != "" {
		t.Fatalf("storage failure: (%+v, %v), want the failure and no token", got, err)
	}
	if _, err := (InvitationIssue{}).Issue(context.Background(), memberActor, viewedGroupID, nil); err == nil {
		t.Fatal("an unconfigured store succeeded")
	}
}
