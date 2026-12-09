package publishing_test

import (
	"context"
	"errors"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

type stubLikeStore struct {
	likeFn   func(ctx context.Context, accountID, postID string) (publishing.LikeState, error)
	unlikeFn func(ctx context.Context, accountID, postID string) (publishing.LikeState, error)
}

func (s stubLikeStore) LikePost(ctx context.Context, accountID, postID string) (publishing.LikeState, error) {
	return s.likeFn(ctx, accountID, postID)
}

func (s stubLikeStore) UnlikePost(ctx context.Context, accountID, postID string) (publishing.LikeState, error) {
	return s.unlikeFn(ctx, accountID, postID)
}

func TestPostLikerLike(t *testing.T) {
	t.Parallel()

	const validPostID = "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"

	t.Run("accepts any active role", func(t *testing.T) {
		t.Parallel()
		for _, role := range []string{"member", "business", "admin"} {
			called := false
			liker := publishing.PostLiker{
				Store: stubLikeStore{
					likeFn: func(_ context.Context, accountID, postID string) (publishing.LikeState, error) {
						called = true
						if accountID != "acc-1" || postID != validPostID {
							t.Fatalf("unexpected args: accountID=%q postID=%q", accountID, postID)
						}
						return publishing.LikeState{PostID: postID, LikeCount: 1, LikedByMe: true}, nil
					},
				},
			}
			got, err := liker.Like(context.Background(), publishing.Actor{AccountID: "acc-1", Role: role, Status: "active"}, validPostID)
			if err != nil {
				t.Fatalf("role %q: unexpected error: %v", role, err)
			}
			if !called || !got.LikedByMe || got.LikeCount != 1 || got.PostID != validPostID {
				t.Fatalf("role %q: unexpected result: %+v (called=%v)", role, got, called)
			}
		}
	})

	t.Run("rejects ineligible actors before store", func(t *testing.T) {
		t.Parallel()
		liker := publishing.PostLiker{
			Store: stubLikeStore{
				likeFn: func(_ context.Context, _, _ string) (publishing.LikeState, error) {
					t.Fatal("store must not be called")
					return publishing.LikeState{}, nil
				},
			},
		}
		for _, actor := range []publishing.Actor{
			{AccountID: "", Role: "member", Status: "active"},
			{AccountID: "acc-1", Role: "member", Status: "pending_activation"},
			{AccountID: "acc-1", Role: "member", Status: "suspended"},
		} {
			_, err := liker.Like(context.Background(), actor, validPostID)
			if !errors.Is(err, publishing.ErrAccessDenied) {
				t.Fatalf("actor %+v: got %v, want ErrAccessDenied", actor, err)
			}
		}
	})

	t.Run("rejects malformed post id as not found before store", func(t *testing.T) {
		t.Parallel()
		liker := publishing.PostLiker{
			Store: stubLikeStore{
				likeFn: func(_ context.Context, _, _ string) (publishing.LikeState, error) {
					t.Fatal("store must not be called")
					return publishing.LikeState{}, nil
				},
			},
		}
		_, err := liker.Like(context.Background(), publishing.Actor{AccountID: "acc-1", Role: "member", Status: "active"}, "not-a-uuid")
		if !errors.Is(err, publishing.ErrPostNotFound) {
			t.Fatalf("got %v, want ErrPostNotFound", err)
		}
	})
}

func TestPostLikerUnlike(t *testing.T) {
	t.Parallel()

	const validPostID = "5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"

	t.Run("accepts any active role", func(t *testing.T) {
		t.Parallel()
		for _, role := range []string{"member", "business", "admin"} {
			liker := publishing.PostLiker{
				Store: stubLikeStore{
					unlikeFn: func(_ context.Context, accountID, postID string) (publishing.LikeState, error) {
						if accountID != "acc-1" || postID != validPostID {
							t.Fatalf("unexpected args: accountID=%q postID=%q", accountID, postID)
						}
						return publishing.LikeState{PostID: postID, LikeCount: 0, LikedByMe: false}, nil
					},
				},
			}
			got, err := liker.Unlike(context.Background(), publishing.Actor{AccountID: "acc-1", Role: role, Status: "active"}, validPostID)
			if err != nil {
				t.Fatalf("role %q: unexpected error: %v", role, err)
			}
			if got.LikedByMe || got.LikeCount != 0 || got.PostID != validPostID {
				t.Fatalf("role %q: unexpected result: %+v", role, got)
			}
		}
	})

	t.Run("rejects ineligible actors and malformed post id", func(t *testing.T) {
		t.Parallel()
		liker := publishing.PostLiker{
			Store: stubLikeStore{
				unlikeFn: func(_ context.Context, _, _ string) (publishing.LikeState, error) {
					t.Fatal("store must not be called")
					return publishing.LikeState{}, nil
				},
			},
		}
		if _, err := liker.Unlike(context.Background(), publishing.Actor{AccountID: "acc-1", Role: "member", Status: "suspended"}, validPostID); !errors.Is(err, publishing.ErrAccessDenied) {
			t.Fatalf("got %v, want ErrAccessDenied", err)
		}
		if _, err := liker.Unlike(context.Background(), publishing.Actor{AccountID: "acc-1", Role: "member", Status: "active"}, "bad-id"); !errors.Is(err, publishing.ErrPostNotFound) {
			t.Fatalf("got %v, want ErrPostNotFound", err)
		}
	})
}
