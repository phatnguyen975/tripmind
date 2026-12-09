package publishingapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

type likerStub struct {
	likeFn func(ctx context.Context, actor publishing.Actor, postID string) (publishing.LikeState, error)
}

func (s *likerStub) Like(ctx context.Context, actor publishing.Actor, postID string) (publishing.LikeState, error) {
	if s.likeFn == nil {
		return publishing.LikeState{}, nil
	}
	return s.likeFn(ctx, actor, postID)
}

func (r *rig) putLike(t *testing.T, id string, req request) *httptest.ResponseRecorder {
	t.Helper()
	httpRequest := httptest.NewRequest(http.MethodPut, "/posts/"+id+"/my-like", nil)
	if req.authorization != "" {
		httpRequest.Header.Set("Authorization", req.authorization)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, httpRequest)
	return response
}

func TestLikePostHTTP(t *testing.T) {
	t.Parallel()

	t.Run("200 for active business account with no-store", func(t *testing.T) {
		t.Parallel()
		r := newRig(account("business", "active"))
		r.liker.likeFn = func(_ context.Context, actor publishing.Actor, gotPostID string) (publishing.LikeState, error) {
			if actor.Role != "business" || gotPostID != postID {
				t.Fatalf("unexpected args: actor=%+v postID=%q", actor, gotPostID)
			}
			return publishing.LikeState{PostID: gotPostID, LikeCount: 3, LikedByMe: true}, nil
		}
		rec := r.putLike(t, postID, request{authorization: "Bearer " + r.token(t, time.Now())})
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if body["postId"] != postID || body["likeCount"] != float64(3) || body["likedByMe"] != true {
			t.Fatalf("unexpected body: %v", body)
		}
	})

	t.Run("401 when signed out", func(t *testing.T) {
		t.Parallel()
		r := newRig(account("member", "active"))
		rec := r.putLike(t, postID, request{})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("403 for suspended account", func(t *testing.T) {
		t.Parallel()
		r := newRig(account("member", "suspended"))
		rec := r.putLike(t, postID, request{authorization: "Bearer " + r.token(t, time.Now())})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("404 when post not found", func(t *testing.T) {
		t.Parallel()
		r := newRig(account("member", "active"))
		r.liker.likeFn = func(_ context.Context, _ publishing.Actor, _ string) (publishing.LikeState, error) {
			return publishing.LikeState{}, publishing.ErrPostNotFound
		}
		rec := r.putLike(t, postID, request{authorization: "Bearer " + r.token(t, time.Now())})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})
}
