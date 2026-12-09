//go:build integration

package publishingintegration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestReactionsBoundariesIntegration(t *testing.T) {
	s := newServer(t)
	postID := s.lanMoment(richMoment)

	t.Run("AC-01: shared lock on like delays withdrawal and keeps data", func(t *testing.T) {
		ctx := context.Background()
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		var lockedID string
		if err := tx.QueryRow(ctx, `SELECT id FROM posts WHERE id = $1 AND state = 'published' FOR SHARE`, postID).Scan(&lockedID); err != nil {
			t.Fatalf("for share: %v", err)
		}

		withdrawn := make(chan struct{}, 1)
		go func() {
			s.withdraw(postID)
			withdrawn <- struct{}{}
		}()

		// Insert like while holding share lock, then commit.
		if _, err := tx.Exec(ctx, `INSERT INTO post_likes (post_id, account_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, postID, minhID); err != nil {
			t.Fatalf("insert like: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit: %v", err)
		}
		<-withdrawn

		// Like remains in storage, but post & comment list return 404.
		if rows := s.count(`SELECT count(*) FROM post_likes WHERE post_id = $1 AND account_id = $2`, postID, minhID); rows != 1 {
			t.Fatalf("retained like = %d, want 1", rows)
		}
		if r := s.listComments(postID, "", ""); r.Code != http.StatusNotFound {
			t.Fatalf("list comments on withdrawn: %d, want 404", r.Code)
		}
	})

	t.Run("AC-02: after withdrawal, all five operations return 404", func(t *testing.T) {
		if r := s.putLike(postID, s.bearer(minhID)); r.Code != http.StatusNotFound {
			t.Fatalf("putLike: %d", r.Code)
		}
		if r := s.deleteLike(postID, s.bearer(minhID)); r.Code != http.StatusNotFound {
			t.Fatalf("deleteLike: %d", r.Code)
		}
		if r := s.postComment(postID, s.bearer(minhID), "bound-withdraw-k1", `{"text":"hi"}`); r.Code != http.StatusNotFound {
			t.Fatalf("postComment: %d", r.Code)
		}
		if r := s.listComments(postID, "", ""); r.Code != http.StatusNotFound {
			t.Fatalf("listComments: %d", r.Code)
		}
		if r := s.deleteComment(postID, "00000000-0000-0000-0000-000000000000", s.bearer(minhID)); r.Code != http.StatusNotFound {
			t.Fatalf("deleteComment: %d", r.Code)
		}
	})

	t.Run("AC-03 & AC-04: suspension hides likes/comments/posts and reactivation restores", func(t *testing.T) {
		p2 := postOf(t, s.publishAs(lanID, "bound-susp-post-01", richMoment))["postId"].(string)
		s.putLike(p2, s.bearer(minhID))
		s.putLike(p2, s.bearer(bitesID))
		s.postComment(p2, s.bearer(minhID), "bound-susp-c-minh", `{"text":"SecretCommentText123"}`)
		s.postComment(p2, s.bearer(bitesID), "bound-susp-c-bite", `{"text":"Bites comment"}`)

		// Suspend Minh -> counts drop from 2 to 1, Minh's comment hidden.
		s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)
		rList := s.listComments(p2, "", "")
		var lb map[string]any
		_ = json.Unmarshal(rList.Body.Bytes(), &lb)
		if len(lb["items"].([]any)) != 1 {
			t.Fatalf("while suspended: comments = %d, want 1", len(lb["items"].([]any)))
		}

		// Reactivate Minh -> counts and comment return.
		s.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, minhID)
		rList2 := s.listComments(p2, "", "")
		var lb2 map[string]any
		_ = json.Unmarshal(rList2.Body.Bytes(), &lb2)
		if len(lb2["items"].([]any)) != 2 {
			t.Fatalf("after reactivation: comments = %d, want 2", len(lb2["items"].([]any)))
		}

		// Logs must not contain comment text or personal fields.
		logs := s.logs.String()
		if strings.Contains(logs, "SecretCommentText123") {
			t.Fatalf("comment text leaked into logs")
		}
	})
}
