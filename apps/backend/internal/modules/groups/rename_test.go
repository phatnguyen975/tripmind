package groups

import (
	"context"
	"errors"
	"testing"
)

type changeStub struct {
	organizer bool
	names     []string
	setErr    error
	group     Group
	readErr   error
}

func (c *changeStub) IsOrganizer() bool { return c.organizer }
func (c *changeStub) SetName(_ context.Context, name string) error {
	c.names = append(c.names, name)
	return c.setErr
}
func (c *changeStub) Group(context.Context) (Group, error) { return c.group, c.readErr }

type lockerStub struct {
	calls  [][2]string
	change *changeStub
	err    error // returned instead of running the change
}

func (l *lockerStub) WithGroupLock(ctx context.Context, groupID, accountID string, change func(context.Context, GroupChange) error) error {
	l.calls = append(l.calls, [2]string{groupID, accountID})
	if l.err != nil {
		return l.err
	}
	return change(ctx, l.change)
}

func TestRenameStoresTheTrimmedNameForTheOrganizer(t *testing.T) {
	want := Group{ID: viewedGroupID, Name: "Q", IsOrganizer: true}
	locker := &lockerStub{change: &changeStub{organizer: true, group: want}}

	got, err := GroupRename{Store: locker}.Rename(context.Background(), memberActor, viewedGroupID, "  Q \t\n")
	if err != nil || got.ID != want.ID || got.Name != "Q" {
		t.Fatalf("Rename = (%+v, %v), want the updated group", got, err)
	}
	if len(locker.calls) != 1 || locker.calls[0] != [2]string{viewedGroupID, "member-id"} {
		t.Fatalf("lock calls = %v, want one lock for the requester", locker.calls)
	}
	if len(locker.change.names) != 1 || locker.change.names[0] != "Q" {
		t.Fatalf("stored names = %v, want the trimmed name once", locker.change.names)
	}
}

func TestRenameAcceptsTheNameLengthBounds(t *testing.T) {
	for _, name := range []string{"Q", "  Q  ", repeat("a", 60), "  " + repeat("á", 60) + "  "} {
		locker := &lockerStub{change: &changeStub{organizer: true}}
		if _, err := (GroupRename{Store: locker}).Rename(context.Background(), memberActor, viewedGroupID, name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

func TestRenameRejectsInvalidNamesBeforeLocking(t *testing.T) {
	for name, input := range map[string]string{"empty": "", "blank": " \t\n ", "61 characters": repeat("a", 61), "NUL": "a\x00b"} {
		locker := &lockerStub{change: &changeStub{organizer: true}}
		_, err := GroupRename{Store: locker}.Rename(context.Background(), memberActor, viewedGroupID, input)
		if !errors.Is(err, ErrInvalidName) || len(locker.calls) != 0 {
			t.Errorf("%s: error = %v, lock calls = %d; want ErrInvalidName and no lock", name, err, len(locker.calls))
		}
	}
}

func TestRenameRefusesAMemberWhoIsNotTheOrganizer(t *testing.T) {
	locker := &lockerStub{change: &changeStub{organizer: false}}
	_, err := GroupRename{Store: locker}.Rename(context.Background(), memberActor, viewedGroupID, "New")
	if !errors.Is(err, ErrOrganizerRequired) || len(locker.change.names) != 0 {
		t.Fatalf("error = %v, stored names = %v; want ErrOrganizerRequired and no write", err, locker.change.names)
	}
}

func TestRenameNeverTellsANonMemberAnythingButNotFound(t *testing.T) {
	locker := &lockerStub{err: ErrGroupNotFound, change: &changeStub{organizer: true}}
	_, err := GroupRename{Store: locker}.Rename(context.Background(), memberActor, viewedGroupID, "New")
	if !errors.Is(err, ErrGroupNotFound) || errors.Is(err, ErrOrganizerRequired) {
		t.Fatalf("error = %v, want ErrGroupNotFound", err)
	}
}

func TestRenameDeniesAnIneligibleActorAndAMalformedIdentifierWithoutLocking(t *testing.T) {
	for _, test := range []struct {
		name  string
		actor Actor
		id    string
		want  error
	}{
		{"suspended", Actor{AccountID: "a", Role: "member", Status: "suspended"}, viewedGroupID, ErrAccessDenied},
		{"business", Actor{AccountID: "a", Role: "business", Status: "active"}, viewedGroupID, ErrAccessDenied},
		{"suspended with a bad name and id", Actor{AccountID: "a", Role: "member", Status: "suspended"}, "nope", ErrAccessDenied},
		{"malformed identifier", memberActor, "not-a-uuid", ErrGroupNotFound},
	} {
		locker := &lockerStub{change: &changeStub{organizer: true}}
		_, err := GroupRename{Store: locker}.Rename(context.Background(), test.actor, test.id, "New")
		if !errors.Is(err, test.want) || len(locker.calls) != 0 {
			t.Errorf("%s: error = %v, lock calls = %d; want %v and no lock", test.name, err, len(locker.calls), test.want)
		}
	}
}

func TestRenamePassesThroughFailures(t *testing.T) {
	failure := errors.New("write failed")
	for name, locker := range map[string]*lockerStub{
		"lock failure":  {err: failure},
		"write failure": {change: &changeStub{organizer: true, setErr: failure}},
		"read failure":  {change: &changeStub{organizer: true, readErr: failure}},
	} {
		if _, err := (GroupRename{Store: locker}).Rename(context.Background(), memberActor, viewedGroupID, "New"); !errors.Is(err, failure) {
			t.Errorf("%s: error = %v, want the failure", name, err)
		}
	}
	if _, err := (GroupRename{}).Rename(context.Background(), memberActor, viewedGroupID, "New"); err == nil {
		t.Fatal("a missing store must fail")
	}
}
