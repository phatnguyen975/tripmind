package publishing

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

const (
	minh   = "9a1c3e5b-7d2f-4a6c-8e0b-1d3f5a7c9e02"
	postID = "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"
)

// postStoreStub records calls and returns what the test sets.
type postStoreStub struct {
	post  Post
	found bool
	err   error

	calls [][2]string
}

func (s *postStoreStub) FindVisiblePost(_ context.Context, post, viewer string) (Post, bool, error) {
	s.calls = append(s.calls, [2]string{post, viewer})
	return s.post, s.found, s.err
}

func TestReadReturnsTheVisiblePost(t *testing.T) {
	want := Post{ID: postID, Kind: KindMoment, Revision: 2, LikeCount: 3, CommentCount: 2, Viewer: &Viewer{LikedByMe: true}}
	store := &postStoreStub{post: want, found: true}

	got, err := PostReader{Store: store}.Read(context.Background(), postID, &Actor{AccountID: minh, Role: "member", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("post = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(store.calls, [][2]string{{postID, minh}}) {
		t.Fatalf("store calls = %v, want one read for the post as Minh", store.calls)
	}
}

// A signed-out reader reaches the store without a viewer, so the store has no
// account to compute like state for.
func TestReadForASignedOutReaderPassesNoViewer(t *testing.T) {
	store := &postStoreStub{post: Post{ID: postID}, found: true}
	if _, err := (PostReader{Store: store}).Read(context.Background(), postID, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(store.calls, [][2]string{{postID, ""}}) {
		t.Fatalf("store calls = %v, want one read with no viewer", store.calls)
	}
}

// Any active role is a viewer. A business account or an administrator reads
// the post as a viewer; only the store decides what the viewer state holds.
func TestReadPassesAnyActiveRoleAsTheViewer(t *testing.T) {
	for _, role := range []string{"member", "business", "admin"} {
		t.Run(role, func(t *testing.T) {
			store := &postStoreStub{post: Post{ID: postID}, found: true}
			if _, err := (PostReader{Store: store}).Read(context.Background(), postID, &Actor{AccountID: minh, Role: role, Status: "active"}); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(store.calls, [][2]string{{postID, minh}}) {
				t.Fatalf("store calls = %v", store.calls)
			}
		})
	}
}

func TestReadFindsNothingForAnUnknownOrHiddenPost(t *testing.T) {
	store := &postStoreStub{found: false}
	_, err := PostReader{Store: store}.Read(context.Background(), postID, &Actor{AccountID: minh, Role: "member", Status: "active"})
	if !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("error = %v, want ErrPostNotFound", err)
	}
}

// A malformed identifier cannot name a post, so the store is never asked.
func TestReadRejectsAMalformedIdentifierBeforeTheStore(t *testing.T) {
	for name, id := range map[string]string{
		"empty":                "",
		"not a UUID":           "not-a-uuid",
		"truncated":            "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a2",
		"no hyphens":           "5b7d9f1a3c5e4a7b9d1f2e4a6c8e0a24",
		"braced":               "{5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24}",
		"URN form":             "urn:uuid:5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24",
		"surrounding space":    " 5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24",
		"non-hex digit":        "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a2g",
		"SQL fragment":         "'; DROP TABLE posts; --",
		"trailing newline":     "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24\n",
		"a second UUID joined": "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24-5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24",
	} {
		t.Run(name, func(t *testing.T) {
			store := &postStoreStub{post: Post{ID: postID}, found: true}
			_, err := PostReader{Store: store}.Read(context.Background(), id, nil)
			if !errors.Is(err, ErrPostNotFound) {
				t.Fatalf("error = %v, want ErrPostNotFound", err)
			}
			if len(store.calls) != 0 {
				t.Fatalf("the store was asked about %q", id)
			}
		})
	}
}

func TestReadAcceptsAnUppercaseUUID(t *testing.T) {
	store := &postStoreStub{post: Post{ID: postID}, found: true}
	if _, err := (PostReader{Store: store}).Read(context.Background(), "5B7D9F1A-3C5E-4A7B-9D1F-2E4A6C8E0A24", nil); err != nil {
		t.Fatal(err)
	}
}

func TestReadPassesStoreFailuresThrough(t *testing.T) {
	boom := errors.New("connection refused")
	_, err := PostReader{Store: &postStoreStub{err: boom}}.Read(context.Background(), postID, nil)
	if !errors.Is(err, boom) || errors.Is(err, ErrPostNotFound) {
		t.Fatalf("error = %v, want the store failure, not ErrPostNotFound", err)
	}
}

func TestReadWithoutAStoreFails(t *testing.T) {
	_, err := PostReader{}.Read(context.Background(), postID, nil)
	if !errors.Is(err, errStoreNotConfigured) {
		t.Fatalf("error = %v, want errStoreNotConfigured", err)
	}
}
