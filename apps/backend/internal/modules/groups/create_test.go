package groups

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type createStoreStub struct {
	calls   []NewGroup
	created Group
	err     error
}

func (s *createStoreStub) CreateGroup(_ context.Context, group NewGroup) (Group, error) {
	s.calls = append(s.calls, group)
	return s.created, s.err
}

var memberActor = Actor{AccountID: "member-id", Role: "member", Status: "active"}

func TestEligibleRequiresAnActiveMember(t *testing.T) {
	for _, test := range []struct {
		name  string
		actor Actor
		want  bool
	}{
		{"active member", memberActor, true},
		{"pending member", Actor{AccountID: "a", Role: "member", Status: "pending_activation"}, false},
		{"suspended member", Actor{AccountID: "a", Role: "member", Status: "suspended"}, false},
		{"active business", Actor{AccountID: "a", Role: "business", Status: "active"}, false},
		{"active administrator", Actor{AccountID: "a", Role: "admin", Status: "active"}, false},
		{"no account", Actor{Role: "member", Status: "active"}, false},
	} {
		if got := Eligible(test.actor); got != test.want {
			t.Errorf("%s: Eligible = %t, want %t", test.name, got, test.want)
		}
	}
}

func TestCreateStoresTrimmedNameForTheOrganizer(t *testing.T) {
	now := time.Date(2026, 12, 6, 9, 30, 15, 123456789, time.UTC)
	want := Group{ID: "group-id", Name: "Saigon Weekend", IsOrganizer: true}
	store := &createStoreStub{created: want}
	creation := GroupCreation{Store: store, Now: func() time.Time { return now }}

	got, err := creation.Create(context.Background(), memberActor, "  Saigon Weekend \t\n")
	if err != nil || got.ID != "group-id" || got.Name != "Saigon Weekend" {
		t.Fatalf("Create = (%+v, %v), want the stored group", got, err)
	}
	if len(store.calls) != 1 {
		t.Fatalf("store calls = %d, want 1", len(store.calls))
	}
	call := store.calls[0]
	if call.Name != "Saigon Weekend" || call.OrganizerID != "member-id" {
		t.Fatalf("stored group = %+v, want the trimmed name with the requester as organizer", call)
	}
	if !call.CreatedAt.Equal(now.Truncate(time.Microsecond)) {
		t.Fatalf("created at = %v, want %v truncated to microseconds", call.CreatedAt, now.Truncate(time.Microsecond))
	}
}

func TestCreateAcceptsNameBounds(t *testing.T) {
	for _, name := range []string{"Q", " Q ", strings.Repeat("a", 60), " " + strings.Repeat("界", 60) + " "} {
		store := &createStoreStub{}
		creation := GroupCreation{Store: store, Now: time.Now}
		if _, err := creation.Create(context.Background(), memberActor, name); err != nil {
			t.Errorf("name %q rejected: %v", name, err)
		}
		if len(store.calls) != 1 {
			t.Errorf("name %q: store calls = %d, want 1", name, len(store.calls))
		}
	}
}

func TestCreateRejectsInvalidNamesWithoutWriting(t *testing.T) {
	for name, input := range map[string]string{
		"empty":           "",
		"blank":           "   \t ",
		"61 characters":   strings.Repeat("a", 61),
		"61 wide letters": strings.Repeat("界", 61),
		"NUL character":   "bad\x00name",
	} {
		store := &createStoreStub{}
		creation := GroupCreation{Store: store, Now: time.Now}
		_, err := creation.Create(context.Background(), memberActor, input)
		if !errors.Is(err, ErrInvalidName) {
			t.Errorf("%s: error = %v, want ErrInvalidName", name, err)
		}
		if len(store.calls) != 0 {
			t.Errorf("%s: store was called for an invalid name", name)
		}
	}
}

func TestCreateDeniesIneligibleActorsWithoutWriting(t *testing.T) {
	for name, actor := range map[string]Actor{
		"pending":   {AccountID: "a", Role: "member", Status: "pending_activation"},
		"suspended": {AccountID: "a", Role: "member", Status: "suspended"},
		"business":  {AccountID: "a", Role: "business", Status: "active"},
		"admin":     {AccountID: "a", Role: "admin", Status: "active"},
	} {
		store := &createStoreStub{}
		creation := GroupCreation{Store: store, Now: time.Now}
		_, err := creation.Create(context.Background(), actor, "Trip")
		if !errors.Is(err, ErrAccessDenied) {
			t.Errorf("%s: error = %v, want ErrAccessDenied", name, err)
		}
		if len(store.calls) != 0 {
			t.Errorf("%s: store was called for an ineligible account", name)
		}
	}
}

func TestCreatePropagatesStoreFailures(t *testing.T) {
	for _, failure := range []error{ErrAccessDenied, errors.New("database unavailable")} {
		creation := GroupCreation{Store: &createStoreStub{err: failure}, Now: time.Now}
		if _, err := creation.Create(context.Background(), memberActor, "Trip"); !errors.Is(err, failure) {
			t.Errorf("error = %v, want %v", err, failure)
		}
	}
}
