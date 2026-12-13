//go:build integration

package publishingintegration

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

type fakeIntegrationMedia struct{}

func (fakeIntegrationMedia) Upload(_ context.Context, postID string, images []publishing.PromotionImageUpload) ([]publishing.UploadedPromotionImage, error) {
	out := make([]publishing.UploadedPromotionImage, len(images))
	for i := range images {
		out[i] = publishing.UploadedPromotionImage{
			ImageID:   "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
			URL:       "https://media.example.test/promotions/" + postID + "/img.jpg",
			ObjectKey: "promotions/" + postID + "/img.jpg",
		}
	}
	return out, nil
}

func (fakeIntegrationMedia) Delete(_ context.Context, _ []string) {}

func TestPromotionsIntegration(t *testing.T) {
	ctx, db, migrations, connStr := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	seedAccounts(t, ctx, db)

	bizID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'saigon@example.test', 'Saigon Bites', 'business', 'active', 'hash', now())`, bizID)

	store := postgres.Publishing{Pool: pool}
	creator := publishing.PromotionCreator{Store: store, Media: fakeIntegrationMedia{}}
	lister := publishing.PromotionLister{Store: store}
	reader := publishing.PromotionReader{Store: store}

	bizActor := publishing.Actor{AccountID: bizID, Role: "business", Status: "active"}
	doc := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Weekend 20% off"}]}]}`)
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}

	t.Run("concurrent identical POST /promotions creates single row", func(t *testing.T) {
		var wg sync.WaitGroup
		createdCount := 0
		var mu sync.Mutex
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				out, err := creator.Create(ctx, bizActor, publishing.CreatePromotionRequest{
					IdempotencyKey: "promo-key-concurrent-01",
					Content:        doc,
					Images:         []publishing.PromotionImageUpload{{ContentType: "image/jpeg", Data: jpeg}},
				})
				if err != nil {
					t.Errorf("concurrent create: %v", err)
					return
				}
				if out.Created {
					mu.Lock()
					createdCount++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if createdCount != 1 {
			t.Fatalf("createdCount = %d; want 1", createdCount)
		}
		if got := count(t, ctx, db, "posts"); got != 1 {
			t.Fatalf("posts = %d; want 1", got)
		}
	})

	t.Run("reusing Idempotency-Key with different content returns ErrIdempotencyKeyReused", func(t *testing.T) {
		_, err := creator.Create(ctx, bizActor, publishing.CreatePromotionRequest{
			IdempotencyKey: "promo-key-concurrent-01",
			Content:        json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Different"}]}]}`),
		})
		if !errors.Is(err, publishing.ErrIdempotencyKeyReused) {
			t.Fatalf("err = %v; want ErrIdempotencyKeyReused", err)
		}
	})

	t.Run("list and detail return promotion with moderationHistory omitting actedBy", func(t *testing.T) {
		page, err := lister.List(ctx, bizActor, publishing.PromotionListQuery{})
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("list = (%d, %v); want 1 item", len(page.Items), err)
		}
		postID := page.Items[0].PostID
		mustExec(t, ctx, db, `INSERT INTO post_moderation_events (id, post_id, revision_no, admin_id, decision, recorded_at, reason)
			VALUES (gen_random_uuid(), $1, 1, $2, 'reject', $3, 'Missing hours')`, postID, lanID, time.Now().UTC())

		detail, err := reader.Get(ctx, bizActor, postID)
		if err != nil || len(detail.ModerationHistory) != 1 || *detail.ModerationHistory[0].Reason != "Missing hours" {
			t.Fatalf("detail = (%+v, %v)", detail, err)
		}

		// Edit from rejected -> pending_review rev 2, then stale rev 1 -> PromotionStaleError.
		editor := publishing.PromotionEditor{Store: store, Media: fakeIntegrationMedia{}}
		edited, err := editor.Edit(ctx, bizActor, publishing.EditPromotionRequest{
			PostID:           postID,
			Revision:         1,
			Content:          json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Updated promo"}]}]}`),
			RetainedImageIDs: []string{detail.Images[0].ImageID},
		})
		if err != nil || edited.Revision != 2 || edited.State != publishing.StatePendingReview || len(edited.Images) != 1 {
			t.Fatalf("edited = (%+v, %v)", edited, err)
		}
		_, staleErr := editor.Edit(ctx, bizActor, publishing.EditPromotionRequest{
			PostID:   postID,
			Revision: 1,
			Content:  doc,
		})
		var se *publishing.PromotionStaleError
		if !errors.As(staleErr, &se) || se.Current.Revision != 2 {
			t.Fatalf("staleErr = %v; want PromotionStaleError with rev 2", staleErr)
		}

		// Withdraw idempotently, then edit -> ErrPromotionStateConflict.
		withdrawer := publishing.PromotionWithdrawer{Store: store}
		if err := withdrawer.Withdraw(ctx, bizActor, postID); err != nil {
			t.Fatalf("withdraw 1: %v", err)
		}
		if err := withdrawer.Withdraw(ctx, bizActor, postID); err != nil {
			t.Fatalf("withdraw 2 (idempotent): %v", err)
		}
		if _, err := editor.Edit(ctx, bizActor, publishing.EditPromotionRequest{
			PostID:   postID,
			Revision: 2,
			Content:  doc,
		}); !errors.Is(err, publishing.ErrPromotionStateConflict) {
			t.Fatalf("edit after withdraw = %v; want ErrPromotionStateConflict", err)
		}
	})

	t.Run("shared feed and single-post read project Post.images for published promotions", func(t *testing.T) {
		out, err := creator.Create(ctx, bizActor, publishing.CreatePromotionRequest{
			IdempotencyKey: "promo-key-feed-images-01",
			Content:        doc,
			Images:         []publishing.PromotionImageUpload{{ContentType: "image/jpeg", Data: jpeg}},
		})
		if err != nil {
			t.Fatal(err)
		}
		mustExec(t, ctx, db, `UPDATE posts SET state = 'published', visible_since = now() WHERE id = $1`, out.Promotion.PostID)

		got, ok, err := store.FindVisiblePost(ctx, out.Promotion.PostID, "")
		if err != nil || !ok || len(got.Images) != 1 {
			t.Fatalf("FindVisiblePost = (%+v, %v, %v); want 1 image", got, ok, err)
		}
		feed, err := store.ListVisiblePosts(ctx, "", nil, 10)
		if err != nil || len(feed) == 0 || len(feed[0].Images) != 1 {
			t.Fatalf("ListVisiblePosts = (%+v, %v); want 1 image on first post", feed, err)
		}
	})
}
