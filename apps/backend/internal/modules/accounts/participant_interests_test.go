package accounts

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

type participantInterestsStub struct {
	tags     map[string][]string
	err      error
	requests [][]string
}

func (s *participantInterestsStub) ListMemberInterestsByAccounts(_ context.Context, ids []string) (map[string][]string, error) {
	s.requests = append(s.requests, slices.Clone(ids))
	return s.tags, s.err
}

// FEAT-006-T03.3-AC-01: one store read serves the batch, and an account that
// is not an active member stays absent.
func TestParticipantInterestsReadsTheBatchOnce(t *testing.T) {
	store := &participantInterestsStub{tags: map[string][]string{"a1": {"coffee"}, "a2": nil}}
	got, err := ParticipantInterests{Store: store}.Read(context.Background(), []string{"a1", "a2", "a3"})
	want := map[string][]string{"a1": {"coffee"}, "a2": {}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("interests = %#v, error %v", got, err)
	}
	if !reflect.DeepEqual(store.requests, [][]string{{"a1", "a2", "a3"}}) {
		t.Errorf("store reads = %v", store.requests)
	}
}

// FEAT-006-T03.3-AC-01
func TestParticipantInterestsAsksNothingForNobody(t *testing.T) {
	store := &participantInterestsStub{}
	got, err := ParticipantInterests{Store: store}.Read(context.Background(), nil)
	if err != nil || got == nil || len(got) != 0 || len(store.requests) != 0 {
		t.Fatalf("interests = %#v, error %v, reads %v", got, err, store.requests)
	}
}

func TestParticipantInterestsReportsAFailedRead(t *testing.T) {
	boom := errors.New("boom")
	got, err := ParticipantInterests{Store: &participantInterestsStub{err: boom}}.Read(context.Background(), []string{"a1"})
	if got != nil || !errors.Is(err, boom) {
		t.Errorf("interests = %v, error %v", got, err)
	}
	if _, err := (ParticipantInterests{}).Read(context.Background(), []string{"a1"}); err == nil {
		t.Error("a read without a store succeeded")
	}
}
