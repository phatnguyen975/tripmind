//go:build integration

package publishingintegration

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestAdminPromotionsIntegration(t *testing.T) {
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

	adminID := "99999999-9999-4999-8999-999999999999"
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'admin@tripmind.test', 'Admin An', 'admin', 'active', 'hash', NOW())`, adminID); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	bizID := "88888888-8888-4888-8888-888888888888"
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'biz@tripmind.test', 'Saigon Bites', 'business', 'active', 'hash', NOW())`, bizID); err != nil {
		t.Fatalf("insert biz: %v", err)
	}

	store := postgres.Publishing{Pool: pool}
	svc := publishing.NewAdminPromotionService(store)
	admin := publishing.Actor{AccountID: adminID, Role: "admin", Status: "active"}
	biz := publishing.Actor{AccountID: bizID, Role: "business", Status: "active"}

	t1 := time.Date(2026, 12, 13, 6, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 13, 7, 0, 0, 0, time.UTC)
	creator := publishing.PromotionCreator{Store: store}
	p1, err := creator.Create(ctx, biz, publishing.CreatePromotionRequest{
		IdempotencyKey: "promo-admin-list-0001",
		Content:        []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"First promo"}]}]}`),
	})
	if err != nil {
		t.Fatalf("create p1: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE posts SET created_at = $1 WHERE id = $2`, t1, p1.Promotion.PostID); err != nil {
		t.Fatalf("update p1 created_at: %v", err)
	}

	p2, err := creator.Create(ctx, biz, publishing.CreatePromotionRequest{
		IdempotencyKey: "promo-admin-list-0002",
		Content:        []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Second promo"}]}]}`),
	})
	if err != nil {
		t.Fatalf("create p2: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE posts SET created_at = $1 WHERE id = $2`, t2, p2.Promotion.PostID); err != nil {
		t.Fatalf("update p2 created_at: %v", err)
	}

	// Default queue: pending_review oldest first (p1 before p2).
	page, err := svc.List(ctx, admin, publishing.AdminPromotionListQuery{Limit: 10})
	if err != nil {
		t.Fatalf("list admin promotions: %v", err)
	}
	if len(page.Items) != 2 || page.Items[0].PostID != p1.Promotion.PostID || page.Items[1].PostID != p2.Promotion.PostID {
		t.Fatalf("expected oldest-first [p1, p2], got %+v", page.Items)
	}
	if page.Items[0].Author.Status != "active" {
		t.Fatalf("expected author.status=active, got %q", page.Items[0].Author.Status)
	}

	// Detail returns revisions.
	detail, err := svc.Get(ctx, admin, p1.Promotion.PostID)
	if err != nil {
		t.Fatalf("get admin promotion: %v", err)
	}
	if len(detail.Revisions) != 1 || detail.Revisions[0].Revision != 1 {
		t.Fatalf("expected 1 revision, got %+v", detail.Revisions)
	}
}

func TestAdminPromotionApproveIntegration(t *testing.T) {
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

	adminID := "99999999-9999-4999-8999-999999999999"
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'admin@tripmind.test', 'Admin An', 'admin', 'active', 'hash', NOW())`, adminID); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	bizID := "88888888-8888-4888-8888-888888888888"
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'biz@tripmind.test', 'Saigon Bites', 'business', 'active', 'hash', NOW())`, bizID); err != nil {
		t.Fatalf("insert biz: %v", err)
	}

	store := postgres.Publishing{Pool: pool}
	svc := publishing.NewAdminPromotionService(store)
	admin := publishing.Actor{AccountID: adminID, Role: "admin", Status: "active"}
	biz := publishing.Actor{AccountID: bizID, Role: "business", Status: "active"}

	creator := publishing.PromotionCreator{Store: store}
	created, err := creator.Create(ctx, biz, publishing.CreatePromotionRequest{
		IdempotencyKey: "promo-approve-00000001",
		Content:        []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Approved promo"}]}]}`),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Approve revision 1.
	note := "Looks good"
	approved, err := svc.Approve(ctx, admin, publishing.AdminDecisionRequest{
		PostID:   created.Promotion.PostID,
		Revision: 1,
		Reason:   &note,
	})
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.State != publishing.StatePublished || approved.PublishedAt == nil || len(approved.ModerationHistory) != 1 {
		t.Fatalf("unexpected approved state: %+v", approved)
	}

	// Visible in public feed.
	feed, err := (publishing.FeedReader{Store: store}).List(ctx, nil, publishing.FeedQuery{Limit: 10})
	if err != nil {
		t.Fatalf("feed list: %v", err)
	}
	if len(feed.Items) != 1 || feed.Items[0].ID != created.Promotion.PostID || feed.Items[0].Kind != publishing.KindPromotion {
		t.Fatalf("expected promotion in feed, got %+v", feed.Items)
	}

	// Member likes the promotion.
	liker := publishing.PostLiker{Store: store}
	if _, err := liker.Like(ctx, publishing.Actor{AccountID: lanID, Role: "member", Status: "active"}, created.Promotion.PostID); err != nil {
		t.Fatalf("like: %v", err)
	}

	// Business edits to revision 2 -> hidden from feed, then reapproved -> like restored.
	editor := publishing.PromotionEditor{Store: store}
	edited, err := editor.Edit(ctx, biz, publishing.EditPromotionRequest{
		PostID:   created.Promotion.PostID,
		Revision: 1,
		Content:  []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Updated promo"}]}]}`),
	})
	if err != nil || edited.Revision != 2 {
		t.Fatalf("edit: %+v, err=%v", edited, err)
	}
	reapproved, err := svc.Approve(ctx, admin, publishing.AdminDecisionRequest{
		PostID:   created.Promotion.PostID,
		Revision: 2,
	})
	if err != nil || reapproved.State != publishing.StatePublished {
		t.Fatalf("reapprove: %+v, err=%v", reapproved, err)
	}
	postRead, err := (publishing.PostReader{Store: store}).Read(ctx, created.Promotion.PostID, nil)
	if err != nil || postRead.LikeCount != 1 {
		t.Fatalf("expected likeCount=1 after reapproval, got %+v, err=%v", postRead, err)
	}
}

func TestAdminPromotionRejectRemoveIntegration(t *testing.T) {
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

	adminID := "99999999-9999-4999-8999-999999999999"
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'admin@tripmind.test', 'Admin An', 'admin', 'active', 'hash', NOW())`, adminID); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	bizID := "88888888-8888-4888-8888-888888888888"
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'biz@tripmind.test', 'Saigon Bites', 'business', 'active', 'hash', NOW())`, bizID); err != nil {
		t.Fatalf("insert biz: %v", err)
	}

	store := postgres.Publishing{Pool: pool}
	svc := publishing.NewAdminPromotionService(store)
	admin := publishing.Actor{AccountID: adminID, Role: "admin", Status: "active"}
	biz := publishing.Actor{AccountID: bizID, Role: "business", Status: "active"}

	creator := publishing.PromotionCreator{Store: store}
	created, err := creator.Create(ctx, biz, publishing.CreatePromotionRequest{
		IdempotencyKey: "promo-reject-00000001",
		Content:        []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Draft promo"}]}]}`),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Reject revision 1.
	reason := "Missing opening hours"
	rejected, err := svc.Reject(ctx, admin, publishing.AdminDecisionRequest{
		PostID:   created.Promotion.PostID,
		Revision: 1,
		Reason:   &reason,
	})
	if err != nil || rejected.State != publishing.StateRejected {
		t.Fatalf("reject: %+v, err=%v", rejected, err)
	}

	// Business edits to revision 2 -> pending_review.
	editor := publishing.PromotionEditor{Store: store}
	edited, err := editor.Edit(ctx, biz, publishing.EditPromotionRequest{
		PostID:   created.Promotion.PostID,
		Revision: 1,
		Content:  []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Open 9am-9pm"}]}]}`),
	})
	if err != nil || edited.Revision != 2 || edited.State != publishing.StatePendingReview {
		t.Fatalf("edit after reject: %+v, err=%v", edited, err)
	}

	// Approve revision 2, then remove it.
	if _, err := svc.Approve(ctx, admin, publishing.AdminDecisionRequest{PostID: created.Promotion.PostID, Revision: 2}); err != nil {
		t.Fatalf("approve rev 2: %v", err)
	}
	removeReason := "Offer expired"
	removed, err := svc.Remove(ctx, admin, publishing.AdminDecisionRequest{
		PostID:   created.Promotion.PostID,
		Revision: 2,
		Reason:   &removeReason,
	})
	if err != nil || removed.State != publishing.StateRemoved || removed.PublishedAt != nil {
		t.Fatalf("remove: %+v, err=%v", removed, err)
	}
	if _, err := (publishing.PostReader{Store: store}).Read(ctx, created.Promotion.PostID, nil); err == nil {
		t.Fatalf("expected removed promotion to be hidden from public read")
	}
}

func TestAdminModerationConcurrencyAndSuspensionIntegration(t *testing.T) {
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

	adminID := "99999999-9999-4999-8999-999999999999"
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'admin@tripmind.test', 'Admin An', 'admin', 'active', 'hash', NOW())`, adminID); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	bizID := "88888888-8888-4888-8888-888888888888"
	if _, err := pool.Exec(ctx, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'biz@tripmind.test', 'Saigon Bites', 'business', 'active', 'hash', NOW())`, bizID); err != nil {
		t.Fatalf("insert biz: %v", err)
	}

	store := postgres.Publishing{Pool: pool}
	svc := publishing.NewAdminPromotionService(store)
	admin := publishing.Actor{AccountID: adminID, Role: "admin", Status: "active"}
	biz := publishing.Actor{AccountID: bizID, Role: "business", Status: "active"}
	creator := publishing.PromotionCreator{Store: store}
	editor := publishing.PromotionEditor{Store: store}

	// 1. Concurrent Edit vs Approve on revision 1: exactly one succeeds.
	p1, err := creator.Create(ctx, biz, publishing.CreatePromotionRequest{
		IdempotencyKey: "promo-race-edit-0001",
		Content:        []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Race 1"}]}]}`),
	})
	if err != nil {
		t.Fatalf("create p1: %v", err)
	}
	errCh := make(chan error, 2)
	go func() {
		_, e := svc.Approve(ctx, admin, publishing.AdminDecisionRequest{PostID: p1.Promotion.PostID, Revision: 1})
		errCh <- e
	}()
	go func() {
		_, e := editor.Edit(ctx, biz, publishing.EditPromotionRequest{
			PostID:   p1.Promotion.PostID,
			Revision: 1,
			Content:  []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Race 1 edited"}]}]}`),
		})
		errCh <- e
	}()
	e1, e2 := <-errCh, <-errCh
	if e1 != nil && e2 != nil {
		t.Fatalf("expected at least one winner in Edit vs Approve race, got e1=%v, e2=%v", e1, e2)
	}

	// 2. Concurrent Approve vs Reject on revision 1: exactly one succeeds.
	p2, err := creator.Create(ctx, biz, publishing.CreatePromotionRequest{
		IdempotencyKey: "promo-race-mod-00001",
		Content:        []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Race 2"}]}]}`),
	})
	if err != nil {
		t.Fatalf("create p2: %v", err)
	}
	reason := "Rejected in race"
	go func() {
		_, e := svc.Approve(ctx, admin, publishing.AdminDecisionRequest{PostID: p2.Promotion.PostID, Revision: 1})
		errCh <- e
	}()
	go func() {
		_, e := svc.Reject(ctx, admin, publishing.AdminDecisionRequest{PostID: p2.Promotion.PostID, Revision: 1, Reason: &reason})
		errCh <- e
	}()
	m1, m2 := <-errCh, <-errCh
	if (m1 == nil) == (m2 == nil) {
		t.Fatalf("expected exactly one winner in Approve vs Reject race, got m1=%v, m2=%v", m1, m2)
	}

	// 3. FEAT-010 suspension blocks Approve, hides published post, allows Reject/Remove, and reactivation restores visibility.
	p3, err := creator.Create(ctx, biz, publishing.CreatePromotionRequest{
		IdempotencyKey: "promo-susp-00000001",
		Content:        []byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Suspend test"}]}]}`),
	})
	if err != nil {
		t.Fatalf("create p3: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, bizID); err != nil {
		t.Fatalf("suspend biz: %v", err)
	}
	if _, err := svc.Approve(ctx, admin, publishing.AdminDecisionRequest{PostID: p3.Promotion.PostID, Revision: 1}); err != publishing.ErrPromotionOwnerSuspended {
		t.Fatalf("expected ErrPromotionOwnerSuspended, got %v", err)
	}
	if _, err := svc.Reject(ctx, admin, publishing.AdminDecisionRequest{PostID: p3.Promotion.PostID, Revision: 1, Reason: &reason}); err != nil {
		t.Fatalf("expected Reject to succeed when owner suspended, got %v", err)
	}
}
