package publishing

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// withdrawStoreStub records calls and returns what the test sets. The two reads
// come one at a time from their sequences, so a test can show a moment that
// changes between the check and the write.
type withdrawStoreStub struct {
	withdrawn []withdrawnResult
	reads     []readResult
	applied   bool
	writeErr  error

	withdrawnCalls []string
	readCalls      []string
	writes         []string
}

type withdrawnResult struct {
	withdrawn bool
	err       error
}

func (s *withdrawStoreStub) HasWithdrawnMoment(_ context.Context, postID, memberID string) (bool, error) {
	s.withdrawnCalls = append(s.withdrawnCalls, postID+"/"+memberID)
	if len(s.withdrawn) == 0 {
		return false, nil
	}
	next := s.withdrawn[0]
	if len(s.withdrawn) > 1 {
		s.withdrawn = s.withdrawn[1:]
	}
	return next.withdrawn, next.err
}

func (s *withdrawStoreStub) FindVisiblePost(_ context.Context, postID, viewerID string) (Post, bool, error) {
	s.readCalls = append(s.readCalls, postID+"/"+viewerID)
	if len(s.reads) == 0 {
		return Post{}, false, nil
	}
	next := s.reads[0]
	if len(s.reads) > 1 {
		s.reads = s.reads[1:]
	}
	return next.post, next.found, next.err
}

func (s *withdrawStoreStub) WithdrawMoment(_ context.Context, postID, memberID string) (bool, error) {
	s.writes = append(s.writes, postID+"/"+memberID)
	return s.applied, s.writeErr
}

func (s *withdrawStoreStub) used() int {
	return len(s.withdrawnCalls) + len(s.readCalls) + len(s.writes)
}

var minhActor = Actor{AccountID: minh, Role: "member", Status: "active"}

func withdrawer(store *withdrawStoreStub) MomentWithdrawer { return MomentWithdrawer{Store: store} }

func TestWithdrawWithdrawsTheAuthorsMoment(t *testing.T) {
	store := &withdrawStoreStub{reads: []readResult{{ownMoment(1), true, nil}}, applied: true}
	if err := withdrawer(store).Withdraw(context.Background(), lanActor, postID); err != nil {
		t.Fatal(err)
	}
	if want := []string{postID + "/" + lan}; !reflect.DeepEqual(store.writes, want) {
		t.Fatalf("writes = %v, want the moment withdrawn for its author: %v", store.writes, want)
	}
	if want := []string{postID + "/" + lan}; !reflect.DeepEqual(store.readCalls, want) {
		t.Fatalf("reads = %v, want the moment read as the author: %v", store.readCalls, want)
	}
	if want := []string{postID + "/" + lan}; !reflect.DeepEqual(store.withdrawnCalls, want) {
		t.Fatalf("withdrawn checks = %v, want one scoped to the author: %v", store.withdrawnCalls, want)
	}
}

func TestWithdrawRefusesAccountsThatAreNotActiveMembersBeforeAnythingElse(t *testing.T) {
	for name, actor := range map[string]Actor{
		"pending":    {AccountID: lan, Role: "member", Status: "pending_activation"},
		"suspended":  {AccountID: lan, Role: "member", Status: "suspended"},
		"business":   {AccountID: lan, Role: "business", Status: "active"},
		"admin":      {AccountID: lan, Role: "admin", Status: "active"},
		"no account": {Role: "member", Status: "active"},
	} {
		t.Run(name, func(t *testing.T) {
			store := &withdrawStoreStub{}
			// A malformed identifier must not be reported first.
			err := withdrawer(store).Withdraw(context.Background(), actor, "nope")
			if !errors.Is(err, ErrAccessDenied) {
				t.Fatalf("error = %v, want ErrAccessDenied", err)
			}
			if store.used() != 0 {
				t.Fatal("the store was used for an ineligible account")
			}
		})
	}
}

func TestWithdrawCannotNameAPostThatIsNotAUUID(t *testing.T) {
	for _, id := range []string{"", "not-a-uuid", "5b7d9f1a3c5e4a7b9d1f2e4a6c8e0a24", postID + "0", "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a2g"} {
		store := &withdrawStoreStub{}
		err := withdrawer(store).Withdraw(context.Background(), lanActor, id)
		if !errors.Is(err, ErrPostNotFound) {
			t.Errorf("id %q: error = %v, want ErrPostNotFound", id, err)
		}
		if store.used() != 0 {
			t.Errorf("id %q: the store was used", id)
		}
	}
}

// A moment the requester already withdrew answers 204 again, before the moment
// is looked up as a visible one, and nothing is written.
func TestWithdrawOfAMomentTheRequesterAlreadyWithdrewSucceedsWithoutAWrite(t *testing.T) {
	store := &withdrawStoreStub{withdrawn: []withdrawnResult{{withdrawn: true}}, reads: []readResult{{found: false}}}
	if err := withdrawer(store).Withdraw(context.Background(), lanActor, postID); err != nil {
		t.Fatalf("error = %v, want success", err)
	}
	if len(store.writes) != 0 || len(store.readCalls) != 0 {
		t.Fatalf("writes = %v, reads = %v; want neither for a moment already withdrawn", store.writes, store.readCalls)
	}
}

// Another member's withdrawn moment is not theirs to repeat: the withdrawn
// check is scoped to the requester, so it falls through to the visibility check.
func TestWithdrawOfAMomentAnotherMemberWithdrewIsNotFound(t *testing.T) {
	store := &withdrawStoreStub{reads: []readResult{{found: false}}}
	err := withdrawer(store).Withdraw(context.Background(), minhActor, postID)
	if !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("error = %v, want ErrPostNotFound", err)
	}
	// One check before the visibility read and one after it, which settles a
	// withdrawal that committed in between. Both are scoped to the requester.
	scoped := postID + "/" + minh
	if want := []string{scoped, scoped}; !reflect.DeepEqual(store.withdrawnCalls, want) {
		t.Fatalf("withdrawn checks = %v, want both scoped to the requester: %v", store.withdrawnCalls, want)
	}
	if len(store.writes) != 0 {
		t.Fatal("a moment that is not visible reached the write")
	}
}

func TestWithdrawIsNotFoundForAnUnknownHiddenOrNonMomentPost(t *testing.T) {
	promotion := ownMoment(1)
	promotion.Kind = "promotion"
	for name, read := range map[string]readResult{
		"unknown or hidden": {found: false},
		"promotion":         {post: promotion, found: true},
	} {
		t.Run(name, func(t *testing.T) {
			store := &withdrawStoreStub{reads: []readResult{read}}
			err := withdrawer(store).Withdraw(context.Background(), lanActor, postID)
			if !errors.Is(err, ErrPostNotFound) {
				t.Fatalf("error = %v, want ErrPostNotFound", err)
			}
			if len(store.writes) != 0 {
				t.Fatal("a post that is not a visible moment reached the write")
			}
		})
	}
}

func TestWithdrawRefusesAMomentAnotherMemberWrote(t *testing.T) {
	theirs := ownMoment(2)
	theirs.Viewer = &Viewer{}
	store := &withdrawStoreStub{reads: []readResult{{theirs, true, nil}}}
	err := withdrawer(store).Withdraw(context.Background(), minhActor, postID)
	if !errors.Is(err, ErrNotAuthor) {
		t.Fatalf("error = %v, want ErrNotAuthor", err)
	}
	if len(store.writes) != 0 {
		t.Fatal("another member's withdrawal reached the write")
	}
}

// A withdrawal that no longer matches at the write is answered from a fresh
// check, which sees what a concurrent request did.
func TestWithdrawThatLosesTheRaceIsAnsweredFromAFreshCheck(t *testing.T) {
	t.Run("withdrawn meanwhile by the same author", func(t *testing.T) {
		store := &withdrawStoreStub{
			withdrawn: []withdrawnResult{{withdrawn: false}, {withdrawn: true}},
			reads:     []readResult{{ownMoment(1), true, nil}},
			applied:   false,
		}
		if err := withdrawer(store).Withdraw(context.Background(), lanActor, postID); err != nil {
			t.Fatalf("error = %v, want success: the concurrent withdrawal is this one's replay", err)
		}
		if len(store.writes) != 1 || len(store.withdrawnCalls) != 2 {
			t.Fatalf("writes = %d, withdrawn checks = %d; want one write and the check run twice", len(store.writes), len(store.withdrawnCalls))
		}
	})
	t.Run("no longer visible", func(t *testing.T) {
		store := &withdrawStoreStub{reads: []readResult{{ownMoment(1), true, nil}, {found: false}}, applied: false}
		err := withdrawer(store).Withdraw(context.Background(), lanActor, postID)
		if !errors.Is(err, ErrPostNotFound) {
			t.Fatalf("error = %v, want ErrPostNotFound", err)
		}
	})
	t.Run("not applied although the moment still matches", func(t *testing.T) {
		store := &withdrawStoreStub{reads: []readResult{{ownMoment(1), true, nil}}, applied: false}
		err := withdrawer(store).Withdraw(context.Background(), lanActor, postID)
		if !errors.Is(err, errWithdrawNotApplied) {
			t.Fatalf("error = %v, want errWithdrawNotApplied", err)
		}
	})
}

// The check reads the withdrawn state and the visible moment in two statements.
// A concurrent withdrawal by the same author can commit between them: the first
// read says not withdrawn, the second finds the moment gone. That is the
// author's own replay, not a missing moment.
func TestWithdrawCommittedBetweenTheCheckReadsIsTheAuthorsReplay(t *testing.T) {
	store := &withdrawStoreStub{
		withdrawn: []withdrawnResult{{withdrawn: false}, {withdrawn: true}},
		reads:     []readResult{{found: false}},
	}
	if err := withdrawer(store).Withdraw(context.Background(), lanActor, postID); err != nil {
		t.Fatalf("error = %v, want success: the moment vanished because the author's own request withdrew it", err)
	}
	if len(store.writes) != 0 {
		t.Fatalf("writes = %d, want none: the moment is already withdrawn", len(store.writes))
	}
}

func TestWithdrawPassesStoreFailuresThrough(t *testing.T) {
	boom := errors.New("connection reset")
	t.Run("withdrawn check", func(t *testing.T) {
		store := &withdrawStoreStub{withdrawn: []withdrawnResult{{err: boom}}}
		if err := withdrawer(store).Withdraw(context.Background(), lanActor, postID); !errors.Is(err, boom) {
			t.Fatalf("error = %v, want the check failure", err)
		}
	})
	t.Run("read", func(t *testing.T) {
		store := &withdrawStoreStub{reads: []readResult{{err: boom}}}
		if err := withdrawer(store).Withdraw(context.Background(), lanActor, postID); !errors.Is(err, boom) {
			t.Fatalf("error = %v, want the read failure", err)
		}
	})
	t.Run("write", func(t *testing.T) {
		store := &withdrawStoreStub{reads: []readResult{{ownMoment(1), true, nil}}, writeErr: boom}
		if err := withdrawer(store).Withdraw(context.Background(), lanActor, postID); !errors.Is(err, boom) {
			t.Fatalf("error = %v, want the write failure", err)
		}
	})
	t.Run("suspended while the request ran", func(t *testing.T) {
		store := &withdrawStoreStub{reads: []readResult{{ownMoment(1), true, nil}}, writeErr: ErrAccessDenied}
		if err := withdrawer(store).Withdraw(context.Background(), lanActor, postID); !errors.Is(err, ErrAccessDenied) {
			t.Fatalf("error = %v, want ErrAccessDenied", err)
		}
	})
}

func TestWithdrawWithoutAStoreFails(t *testing.T) {
	if err := (MomentWithdrawer{}).Withdraw(context.Background(), lanActor, postID); !errors.Is(err, errStoreNotConfigured) {
		t.Fatalf("error = %v, want errStoreNotConfigured", err)
	}
}
