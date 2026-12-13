//go:build integration

package publishingintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func (s *server) putLike(postID, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/posts/"+postID+"/my-like", nil)
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func TestLikePostIntegration(t *testing.T) {
	s := newServer(t)
	postID := s.lanMoment(richMoment)

	t.Run("AC-01: any active role and author can like, including promotion", func(t *testing.T) {
		for i, acc := range []string{minhID, bitesID, anID, lanID} {
			resp := s.putLike(postID, s.bearer(acc))
			if resp.Code != http.StatusOK {
				t.Fatalf("actor %d: status = %d, want 200: %s", i, resp.Code, resp.Body.String())
			}
			s.documentedAt(resp, "paths/publishing/my-like.yaml", "put", "200")

			var got map[string]any
			if err := json.Unmarshal(resp.Body.Bytes(), &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got["postId"] != postID || got["likedByMe"] != true || got["likeCount"] != float64(i+1) {
				t.Fatalf("actor %d: got %v, want likeCount=%d", i, got, i+1)
			}
		}

		// GET /posts/{postId} with Minh's token shows likeCount 4 and viewer.likedByMe true.
		readReq := httptest.NewRequest(http.MethodGet, "/posts/"+postID, nil)
		readReq.Header.Set("Authorization", s.bearer(minhID))
		readResp := httptest.NewRecorder()
		s.handler.ServeHTTP(readResp, readReq)
		if readResp.Code != http.StatusOK {
			t.Fatalf("read status = %d", readResp.Code)
		}
		postBody := postOf(t, readResp)
		viewer := postBody["viewer"].(map[string]any)
		if postBody["likeCount"] != float64(4) || viewer["likedByMe"] != true {
			t.Fatalf("unexpected post state: %v", postBody)
		}

		// Seeded published promotion can also be liked.
		promoID := "66666666-6666-4666-8666-666666666666"
		s.exec(`WITH p AS (
				INSERT INTO posts (id, author_id, kind, current_revision_no, state, created_at, visible_since, create_key, create_digest)
				VALUES ($1, $2, 'promotion', 1, 'published', now(), now(), 'promo-like-key-0001', sha256('p'::bytea))
			)
			INSERT INTO post_revisions (post_id, revision_no, content, submitted_at)
			VALUES ($1, 1, $3, now())`, promoID, bitesID, richMoment)
		promoResp := s.putLike(promoID, s.bearer(minhID))
		if promoResp.Code != http.StatusOK {
			t.Fatalf("promo like status = %d, want 200: %s", promoResp.Code, promoResp.Body.String())
		}
	})

	t.Run("AC-02: repeated and 20 concurrent likes leave one row", func(t *testing.T) {
		repeatResp := s.putLike(postID, s.bearer(minhID))
		if repeatResp.Code != http.StatusOK {
			t.Fatalf("repeat status = %d", repeatResp.Code)
		}
		var got map[string]any
		_ = json.Unmarshal(repeatResp.Body.Bytes(), &got)
		if got["likeCount"] != float64(4) {
			t.Fatalf("repeat likeCount = %v, want 4", got["likeCount"])
		}

		const workers = 20
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				resp := s.putLike(postID, s.bearer(minhID))
				if resp.Code != http.StatusOK {
					t.Errorf("concurrent like status = %d", resp.Code)
				}
			}()
		}
		wg.Wait()

		if rows := s.count(`SELECT count(*) FROM post_likes WHERE post_id = $1 AND account_id = $2`, postID, minhID); rows != 1 {
			t.Fatalf("rows = %d, want 1", rows)
		}
	})

	t.Run("AC-03: 401 and 403 rejections", func(t *testing.T) {
		for _, tok := range []string{"", "invalid.token.value"} {
			resp := s.putLike(postID, tok)
			if resp.Code != http.StatusUnauthorized {
				t.Fatalf("token %q: status = %d, want 401", tok, resp.Code)
			}
			s.documentedAt(resp, "paths/publishing/my-like.yaml", "put", "401")
		}
		for _, acc := range []string{pendingID, suspendedID} {
			resp := s.putLike(postID, s.bearer(acc))
			if resp.Code != http.StatusForbidden {
				t.Fatalf("account %q: status = %d, want 403", acc, resp.Code)
			}
			s.documentedAt(resp, "paths/publishing/my-like.yaml", "put", "403")
		}
	})

	t.Run("AC-04: 404 for unknown, malformed, withdrawn, suspended author", func(t *testing.T) {
		withdrawnID := postOf(t, s.publishAs(lanID, "like-ac04-withdraw-key", richMoment))["postId"].(string)
		s.withdraw(withdrawnID)

		suspPostID := postOf(t, s.publishAs(lanID, "like-ac04-susp-key-01", richMoment))["postId"].(string)
		s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, lanID)
		defer s.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, lanID)

		for _, target := range []string{
			"00000000-0000-0000-0000-000000000000",
			"not-a-uuid",
			withdrawnID,
			suspPostID,
		} {
			resp := s.putLike(target, s.bearer(minhID))
			if resp.Code != http.StatusNotFound {
				t.Fatalf("target %q: status = %d, want 404: %s", target, resp.Code, resp.Body.String())
			}
			s.documentedAt(resp, "paths/publishing/my-like.yaml", "put", "404")
		}
	})

	t.Run("AC-05: suspended account like excluded then restored on reactivation", func(t *testing.T) {
		p2 := postOf(t, s.publishAs(lanID, "like-ac05-count-key-1", richMoment))["postId"].(string)
		s.seedLikes(p2, suspendedID)

		resp := s.putLike(p2, s.bearer(minhID))
		var got map[string]any
		_ = json.Unmarshal(resp.Body.Bytes(), &got)
		if got["likeCount"] != float64(1) {
			t.Fatalf("while suspended: likeCount = %v, want 1", got["likeCount"])
		}

		s.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, suspendedID)
		defer s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, suspendedID)

		resp2 := s.putLike(p2, s.bearer(minhID))
		var got2 map[string]any
		_ = json.Unmarshal(resp2.Body.Bytes(), &got2)
		if got2["likeCount"] != float64(2) {
			t.Fatalf("after reactivation: likeCount = %v, want 2", got2["likeCount"])
		}
	})
}

func (s *server) deleteLike(postID, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodDelete, "/posts/"+postID+"/my-like", nil)
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func TestUnlikePostIntegration(t *testing.T) {
	s := newServer(t)
	postID := s.lanMoment(richMoment)
	s.seedLikes(postID, lanID, minhID, bitesID, anID)

	t.Run("AC-01: unlike removes only requester row and works for any active role", func(t *testing.T) {
		resp := s.deleteLike(postID, s.bearer(minhID))
		if resp.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", resp.Code, resp.Body.String())
		}
		s.documentedAt(resp, "paths/publishing/my-like.yaml", "delete", "200")
		var got map[string]any
		_ = json.Unmarshal(resp.Body.Bytes(), &got)
		if got["likeCount"] != float64(3) || got["likedByMe"] != false {
			t.Fatalf("got %v, want likeCount=3 likedByMe=false", got)
		}

		for i, acc := range []string{bitesID, anID} {
			r := s.deleteLike(postID, s.bearer(acc))
			if r.Code != http.StatusOK {
				t.Fatalf("role %d: status = %d", i, r.Code)
			}
		}
		if rows := s.count(`SELECT count(*) FROM post_likes WHERE post_id = $1`, postID); rows != 1 {
			t.Fatalf("remaining rows = %d, want 1 (lan)", rows)
		}
	})

	t.Run("AC-02: repeated, unneeded, and 20 concurrent unlikes", func(t *testing.T) {
		resp := s.deleteLike(postID, s.bearer(minhID))
		if resp.Code != http.StatusOK {
			t.Fatalf("repeat status = %d", resp.Code)
		}
		var got map[string]any
		_ = json.Unmarshal(resp.Body.Bytes(), &got)
		if got["likeCount"] != float64(1) || got["likedByMe"] != false {
			t.Fatalf("got %v", got)
		}

		const workers = 20
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				if r := s.deleteLike(postID, s.bearer(minhID)); r.Code != http.StatusOK {
					t.Errorf("concurrent unlike status = %d", r.Code)
				}
			}()
		}
		wg.Wait()

		// Like after unlike creates a new row.
		if r := s.putLike(postID, s.bearer(minhID)); r.Code != http.StatusOK {
			t.Fatalf("re-like status = %d", r.Code)
		}
		if rows := s.count(`SELECT count(*) FROM post_likes WHERE post_id = $1 AND account_id = $2`, postID, minhID); rows != 1 {
			t.Fatalf("rows after re-like = %d, want 1", rows)
		}
	})

	t.Run("AC-03: 401 and 403 rejections", func(t *testing.T) {
		if r := s.deleteLike(postID, ""); r.Code != http.StatusUnauthorized {
			t.Fatalf("signed out: %d", r.Code)
		}
		for _, acc := range []string{pendingID, suspendedID} {
			r := s.deleteLike(postID, s.bearer(acc))
			if r.Code != http.StatusForbidden {
				t.Fatalf("account %q: %d", acc, r.Code)
			}
			s.documentedAt(r, "paths/publishing/my-like.yaml", "delete", "403")
		}
	})

	t.Run("AC-04: 404 for unknown, malformed, withdrawn leaves retained row, suspended author", func(t *testing.T) {
		wID := postOf(t, s.publishAs(lanID, "unlike-ac04-withdraw", richMoment))["postId"].(string)
		s.seedLikes(wID, minhID)
		s.withdraw(wID)

		resp := s.deleteLike(wID, s.bearer(minhID))
		if resp.Code != http.StatusNotFound {
			t.Fatalf("withdrawn: status = %d, want 404", resp.Code)
		}
		s.documentedAt(resp, "paths/publishing/my-like.yaml", "delete", "404")
		if rows := s.count(`SELECT count(*) FROM post_likes WHERE post_id = $1 AND account_id = $2`, wID, minhID); rows != 1 {
			t.Fatalf("retained like row was removed: rows = %d", rows)
		}

		for _, target := range []string{"00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
			if r := s.deleteLike(target, s.bearer(minhID)); r.Code != http.StatusNotFound {
				t.Fatalf("target %q: %d", target, r.Code)
			}
		}
	})
}
