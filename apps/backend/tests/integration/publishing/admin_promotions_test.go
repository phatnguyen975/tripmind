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
