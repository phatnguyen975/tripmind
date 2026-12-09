//go:build integration

package publishingintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

func (s *server) listComments(postID, query, bearer string) *httptest.ResponseRecorder {
	target := "/posts/" + postID + "/comments"
	if query != "" {
		target += "?" + query
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func TestListCommentsIntegration(t *testing.T) {
	s := newServer(t)
	postID := s.lanMoment(richMoment)

	t.Run("AC-03 empty list", func(t *testing.T) {
		r := s.listComments(postID, "", "")
		if r.Code != http.StatusOK {
			t.Fatalf("status = %d", r.Code)
		}
		s.documentedAt(r, "paths/publishing/comments.yaml", "get", "200")
		var got map[string]any
		_ = json.Unmarshal(r.Body.Bytes(), &got)
		if len(got["items"].([]any)) != 0 || got["nextCursor"] != nil {
			t.Fatalf("unexpected empty list: %v", got)
		}
	})

	t.Run("AC-01, AC-02, AC-04, AC-06: oldest first, viewer.canDelete, pagination, inert markup", func(t *testing.T) {
		s.postComment(postID, s.bearer(bitesID), "list-c-1-bites-key", `{"text":"First <img src=x onerror=alert(1)>"}`)
		s.clock.Set(s.clock.Now().Add(time.Minute))
		s.postComment(postID, s.bearer(minhID), "list-c-2-minh-key1", `{"text":"Second"}`)
		s.clock.Set(s.clock.Now().Add(time.Minute))
		s.postComment(postID, s.bearer(minhID), "list-c-3-minh-key2", `{"text":"Third"}`)

		// Signed-out -> viewer: null
		rOut := s.listComments(postID, "", "")
		if rOut.Code != http.StatusOK {
			t.Fatalf("signed out: %d", rOut.Code)
		}
		var outBody map[string]any
		_ = json.Unmarshal(rOut.Body.Bytes(), &outBody)
		items := outBody["items"].([]any)
		if len(items) != 3 {
			t.Fatalf("len = %d, want 3", len(items))
		}
		if items[0].(map[string]any)["viewer"] != nil {
			t.Fatalf("expected viewer: null for signed-out")
		}
		if items[0].(map[string]any)["text"] != "First <img src=x onerror=alert(1)>" {
			t.Fatalf("markup altered: %v", items[0])
		}

		// Minh's token -> canDelete false on Bites, true on Minh's; An (admin) -> false on Minh's
		rMinh := s.listComments(postID, "limit=2", s.bearer(minhID))
		var p1 map[string]any
		_ = json.Unmarshal(rMinh.Body.Bytes(), &p1)
		p1Items := p1["items"].([]any)
		if p1Items[0].(map[string]any)["viewer"].(map[string]any)["canDelete"] != false {
			t.Fatalf("expected canDelete=false for Bites comment")
		}
		if p1Items[1].(map[string]any)["viewer"].(map[string]any)["canDelete"] != true {
			t.Fatalf("expected canDelete=true for Minh comment")
		}
		cur := p1["nextCursor"].(string)
		rPage2 := s.listComments(postID, "limit=2&cursor="+cur, s.bearer(anID))
		var p2 map[string]any
		_ = json.Unmarshal(rPage2.Body.Bytes(), &p2)
		if len(p2["items"].([]any)) != 1 || p2["nextCursor"] != nil {
			t.Fatalf("unexpected page 2: %v", p2)
		}
		if p2["items"].([]any)[0].(map[string]any)["viewer"].(map[string]any)["canDelete"] != false {
			t.Fatalf("admin must not have canDelete=true on Minh's comment")
		}
	})

	t.Run("AC-05: 400 invalid query and 404 post not found", func(t *testing.T) {
		for _, q := range []string{"limit=0", "limit=51", "limit=abc", "cursor=bad", "extra=1", "limit=1&limit=2"} {
			r := s.listComments(postID, q, "")
			if r.Code != http.StatusBadRequest {
				t.Fatalf("query %q: got %d, want 400", q, r.Code)
			}
			s.documentedAt(r, "paths/publishing/comments.yaml", "get", "400")
		}
		if r := s.listComments("00000000-0000-0000-0000-000000000000", "", ""); r.Code != http.StatusNotFound {
			t.Fatalf("unknown post: got %d, want 404", r.Code)
		}
	})
}

func (s *server) deleteComment(postID, commentID, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodDelete, "/posts/"+postID+"/comments/"+commentID, nil)
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func TestDeleteCommentIntegration(t *testing.T) {
	s := newServer(t)
	postID := s.lanMoment(richMoment)
	r := s.postComment(postID, s.bearer(minhID), "del-c-seed-key-001", `{"text":"To delete"}`)
	if r.Code != http.StatusCreated {
		t.Fatalf("seed: %d", r.Code)
	}
	var c map[string]any
	_ = json.Unmarshal(r.Body.Bytes(), &c)
	cid := c["commentId"].(string)

	t.Run("AC-03 & AC-04: 403 not-author, 401, 403 access-denied", func(t *testing.T) {
		for _, acc := range []string{lanID, anID, bitesID} {
			resp := s.deleteComment(postID, cid, s.bearer(acc))
			if resp.Code != http.StatusForbidden {
				t.Fatalf("non-author %s: got %d, want 403", acc, resp.Code)
			}
			s.documentedAt(resp, "paths/publishing/comment.yaml", "delete", "403")
		}
		if resp := s.deleteComment(postID, cid, ""); resp.Code != http.StatusUnauthorized {
			t.Fatalf("401: got %d", resp.Code)
		}
		if resp := s.deleteComment(postID, cid, s.bearer(suspendedID)); resp.Code != http.StatusForbidden {
			t.Fatalf("403 suspended: got %d", resp.Code)
		}
	})

	t.Run("AC-01 & AC-02: 204 tombstone, repeat 204, absent from list", func(t *testing.T) {
		resp := s.deleteComment(postID, cid, s.bearer(minhID))
		if resp.Code != http.StatusNoContent {
			t.Fatalf("delete: got %d, want 204: %s", resp.Code, resp.Body.String())
		}
		if got := resp.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		if rep := s.deleteComment(postID, cid, s.bearer(minhID)); rep.Code != http.StatusNoContent {
			t.Fatalf("repeat delete: got %d, want 204", rep.Code)
		}
		if bodyNull := s.count(`SELECT count(*) FROM post_comments WHERE id = $1 AND body IS NULL AND deleted_at IS NOT NULL`, cid); bodyNull != 1 {
			t.Fatalf("expected tombstone, got %d", bodyNull)
		}
		listResp := s.listComments(postID, "", "")
		var listBody map[string]any
		_ = json.Unmarshal(listResp.Body.Bytes(), &listBody)
		if len(listBody["items"].([]any)) != 0 {
			t.Fatalf("deleted comment still listed: %v", listBody)
		}
	})

	t.Run("AC-05: 404 post-not-found and comment-not-found", func(t *testing.T) {
		if resp := s.deleteComment("00000000-0000-0000-0000-000000000000", cid, s.bearer(minhID)); resp.Code != http.StatusNotFound {
			t.Fatalf("unknown post: got %d", resp.Code)
		}
		if resp := s.deleteComment(postID, "00000000-0000-0000-0000-000000000000", s.bearer(minhID)); resp.Code != http.StatusNotFound {
			t.Fatalf("unknown comment: got %d", resp.Code)
		}
		if resp := s.deleteComment(postID, "not-a-uuid", s.bearer(minhID)); resp.Code != http.StatusNotFound {
			t.Fatalf("malformed comment: got %d", resp.Code)
		}
		// Another account's deleted comment -> 404 comment-not-found.
		if resp := s.deleteComment(postID, cid, s.bearer(lanID)); resp.Code != http.StatusNotFound {
			t.Fatalf("other deleted comment: got %d, want 404", resp.Code)
		}
	})
}
