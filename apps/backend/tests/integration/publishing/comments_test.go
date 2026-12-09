//go:build integration

package publishingintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func (s *server) postComment(postID, bearer, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/posts/"+postID+"/comments", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func TestAddCommentIntegration(t *testing.T) {
	s := newServer(t)
	postID := s.lanMoment(richMoment)

	t.Run("AC-01: member, business, admin, and author can comment", func(t *testing.T) {
		for i, tc := range []struct {
			acc  string
			key  string
			text string
		}{
			{minhID, "comment-ac01-minh-01", "  Which stall was this?  "},
			{bitesID, "comment-ac01-bites-1", "We are open until 10pm"},
			{anID, "comment-ac01-admin-1", "Nice photo"},
			{lanID, "comment-ac01-lan-001", "Thanks everyone"},
		} {
			resp := s.postComment(postID, s.bearer(tc.acc), tc.key, `{"text":`+mustJSON(t, tc.text)+`}`)
			if resp.Code != http.StatusCreated {
				t.Fatalf("actor %d: status = %d, want 201: %s", i, resp.Code, resp.Body.String())
			}
			s.documentedAt(resp, "paths/publishing/comments.yaml", "post", "201")
		}
		if rows := s.count(`SELECT count(*) FROM post_comments WHERE post_id = $1`, postID); rows != 4 {
			t.Fatalf("comment rows = %d, want 4", rows)
		}
	})

	t.Run("AC-02 & AC-03: boundaries, inner line breaks, inert markup, and 422", func(t *testing.T) {
		for i, text := range []string{
			"a",
			"Line 1\nLine 2",
			strings.Repeat("á", 1000),
			"<script>alert(1)</script>",
		} {
			key := "comment-ac02-valid-" + string(rune('a'+i))
			resp := s.postComment(postID, s.bearer(minhID), key, `{"text":`+mustJSON(t, text)+`}`)
			if resp.Code != http.StatusCreated {
				t.Fatalf("valid %d: status = %d: %s", i, resp.Code, resp.Body.String())
			}
			var got map[string]any
			_ = json.Unmarshal(resp.Body.Bytes(), &got)
			if got["text"] != text {
				t.Fatalf("valid %d: text = %q, want %q", i, got["text"], text)
			}
		}

		for i, body := range []string{
			`{"text":""}`,
			`{"text":"   \n\t  "}`,
			`{"text":` + mustJSON(t, strings.Repeat("á", 1001)) + `}`,
			`{"text":123}`,
			`{"text":"ok","extra":true}`,
		} {
			resp := s.postComment(postID, s.bearer(minhID), "comment-ac02-invalid-"+string(rune('a'+i)), body)
			if resp.Code != http.StatusUnprocessableEntity {
				t.Fatalf("invalid %d: status = %d, want 422: %s", i, resp.Code, resp.Body.String())
			}
			s.documentedAt(resp, "paths/publishing/comments.yaml", "post", "422")
		}
	})

	t.Run("AC-04 & AC-05: 401, 403, 400, 404 before text, and rejected key not bound", func(t *testing.T) {
		if r := s.postComment(postID, "", "comment-ac04-key-001", `{"text":"hi"}`); r.Code != http.StatusUnauthorized {
			t.Fatalf("401: got %d", r.Code)
		}
		if r := s.postComment(postID, s.bearer(suspendedID), "comment-ac04-key-002", `{"text":"hi"}`); r.Code != http.StatusForbidden {
			t.Fatalf("403: got %d", r.Code)
		}
		if r := s.postComment(postID, s.bearer(minhID), "short", `{"text":"hi"}`); r.Code != http.StatusBadRequest {
			t.Fatalf("400 key: got %d", r.Code)
		}

		wID := postOf(t, s.publishAs(lanID, "comment-ac05-withdraw", richMoment))["postId"].(string)
		s.withdraw(wID)
		if r := s.postComment(wID, s.bearer(minhID), "comment-ac05-key-001", `{"text":""}`); r.Code != http.StatusNotFound {
			t.Fatalf("404 before 422: got %d", r.Code)
		}

		// Key rejected with 422 is not bound and can be reused with valid text.
		reuseKey := "comment-ac05-reuse-1"
		if r := s.postComment(postID, s.bearer(minhID), reuseKey, `{"text":""}`); r.Code != http.StatusUnprocessableEntity {
			t.Fatalf("422: got %d", r.Code)
		}
		if r := s.postComment(postID, s.bearer(minhID), reuseKey, `{"text":"Now valid"}`); r.Code != http.StatusCreated {
			t.Fatalf("reused after 422: got %d: %s", r.Code, r.Body.String())
		}
	})
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}
