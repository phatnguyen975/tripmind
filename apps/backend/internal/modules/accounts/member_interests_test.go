package accounts

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMemberInterestsReadsAndReplacesForEligibleMember(t *testing.T) {
	store := &memberInterestsStoreStub{tags: []string{"architecture"}}
	service := MemberInterests{Store: store}
	actor := Authority{AccountID: "member-id", Role: RoleMember, Status: StatusActive}

	got, err := service.Get(context.Background(), actor)
	if err != nil || !reflect.DeepEqual(got, []string{"architecture"}) {
		t.Fatalf("Get() = %#v, %v", got, err)
	}
	want := []string{"street food", "architecture"}
	got, err = service.Replace(context.Background(), actor, want)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Replace() = %#v, %v", got, err)
	}
	if store.accountID != actor.AccountID {
		t.Fatalf("store account ID = %q, want authenticated ID %q", store.accountID, actor.AccountID)
	}
}

func TestMemberInterestsRejectsInvalidListsBeforePersistence(t *testing.T) {
	longTag := strings.Repeat("界", MaxInterestTagLength+1)
	tooMany := make([]string, 21)
	for i := range tooMany {
		tooMany[i] = "tag-" + string(rune('a'+i))
	}
	for _, test := range []struct {
		name string
		tags []string
	}{
		{name: "duplicate", tags: []string{"architecture", "architecture"}},
		{name: "blank", tags: []string{"  \t"}},
		{name: "overlong Unicode code-point length", tags: []string{longTag}},
		{name: "too many", tags: tooMany},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &memberInterestsStoreStub{}
			service := MemberInterests{Store: store}
			_, err := service.Replace(context.Background(), Authority{
				AccountID: "member-id", Role: RoleMember, Status: StatusActive,
			}, test.tags)
			if !errors.Is(err, ErrInvalidInterests) || store.replaceCalls != 0 {
				t.Fatalf("Replace() error=%v writes=%d, want invalid error and no write", err, store.replaceCalls)
			}
		})
	}
}

func TestMemberInterestsAcceptsContractBoundaries(t *testing.T) {
	tags := make([]string, MaxInterestTags)
	for i := range tags {
		tags[i] = string(rune('a' + i))
	}
	tags[0] = strings.Repeat("界", MaxInterestTagLength)
	store := &memberInterestsStoreStub{}
	service := MemberInterests{Store: store}
	got, err := service.Replace(context.Background(), Authority{
		AccountID: "member-id", Role: RoleMember, Status: StatusActive,
	}, tags)
	if err != nil || len(got) != MaxInterestTags || utf8.RuneCountInString(got[0]) != MaxInterestTagLength {
		t.Fatalf("Replace() len=%d first length=%d error=%v", len(got), utf8.RuneCountInString(got[0]), err)
	}
}

func TestMemberInterestsRejectsIneligibleActors(t *testing.T) {
	for _, actor := range []Authority{
		{AccountID: "business-id", Role: RoleBusiness, Status: StatusActive},
		{AccountID: "pending-id", Role: RoleMember, Status: StatusPendingActivation},
		{AccountID: "suspended-id", Role: RoleMember, Status: StatusSuspended},
	} {
		store := &memberInterestsStoreStub{}
		service := MemberInterests{Store: store}
		if _, err := service.Get(context.Background(), actor); !errors.Is(err, ErrAccessDenied) || store.readCalls != 0 {
			t.Fatalf("Get(%#v) error=%v reads=%d, want access denied without storage", actor, err, store.readCalls)
		}
		if _, err := service.Replace(context.Background(), actor, []string{"architecture"}); !errors.Is(err, ErrAccessDenied) || store.replaceCalls != 0 {
			t.Fatalf("Replace(%#v) error=%v writes=%d, want access denied without storage", actor, err, store.replaceCalls)
		}
	}
}

type memberInterestsStoreStub struct {
	tags         []string
	accountID    string
	readCalls    int
	replaceCalls int
}

func (s *memberInterestsStoreStub) FindMemberInterests(_ context.Context, accountID string) ([]string, error) {
	s.readCalls++
	s.accountID = accountID
	return s.tags, nil
}

func (s *memberInterestsStoreStub) ReplaceMemberInterests(_ context.Context, accountID string, tags []string) ([]string, error) {
	s.replaceCalls++
	s.accountID = accountID
	s.tags = append([]string(nil), tags...)
	return s.tags, nil
}
