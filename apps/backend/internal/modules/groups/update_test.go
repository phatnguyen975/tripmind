package groups

import (
	"context"
	"errors"
	"testing"
	"time"
)

type changeStub struct {
	organizer bool
	names     []string
	budgets   []int64
	caps      []*int64
	setErr    error
	group     Group
	readErr   error

	invitations []NewInvitation
	revokedAt   []time.Time
	liveAt      []time.Time
	expiry      time.Time
	live        bool
}

func (c *changeStub) IsOrganizer() bool { return c.organizer }
func (c *changeStub) SetName(_ context.Context, name string) error {
	c.names = append(c.names, name)
	return c.setErr
}
func (c *changeStub) SetBudget(_ context.Context, vnd int64) error {
	c.budgets = append(c.budgets, vnd)
	return c.setErr
}
func (c *changeStub) SetMyCap(_ context.Context, vnd *int64) error {
	c.caps = append(c.caps, vnd)
	return c.setErr
}
func (c *changeStub) IssueInvitation(_ context.Context, invitation NewInvitation) error {
	c.invitations = append(c.invitations, invitation)
	return c.setErr
}
func (c *changeStub) RevokeInvitation(_ context.Context, at time.Time) error {
	c.revokedAt = append(c.revokedAt, at)
	return c.setErr
}
func (c *changeStub) InvitationExpiry(_ context.Context, at time.Time) (time.Time, bool, error) {
	c.liveAt = append(c.liveAt, at)
	return c.expiry, c.live, c.setErr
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

	got, err := GroupUpdate{Store: locker}.Update(context.Background(), memberActor, viewedGroupID, rename("  Q \t\n"))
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
		if _, err := (GroupUpdate{Store: locker}).Update(context.Background(), memberActor, viewedGroupID, rename(name)); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func rename(name string) GroupUpdates { return GroupUpdates{Name: &name} }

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
		_, err := GroupUpdate{Store: locker}.Update(context.Background(), memberActor, viewedGroupID, rename(input))
		if !errors.Is(err, ErrInvalidName) || len(locker.calls) != 0 {
			t.Errorf("%s: error = %v, lock calls = %d; want ErrInvalidName and no lock", name, err, len(locker.calls))
		}
	}
}

func TestRenameRefusesAMemberWhoIsNotTheOrganizer(t *testing.T) {
	locker := &lockerStub{change: &changeStub{organizer: false}}
	_, err := GroupUpdate{Store: locker}.Update(context.Background(), memberActor, viewedGroupID, rename("New"))
	if !errors.Is(err, ErrOrganizerRequired) || len(locker.change.names) != 0 {
		t.Fatalf("error = %v, stored names = %v; want ErrOrganizerRequired and no write", err, locker.change.names)
	}
}

func TestRenameNeverTellsANonMemberAnythingButNotFound(t *testing.T) {
	locker := &lockerStub{err: ErrGroupNotFound, change: &changeStub{organizer: true}}
	_, err := GroupUpdate{Store: locker}.Update(context.Background(), memberActor, viewedGroupID, rename("New"))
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
		_, err := GroupUpdate{Store: locker}.Update(context.Background(), test.actor, test.id, rename("New"))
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
		if _, err := (GroupUpdate{Store: locker}).Update(context.Background(), memberActor, viewedGroupID, rename("New")); !errors.Is(err, failure) {
			t.Errorf("%s: error = %v, want the failure", name, err)
		}
	}
	if _, err := (GroupUpdate{}).Update(context.Background(), memberActor, viewedGroupID, rename("New")); err == nil {
		t.Fatal("a missing store must fail")
	}
}

func budget(vnd int64) GroupUpdates { return GroupUpdates{BudgetVnd: &vnd} }

func TestUpdateStoresTheBudgetForTheOrganizer(t *testing.T) {
	want := Group{ID: viewedGroupID, IsOrganizer: true}
	locker := &lockerStub{change: &changeStub{organizer: true, group: want}}

	got, err := GroupUpdate{Store: locker}.Update(context.Background(), memberActor, viewedGroupID, budget(4_000_000))
	if err != nil || got.ID != want.ID {
		t.Fatalf("Update = (%+v, %v), want the updated group", got, err)
	}
	if len(locker.change.budgets) != 1 || locker.change.budgets[0] != 4_000_000 || len(locker.change.names) != 0 {
		t.Fatalf("stored budgets = %v, names = %v; want the budget once and no name write", locker.change.budgets, locker.change.names)
	}
}

func TestUpdateAppliesNameAndBudgetUnderOneLock(t *testing.T) {
	name, vnd := "  Q ", int64(3_500_000)
	locker := &lockerStub{change: &changeStub{organizer: true}}
	_, err := GroupUpdate{Store: locker}.Update(context.Background(), memberActor, viewedGroupID, GroupUpdates{Name: &name, BudgetVnd: &vnd})
	if err != nil || len(locker.calls) != 1 || len(locker.change.names) != 1 || locker.change.names[0] != "Q" ||
		len(locker.change.budgets) != 1 || locker.change.budgets[0] != vnd {
		t.Fatalf("error = %v, lock calls = %d, names = %v, budgets = %v", err, len(locker.calls), locker.change.names, locker.change.budgets)
	}
}

func TestUpdateAcceptsTheBudgetBounds(t *testing.T) {
	for _, vnd := range []int64{BudgetMinVnd, BudgetMaxVnd} {
		locker := &lockerStub{change: &changeStub{organizer: true}}
		if _, err := (GroupUpdate{Store: locker}).Update(context.Background(), memberActor, viewedGroupID, budget(vnd)); err != nil || len(locker.change.budgets) != 1 {
			t.Errorf("%d: error = %v, budgets = %v", vnd, err, locker.change.budgets)
		}
	}
}

func TestUpdateRejectsInvalidFieldsBeforeLockingOrWriting(t *testing.T) {
	valid := "New"
	for name, test := range map[string]struct {
		updates GroupUpdates
		want    error
	}{
		"budget below the minimum":   {budget(BudgetMinVnd - 1), ErrInvalidBudget},
		"zero budget":                {budget(0), ErrInvalidBudget},
		"negative budget":            {budget(-5_000), ErrInvalidBudget},
		"budget above the maximum":   {budget(BudgetMaxVnd + 1), ErrInvalidBudget},
		"valid name, invalid budget": {GroupUpdates{Name: &valid, BudgetVnd: ptr(int64(999))}, ErrInvalidBudget},
		"invalid name, valid budget": {GroupUpdates{Name: ptr(" "), BudgetVnd: ptr(int64(4_000_000))}, ErrInvalidName},
	} {
		locker := &lockerStub{change: &changeStub{organizer: true}}
		_, err := GroupUpdate{Store: locker}.Update(context.Background(), memberActor, viewedGroupID, test.updates)
		if !errors.Is(err, test.want) || len(locker.calls) != 0 || len(locker.change.budgets) != 0 || len(locker.change.names) != 0 {
			t.Errorf("%s: error = %v, lock calls = %d; want %v, no lock and no write", name, err, len(locker.calls), test.want)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestUpdateRefusesABudgetFromAMemberWhoIsNotTheOrganizer(t *testing.T) {
	name := "New"
	locker := &lockerStub{change: &changeStub{organizer: false}}
	_, err := GroupUpdate{Store: locker}.Update(context.Background(), memberActor, viewedGroupID, GroupUpdates{Name: &name, BudgetVnd: ptr(int64(5_000_000))})
	if !errors.Is(err, ErrOrganizerRequired) || len(locker.change.budgets) != 0 || len(locker.change.names) != 0 {
		t.Fatalf("error = %v, budgets = %v, names = %v; want ErrOrganizerRequired and no write", err, locker.change.budgets, locker.change.names)
	}
}

func TestUpdateStopsWhenAWriteFails(t *testing.T) {
	failure := errors.New("write failed")
	locker := &lockerStub{change: &changeStub{organizer: true, setErr: failure}}
	if _, err := (GroupUpdate{Store: locker}).Update(context.Background(), memberActor, viewedGroupID, budget(4_000_000)); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want the failure", err)
	}
}
