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

func TestCommentIdempotencyIntegration(t *testing.T) {
	s := newServer(t)
	postID := s.lanMoment(richMoment)
	postID2 := postOf(t, s.publishAs(lanID, "comment-t024-post-2", richMoment))["postId"].(string)

	t.Run("AC-01: retry with different surrounding whitespace returns 200", func(t *testing.T) {
		key := "comment-t024-ac01-1"
		r1 := s.postComment(postID, s.bearer(minhID), key, `{"text":"Hello world"}`)
		if r1.Code != http.StatusCreated {
			t.Fatalf("first: %d", r1.Code)
		}
		var c1 map[string]any
		_ = json.Unmarshal(r1.Body.Bytes(), &c1)

		r2 := s.postComment(postID, s.bearer(minhID), key, `{"text":"  Hello world  "}`)
		if r2.Code != http.StatusOK {
			t.Fatalf("retry: %d, want 200: %s", r2.Code, r2.Body.String())
		}
		s.documentedAt(r2, "paths/publishing/comments.yaml", "post", "200")
		var c2 map[string]any
		_ = json.Unmarshal(r2.Body.Bytes(), &c2)
		if c2["commentId"] != c1["commentId"] || c2["createdAt"] != c1["createdAt"] {
			t.Fatalf("mismatch: c1=%v c2=%v", c1, c2)
		}
	})

	t.Run("AC-02: 10 concurrent identical requests yield one 201 and nine 200", func(t *testing.T) {
		key := "comment-t024-ac02-1"
		const workers = 10
		codes := make(chan int, workers)
		ids := make(chan string, workers)
		for range workers {
			go func() {
				r := s.postComment(postID, s.bearer(minhID), key, `{"text":"Concurrent comment"}`)
				codes <- r.Code
				var got map[string]any
				_ = json.Unmarshal(r.Body.Bytes(), &got)
				if id, ok := got["commentId"].(string); ok {
					ids <- id
				}
			}()
		}
		var created, replayed int
		var firstID string
		for range workers {
			switch <-codes {
			case http.StatusCreated:
				created++
			case http.StatusOK:
				replayed++
			}
			id := <-ids
			if firstID == "" {
				firstID = id
			} else if id != firstID {
				t.Fatalf("different commentIds: %q vs %q", firstID, id)
			}
		}
		if created != 1 || replayed != 9 {
			t.Fatalf("created=%d replayed=%d, want 1 and 9", created, replayed)
		}
	})

	t.Run("AC-03: 409 on different post, different text, or invalid text; independent per account", func(t *testing.T) {
		key := "comment-t024-ac03-1"
		if r := s.postComment(postID, s.bearer(minhID), key, `{"text":"Original"}`); r.Code != http.StatusCreated {
			t.Fatalf("seed: %d", r.Code)
		}
		for _, tc := range []struct {
			pid  string
			body string
		}{
			{postID2, `{"text":"Original"}`},
			{postID, `{"text":"Different"}`},
			{postID, `{"text":""}`},
		} {
			r := s.postComment(tc.pid, s.bearer(minhID), key, tc.body)
			if r.Code != http.StatusConflict {
				t.Fatalf("pid=%s body=%s: got %d, want 409", tc.pid, tc.body, r.Code)
			}
			s.documentedAt(r, "paths/publishing/comments.yaml", "post", "409")
		}
		if r := s.postComment(postID, s.bearer(bitesID), key, `{"text":"Original"}`); r.Code != http.StatusCreated {
			t.Fatalf("other account: got %d, want 201", r.Code)
		}
	})

	t.Run("AC-04: replay after delete or suspension returns 404, returns 200 on reactivation", func(t *testing.T) {
		key := "comment-t024-ac04-1"
		r := s.postComment(postID, s.bearer(minhID), key, `{"text":"Will be hidden"}`)
		if r.Code != http.StatusCreated {
			t.Fatalf("seed: %d", r.Code)
		}
		var c map[string]any
		_ = json.Unmarshal(r.Body.Bytes(), &c)
		cid := c["commentId"].(string)

		// Suspend post author -> 404 on replay, then reactivate -> 200.
		s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, lanID)
		if r2 := s.postComment(postID, s.bearer(minhID), key, `{"text":"Will be hidden"}`); r2.Code != http.StatusNotFound {
			t.Fatalf("suspended author replay: got %d, want 404", r2.Code)
		}
		s.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, lanID)
		if r3 := s.postComment(postID, s.bearer(minhID), key, `{"text":"Will be hidden"}`); r3.Code != http.StatusOK {
			t.Fatalf("reactivated replay: got %d, want 200", r3.Code)
		}

		// Tombstone comment -> 404 on replay.
		s.exec(`UPDATE post_comments SET body = NULL, deleted_at = now() WHERE id = $1`, cid)
		if r4 := s.postComment(postID, s.bearer(minhID), key, `{"text":"Will be hidden"}`); r4.Code != http.StatusNotFound {
			t.Fatalf("deleted comment replay: got %d, want 404", r4.Code)
		}
	})
}
