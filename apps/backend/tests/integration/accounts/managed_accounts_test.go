//go:build integration

package accountintegration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestManagedAccountsListAndInspect(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pgxpool: %v", err)
	}
	defer pool.Close()

	adminID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	linhID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	saigonID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	namID := uuid.MustParse("44444444-4444-4444-8444-444444444444")
	base := time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC)

	if _, err := db.ExecContext(ctx,
		`INSERT INTO accounts (id, email, display_name, role, status, password_hash, auth_version, created_at, activated_at)
		 VALUES ($1, 'lan@tripmind.example', 'Admin Lan', 'admin', 'active', 'hash', 1, $5, $5),
		        ($2, 'linh@example.com', 'Linh Tran', 'member', 'active', 'hash', 1, $6, $6),
		        ($3, 'hello@saigoncraft.example', 'Saigon Craft', 'business', 'pending_activation', NULL, 1, $7, NULL),
		        ($4, 'nam@example.com', 'Nam Le', 'member', 'suspended', 'hash', 2, $8, $8)`,
		adminID, linhID, saigonID, namID,
		base, base.Add(time.Minute), base.Add(2*time.Minute), base.Add(3*time.Minute),
	); err != nil {
		t.Fatalf("seed accounts: %v", err)
	}

	// Link Google identity and active + revoked refresh grants for Linh.
	if _, err := db.ExecContext(ctx,
		`INSERT INTO account_identities (account_id, provider_key, provider_subject, linked_at)
		 VALUES ($1, 'google', 'google-sub-secret', $2)`,
		linhID, base,
	); err != nil {
		t.Fatalf("seed identity: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO refresh_grants (id, account_id, expires_at, revoked_at)
		 VALUES ('66666666-6666-4666-8666-666666666661', $1, $2, NULL),
		        ('66666666-6666-4666-8666-666666666662', $1, $2, $3)`,
		linhID, time.Now().UTC().Add(24*time.Hour), base,
	); err != nil {
		t.Fatalf("seed refresh grants: %v", err)
	}

	// Seed 52 status actions for Linh to verify 50-row cap and newest-first order.
	for i := 0; i < 52; i++ {
		action := "suspend"
		reason := any("Violation")
		if i%2 == 1 {
			action = "reactivate"
			reason = nil
		}
		if _, err := db.ExecContext(ctx,
			`INSERT INTO account_status_actions (id, account_id, admin_id, action, reason, acted_at, delivery_state)
			 VALUES ($1, $2, $3, $4, $5, $6, 'sent')`,
			uuid.New(), linhID, adminID, action, reason, base.Add(time.Duration(i)*time.Second),
		); err != nil {
			t.Fatalf("seed status action %d: %v", i, err)
		}
	}

	store := postgres.NewManagedAccountStore(pool)
	listSvc := accounts.NewManagedAccountListService(store)
	inspectSvc := accounts.NewManagedAccountInspectService(store)

	// Browse page 1 (limit 2) excludes admin and returns nextCursor.
	page1, err := listSvc.List(ctx, accounts.ListManagedAccountsInput{Limit: 2})
	if err != nil {
		t.Fatalf("list page 1: %v", err)
	}
	if len(page1.Items) != 2 || page1.Items[0].AccountID != namID || page1.Items[1].AccountID != saigonID || page1.NextCursor == nil {
		t.Fatalf("unexpected page 1: %+v", page1)
	}

	// Browse page 2 returns remaining 1 managed account and null nextCursor.
	page2, err := listSvc.List(ctx, accounts.ListManagedAccountsInput{Limit: 2, Cursor: *page1.NextCursor})
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	if len(page2.Items) != 1 || page2.Items[0].AccountID != linhID || page2.NextCursor != nil {
		t.Fatalf("unexpected page 2: %+v", page2)
	}

	// Search by keyword "Saigon" returns Saigon Craft only.
	searchRes, err := listSvc.List(ctx, accounts.ListManagedAccountsInput{Q: "Saigon", Limit: 20})
	if err != nil {
		t.Fatalf("search Saigon: %v", err)
	}
	if len(searchRes.Items) != 1 || searchRes.Items[0].AccountID != saigonID {
		t.Fatalf("unexpected search result: %+v", searchRes.Items)
	}

	// Filter by role=member & status=suspended returns Nam Le.
	filtered, err := listSvc.List(ctx, accounts.ListManagedAccountsInput{Role: "member", Status: "suspended", Limit: 20})
	if err != nil {
		t.Fatalf("filter member suspended: %v", err)
	}
	if len(filtered.Items) != 1 || filtered.Items[0].AccountID != namID {
		t.Fatalf("unexpected filtered result: %+v", filtered.Items)
	}

	// Empty result for role=business & status=active.
	emptyRes, err := listSvc.List(ctx, accounts.ListManagedAccountsInput{Role: "business", Status: "active", Limit: 20})
	if err != nil {
		t.Fatalf("filter empty: %v", err)
	}
	if len(emptyRes.Items) != 0 || emptyRes.NextCursor != nil {
		t.Fatalf("expected empty result, got %+v", emptyRes)
	}

	// Inspect Linh returns signInMethods, activeSessionCount=1, and 50 newest statusHistory rows.
	detail, err := inspectSvc.Get(ctx, linhID)
	if err != nil {
		t.Fatalf("inspect linh: %v", err)
	}
	if !detail.SignInMethods.HasLocalPassword || len(detail.SignInMethods.LinkedProviders) != 1 || detail.SignInMethods.LinkedProviders[0] != "google" {
		t.Fatalf("unexpected signInMethods: %+v", detail.SignInMethods)
	}
	if detail.ActiveSessionCount != 1 {
		t.Fatalf("expected activeSessionCount=1, got %d", detail.ActiveSessionCount)
	}
	if len(detail.StatusHistory) != 50 {
		t.Fatalf("expected 50 statusHistory rows, got %d", len(detail.StatusHistory))
	}
	if !detail.StatusHistory[0].ActedAt.After(detail.StatusHistory[49].ActedAt) {
		t.Fatal("expected statusHistory ordered newest first")
	}

	// Inspecting an admin account returns ErrManagedAccountNotFound.
	if _, err := inspectSvc.Get(ctx, adminID); !errors.Is(err, accounts.ErrManagedAccountNotFound) {
		t.Fatalf("expected ErrManagedAccountNotFound for admin, got %v", err)
	}
}

type fakeAccountStatusDelivery struct {
	err error
}

func (f fakeAccountStatusDelivery) SendAccountSuspended(_ context.Context, _, _, _ string) error {
	return f.err
}

func (f fakeAccountStatusDelivery) SendAccountReactivated(_ context.Context, _, _ string, _ *string) error {
	return f.err
}

func TestManagedAccountSuspendIntegration(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pgxpool: %v", err)
	}
	defer pool.Close()
	store := postgres.NewManagedAccountStore(pool)
	now := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)

	adminID := uuid.New()
	memberID := uuid.New()
	pendingBizID := uuid.New()

	_, err = pool.Exec(ctx, `
		INSERT INTO accounts (id, email, display_name, role, status, password_hash, interest_tags, created_at, activated_at)
		VALUES
			($1, 'admin.suspend@tripmind.example', 'Admin Suspend', 'admin', 'active', 'hash', '{}', $4, $4),
			($2, 'member.suspend@example.com', 'Member Suspend', 'member', 'active', 'hash', ARRAY['food','culture'], $4, $4),
			($3, 'biz.suspend@example.com', 'Pending Biz', 'business', 'pending_activation', NULL, '{}', $4, NULL)
	`, adminID, memberID, pendingBizID, now)
	if err != nil {
		t.Fatalf("seed accounts: %v", err)
	}

	grantID := uuid.New()
	inviteID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO refresh_grants (id, account_id, expires_at) VALUES ($1, $2, $3);
	`, grantID, memberID, now.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("seed refresh_grants: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO business_invitations (id, account_id, admin_id, token_digest, created_at, expires_at, delivery_state)
		VALUES ($1, $2, $3, decode(repeat('ab', 32), 'hex'), $4, $5, 'sent')
	`, inviteID, pendingBizID, adminID, now, now.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("seed business_invitations: %v", err)
	}

	svc := accounts.NewManagedAccountSuspendService(store, fakeAccountStatusDelivery{})

	// 1. Suspend active member: revokes refresh_grants, increments auth_version, retains interest_tags.
	detail, err := svc.Suspend(ctx, accounts.SuspendManagedAccountInput{
		AccountID: memberID,
		AdminID:   adminID,
		Reason:    "Repeated spam",
	})
	if err != nil {
		t.Fatalf("suspend member: %v", err)
	}
	if detail.Status != accounts.StatusSuspended || detail.ActiveSessionCount != 0 || detail.StatusHistory[0].DeliveryState != accounts.DeliveryStateSent {
		t.Fatalf("unexpected suspend detail: %+v", detail)
	}
	var authVersion int
	var tags []string
	if err := pool.QueryRow(ctx, `SELECT auth_version, interest_tags FROM accounts WHERE id = $1`, memberID).Scan(&authVersion, &tags); err != nil {
		t.Fatalf("query retained member: %v", err)
	}
	if authVersion != 2 || len(tags) != 2 {
		t.Fatalf("expected auth_version=2 and retained interest_tags, got auth_version=%d tags=%v", authVersion, tags)
	}

	// 2. Concurrent/duplicate suspend returns ErrAccountAlreadySuspended.
	if _, err := svc.Suspend(ctx, accounts.SuspendManagedAccountInput{
		AccountID: memberID,
		AdminID:   adminID,
		Reason:    "Duplicate",
	}); !errors.Is(err, accounts.ErrAccountAlreadySuspended) {
		t.Fatalf("expected ErrAccountAlreadySuspended, got %v", err)
	}

	// 3. Suspend pending business with failing email: revokes invitation, keeps activated_at NULL, records failed delivery.
	failSvc := accounts.NewManagedAccountSuspendService(store, fakeAccountStatusDelivery{err: errors.New("smtp down")})
	bizDetail, err := failSvc.Suspend(ctx, accounts.SuspendManagedAccountInput{
		AccountID: pendingBizID,
		AdminID:   adminID,
		Reason:    "Unverified business",
	})
	if err != nil {
		t.Fatalf("suspend pending business: %v", err)
	}
	if bizDetail.ActivatedAt != nil || bizDetail.StatusHistory[0].DeliveryState != accounts.DeliveryStateFailed {
		t.Fatalf("unexpected pending biz suspend detail: %+v", bizDetail)
	}
	var revokedAt *time.Time
	if err := pool.QueryRow(ctx, `SELECT revoked_at FROM business_invitations WHERE id = $1`, inviteID).Scan(&revokedAt); err != nil || revokedAt == nil {
		t.Fatalf("expected revoked_at set on business_invitations, got %v (err=%v)", revokedAt, err)
	}
}

func TestManagedAccountReactivateIntegration(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pgxpool: %v", err)
	}
	defer pool.Close()
	store := postgres.NewManagedAccountStore(pool)
	now := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)

	adminID := uuid.New()
	memberID := uuid.New()
	pendingBizID := uuid.New()

	_, err = pool.Exec(ctx, `
		INSERT INTO accounts (id, email, display_name, role, status, password_hash, created_at, activated_at)
		VALUES
			($1, 'admin.react@tripmind.example', 'Admin React', 'admin', 'active', 'hash', $4, $4),
			($2, 'member.react@example.com', 'Member React', 'member', 'suspended', 'hash', $4, $4),
			($3, 'biz.react@example.com', 'Pending Biz React', 'business', 'suspended', NULL, $4, NULL)
	`, adminID, memberID, pendingBizID, now)
	if err != nil {
		t.Fatalf("seed accounts: %v", err)
	}

	svc := accounts.NewManagedAccountReactivateService(store, fakeAccountStatusDelivery{})

	// 1. Reactivate previously activated member -> active.
	note := "Appeal approved"
	memberDetail, err := svc.Reactivate(ctx, accounts.ReactivateManagedAccountInput{
		AccountID: memberID,
		AdminID:   adminID,
		Reason:    &note,
	})
	if err != nil {
		t.Fatalf("reactivate member: %v", err)
	}
	if memberDetail.Status != accounts.StatusActive || memberDetail.StatusHistory[0].DeliveryState != accounts.DeliveryStateSent {
		t.Fatalf("unexpected member reactivate detail: %+v", memberDetail)
	}

	// 2. Reactivating non-suspended member -> ErrAccountNotSuspended.
	if _, err := svc.Reactivate(ctx, accounts.ReactivateManagedAccountInput{
		AccountID: memberID,
		AdminID:   adminID,
	}); !errors.Is(err, accounts.ErrAccountNotSuspended) {
		t.Fatalf("expected ErrAccountNotSuspended, got %v", err)
	}

	// 3. Reactivate unactivated business without reason -> pending_activation with NULL reason.
	bizDetail, err := svc.Reactivate(ctx, accounts.ReactivateManagedAccountInput{
		AccountID: pendingBizID,
		AdminID:   adminID,
	})
	if err != nil {
		t.Fatalf("reactivate pending business: %v", err)
	}
	if bizDetail.Status != accounts.StatusPendingActivation || bizDetail.ActivatedAt != nil || bizDetail.StatusHistory[0].Reason != nil {
		t.Fatalf("unexpected pending biz reactivate detail: %+v", bizDetail)
	}
}
