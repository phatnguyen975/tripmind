package publishingapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

type commentAdderStub struct {
	addFn func(ctx context.Context, actor publishing.Actor, req publishing.AddCommentRequest) (publishing.AddCommentOutcome, error)
}

func (s *commentAdderStub) Add(ctx context.Context, actor publishing.Actor, req publishing.AddCommentRequest) (publishing.AddCommentOutcome, error) {
	if s.addFn == nil {
		return publishing.AddCommentOutcome{}, nil
	}
	return s.addFn(ctx, actor, req)
}

func (r *rig) postComment(t *testing.T, id string, req request) *httptest.ResponseRecorder {
	t.Helper()
	httpRequest := httptest.NewRequest(http.MethodPost, "/posts/"+id+"/comments", strings.NewReader(req.body))
	if req.contentType != "" {
		httpRequest.Header.Set("Content-Type", req.contentType)
	}
	if req.key != "" {
		httpRequest.Header.Set("Idempotency-Key", req.key)
	}
	if req.authorization != "" {
		httpRequest.Header.Set("Authorization", req.authorization)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, httpRequest)
	return response
}

func TestAddCommentHTTP(t *testing.T) {
	t.Parallel()
	const key = "comment-key-123456"

	t.Run("201 created with no-store", func(t *testing.T) {
		t.Parallel()
		r := newRig(account("member", "active"))
		r.addComment.addFn = func(_ context.Context, _ publishing.Actor, req publishing.AddCommentRequest) (publishing.AddCommentOutcome, error) {
			return publishing.AddCommentOutcome{
				Created: true,
				Comment: publishing.Comment{
					ID:        "c-1",
					Text:      "Which stall was this?",
					Author:    publishing.Author{DisplayName: "Minh"},
					CreatedAt: time.Date(2026, 12, 9, 3, 30, 0, 0, time.UTC),
					Viewer:    &publishing.CommentViewer{CanDelete: true},
				},
			}, nil
		}
		rec := r.postComment(t, postID, request{
			authorization: "Bearer " + r.token(t, time.Now()),
			contentType:   "application/json",
			key:           key,
			body:          `{"text":"Which stall was this?"}`,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if body["commentId"] != "c-1" || body["text"] != "Which stall was this?" {
			t.Fatalf("unexpected body: %v", body)
		}
	})

	t.Run("415, 400 invalid-json, 400 invalid-idempotency-key, 422 unknown field", func(t *testing.T) {
		t.Parallel()
		r := newRig(account("member", "active"))
		tok := "Bearer " + r.token(t, time.Now())

		if rec := r.postComment(t, postID, request{authorization: tok, contentType: "text/plain", key: key, body: `{}`}); rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("415: got %d", rec.Code)
		}
		if rec := r.postComment(t, postID, request{authorization: tok, contentType: "application/json", key: key, body: `{bad`}); rec.Code != http.StatusBadRequest {
			t.Fatalf("400 json: got %d", rec.Code)
		}
		if rec := r.postComment(t, postID, request{authorization: tok, contentType: "application/json", key: "short", body: `{"text":"hi"}`}); rec.Code != http.StatusBadRequest {
			t.Fatalf("400 key: got %d", rec.Code)
		}
		if rec := r.postComment(t, postID, request{authorization: tok, contentType: "application/json", key: key, body: `{"text":"hi","extra":1}`}); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("422 unknown: got %d", rec.Code)
		}
	})
}
