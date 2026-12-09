package publishing

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// editStoreStub records calls and returns what the test sets. Reads come one at
// a time from reads, so a test can show a moment that changes between the check
// and the write.
type editStoreStub struct {
	reads    []readResult
	applied  bool
	editPost Post
	editErr  error

	readCalls []string
	edits     []NewRevision
}

type readResult struct {
	post  Post
	found bool
	err   error
}

func (s *editStoreStub) FindVisiblePost(_ context.Context, postID, viewerID string) (Post, bool, error) {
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

func (s *editStoreStub) EditMoment(_ context.Context, edit NewRevision) (Post, bool, error) {
	s.edits = append(s.edits, edit)
	return s.editPost, s.applied, s.editErr
}

// ownMoment is Lan's moment at the revision, as Lan reads it.
func ownMoment(revisionNo int64) Post {
	return Post{ID: postID, Kind: KindMoment, Revision: revisionNo, Author: Author{DisplayName: "Lan"},
		Viewer: &Viewer{CanEdit: true, CanWithdraw: true}}
}

func editor(store *editStoreStub) MomentEditor {
	now := time.Date(2026, 12, 9, 11, 0, 0, 123456789, time.FixedZone("ICT", 7*3600))
	return MomentEditor{Store: store, Now: func() time.Time { return now }}
}

func editRequest(revisionNo int64, document string) EditRequest {
	return EditRequest{PostID: postID, Revision: revisionNo, Document: []byte(document)}
}

func TestEditAddsARevisionAsTheAuthor(t *testing.T) {
	edited := ownMoment(2)
	store := &editStoreStub{reads: []readResult{{ownMoment(1), true, nil}}, applied: true, editPost: edited}
	got, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, otherDoc))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, edited) {
		t.Fatalf("post = %+v, want the edited moment %+v", got, edited)
	}
	want := []NewRevision{{
		PostID: postID, EditorID: lan, Revision: 1, Content: []byte(otherDoc),
		At: time.Date(2026, 12, 9, 4, 0, 0, 123456000, time.UTC),
	}}
	if !reflect.DeepEqual(store.edits, want) {
		t.Fatalf("edits = %+v, want %+v", store.edits, want)
	}
	if store.edits[0].At.Location() != time.UTC {
		t.Fatalf("time zone = %v, want UTC", store.edits[0].At.Location())
	}
	if want := []string{postID + "/" + lan}; !reflect.DeepEqual(store.readCalls, want) {
		t.Fatalf("reads = %v, want the moment read as the editor: %v", store.readCalls, want)
	}
}

func TestEditRefusesAccountsThatAreNotActiveMembersBeforeAnythingElse(t *testing.T) {
	for name, actor := range map[string]Actor{
		"pending":    {AccountID: lan, Role: "member", Status: "pending_activation"},
		"suspended":  {AccountID: lan, Role: "member", Status: "suspended"},
		"business":   {AccountID: lan, Role: "business", Status: "active"},
		"admin":      {AccountID: lan, Role: "admin", Status: "active"},
		"no account": {Role: "member", Status: "active"},
	} {
		t.Run(name, func(t *testing.T) {
			store := &editStoreStub{}
			// A malformed identifier must not be reported first.
			_, err := editor(store).Edit(context.Background(), actor, EditRequest{PostID: "nope", Revision: 1, Document: []byte(`{`)})
			if !errors.Is(err, ErrAccessDenied) {
				t.Fatalf("error = %v, want ErrAccessDenied", err)
			}
			if len(store.readCalls)+len(store.edits) != 0 {
				t.Fatal("the store was used for an ineligible account")
			}
		})
	}
}

func TestEditCannotNameAPostThatIsNotAUUID(t *testing.T) {
	for _, id := range []string{"", "not-a-uuid", "5b7d9f1a3c5e4a7b9d1f2e4a6c8e0a24", postID + "0", "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a2g"} {
		store := &editStoreStub{}
		_, err := editor(store).Edit(context.Background(), lanActor, EditRequest{PostID: id, Revision: 1, Document: []byte(otherDoc)})
		if !errors.Is(err, ErrPostNotFound) {
			t.Errorf("id %q: error = %v, want ErrPostNotFound", id, err)
		}
		if len(store.readCalls)+len(store.edits) != 0 {
			t.Errorf("id %q: the store was used", id)
		}
	}
}

func TestEditIsNotFoundForAnUnknownHiddenOrNonMomentPost(t *testing.T) {
	promotion := ownMoment(1)
	promotion.Kind = "promotion"
	for name, read := range map[string]readResult{
		"unknown or hidden": {found: false},
		"promotion":         {post: promotion, found: true},
	} {
		t.Run(name, func(t *testing.T) {
			store := &editStoreStub{reads: []readResult{read}}
			_, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, otherDoc))
			if !errors.Is(err, ErrPostNotFound) {
				t.Fatalf("error = %v, want ErrPostNotFound", err)
			}
			if len(store.edits) != 0 {
				t.Fatal("a moment that cannot be edited reached the write")
			}
		})
	}
}

func TestEditRefusesAMomentAnotherMemberWrote(t *testing.T) {
	theirs := ownMoment(2)
	theirs.Viewer = &Viewer{}
	store := &editStoreStub{reads: []readResult{{theirs, true, nil}}}
	minhActor := Actor{AccountID: minh, Role: "member", Status: "active"}
	// The revision is stale and the content invalid: the author check comes first.
	_, err := editor(store).Edit(context.Background(), minhActor, editRequest(1, `{`))
	if !errors.Is(err, ErrNotAuthor) {
		t.Fatalf("error = %v, want ErrNotAuthor", err)
	}
	if len(store.edits) != 0 {
		t.Fatal("another member's edit reached the write")
	}
}

func TestEditRejectsAStaleRevisionWithTheCurrentMoment(t *testing.T) {
	current := ownMoment(2)
	store := &editStoreStub{reads: []readResult{{current, true, nil}}}
	// Invalid content does not change the answer: the revision check comes first.
	_, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, `{`))
	var stale *StaleRevisionError
	if !errors.As(err, &stale) {
		t.Fatalf("error = %v, want StaleRevisionError", err)
	}
	if !reflect.DeepEqual(stale.Current, current) {
		t.Fatalf("current = %+v, want %+v", stale.Current, current)
	}
	if len(store.edits) != 0 {
		t.Fatal("a stale edit reached the write")
	}
}

func TestEditRejectsAnAheadRevisionAsStaleToo(t *testing.T) {
	store := &editStoreStub{reads: []readResult{{ownMoment(2), true, nil}}}
	_, err := editor(store).Edit(context.Background(), lanActor, editRequest(3, otherDoc))
	var stale *StaleRevisionError
	if !errors.As(err, &stale) {
		t.Fatalf("error = %v, want StaleRevisionError", err)
	}
}

func TestEditRejectsInvalidContentOnlyForTheCurrentRevision(t *testing.T) {
	for name, test := range map[string]struct {
		document string
		want     []FieldError
	}{
		"empty":       {`{"type":"doc","content":[]}`, []FieldError{{Pointer: ContentPointer, Code: CodeRequired}}},
		"too long":    {`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + strings.Repeat("a", 5001) + `"}]}]}`, []FieldError{{Pointer: ContentPointer, Code: CodeTooLong}}},
		"unsupported": {`{"type":"doc","content":[{"type":"image"}]}`, []FieldError{{Pointer: "/content/content/0", Code: CodeInvalid}}},
	} {
		t.Run(name, func(t *testing.T) {
			store := &editStoreStub{reads: []readResult{{ownMoment(1), true, nil}}}
			_, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, test.document))
			var invalid *InvalidContentError
			if !errors.As(err, &invalid) {
				t.Fatalf("error = %v, want InvalidContentError", err)
			}
			if !reflect.DeepEqual(invalid.Fields, test.want) {
				t.Fatalf("fields = %+v, want %+v", invalid.Fields, test.want)
			}
			if len(store.edits) != 0 {
				t.Fatal("a rejected edit reached the write")
			}
		})
	}
}

func TestEditRejectsARejectedBodyAfterTheMomentChecks(t *testing.T) {
	t.Run("current revision", func(t *testing.T) {
		store := &editStoreStub{reads: []readResult{{ownMoment(1), true, nil}}}
		request := editRequest(1, otherDoc)
		request.BodyRejected = true
		_, err := editor(store).Edit(context.Background(), lanActor, request)
		if !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("error = %v, want ErrInvalidRequest", err)
		}
		if len(store.edits) != 0 {
			t.Fatal("a rejected body reached the write")
		}
	})
	t.Run("no valid revision named", func(t *testing.T) {
		store := &editStoreStub{reads: []readResult{{ownMoment(1), true, nil}}}
		request := editRequest(0, otherDoc)
		request.BodyRejected = true
		_, err := editor(store).Edit(context.Background(), lanActor, request)
		if !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("error = %v, want ErrInvalidRequest, not a stale revision", err)
		}
	})
	t.Run("stale revision is still a conflict", func(t *testing.T) {
		store := &editStoreStub{reads: []readResult{{ownMoment(2), true, nil}}}
		request := editRequest(1, otherDoc)
		request.BodyRejected = true
		_, err := editor(store).Edit(context.Background(), lanActor, request)
		var stale *StaleRevisionError
		if !errors.As(err, &stale) {
			t.Fatalf("error = %v, want StaleRevisionError", err)
		}
	})
	t.Run("another member's moment is still not theirs", func(t *testing.T) {
		theirs := ownMoment(1)
		theirs.Viewer = &Viewer{}
		store := &editStoreStub{reads: []readResult{{theirs, true, nil}}}
		request := editRequest(1, otherDoc)
		request.BodyRejected = true
		_, err := editor(store).Edit(context.Background(), Actor{AccountID: minh, Role: "member", Status: "active"}, request)
		if !errors.Is(err, ErrNotAuthor) {
			t.Fatalf("error = %v, want ErrNotAuthor", err)
		}
	})
}

// Of two concurrent edits naming one revision the write accepts one. The other
// finds the moment moved on and is answered from a fresh read.
func TestEditThatLosesTheRaceIsAnsweredFromAFreshRead(t *testing.T) {
	t.Run("moved to a newer revision", func(t *testing.T) {
		winner := ownMoment(2)
		store := &editStoreStub{reads: []readResult{{ownMoment(1), true, nil}, {winner, true, nil}}, applied: false}
		_, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, otherDoc))
		var stale *StaleRevisionError
		if !errors.As(err, &stale) || !reflect.DeepEqual(stale.Current, winner) {
			t.Fatalf("error = %v, want StaleRevisionError carrying %+v", err, winner)
		}
		if len(store.readCalls) != 2 {
			t.Fatalf("reads = %d, want the check and one fresh read", len(store.readCalls))
		}
	})
	t.Run("no longer visible", func(t *testing.T) {
		store := &editStoreStub{reads: []readResult{{ownMoment(1), true, nil}, {found: false}}, applied: false}
		_, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, otherDoc))
		if !errors.Is(err, ErrPostNotFound) {
			t.Fatalf("error = %v, want ErrPostNotFound", err)
		}
	})
	t.Run("not applied although the moment still matches", func(t *testing.T) {
		store := &editStoreStub{reads: []readResult{{ownMoment(1), true, nil}}, applied: false}
		_, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, otherDoc))
		if !errors.Is(err, errEditNotApplied) {
			t.Fatalf("error = %v, want errEditNotApplied", err)
		}
		var stale *StaleRevisionError
		if errors.As(err, &stale) {
			t.Fatalf("error = %v, a matching moment is not stale", err)
		}
	})
}

func TestEditPassesStoreFailuresThrough(t *testing.T) {
	boom := errors.New("connection reset")
	t.Run("read", func(t *testing.T) {
		store := &editStoreStub{reads: []readResult{{err: boom}}}
		if _, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, otherDoc)); !errors.Is(err, boom) {
			t.Fatalf("error = %v, want the read failure", err)
		}
	})
	t.Run("write", func(t *testing.T) {
		store := &editStoreStub{reads: []readResult{{ownMoment(1), true, nil}}, editErr: boom}
		if _, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, otherDoc)); !errors.Is(err, boom) {
			t.Fatalf("error = %v, want the write failure", err)
		}
	})
	t.Run("suspended while the request ran", func(t *testing.T) {
		store := &editStoreStub{reads: []readResult{{ownMoment(1), true, nil}}, editErr: ErrAccessDenied}
		if _, err := editor(store).Edit(context.Background(), lanActor, editRequest(1, otherDoc)); !errors.Is(err, ErrAccessDenied) {
			t.Fatalf("error = %v, want ErrAccessDenied", err)
		}
	})
}

func TestEditWithoutAStoreFails(t *testing.T) {
	if _, err := (MomentEditor{}).Edit(context.Background(), lanActor, editRequest(1, otherDoc)); !errors.Is(err, errStoreNotConfigured) {
		t.Fatalf("error = %v, want errStoreNotConfigured", err)
	}
}
