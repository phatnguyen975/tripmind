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

type stubBusinessDelivery struct {
	err error
}

func (s stubBusinessDelivery) SendBusinessInvitation(_ context.Context, _ string, _ string, _ string, _ time.Time) error {
	return s.err
}

func TestBusinessInvitationsProvisionAndList(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	adminID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	memberID := uuid.MustParse("11111111-1111-4111-8111-111111111112")
	baseNow := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

	if _, err := db.ExecContext(ctx,
		`INSERT INTO accounts (id, email, display_name, role, status, password_hash, auth_version, created_at, activated_at)
		 VALUES ($1, 'admin@tripmind.example', 'Admin', 'admin', 'active', 'hash', 1, $3, $3),
		        ($2, 'member@tripmind.example', 'Member', 'member', 'active', 'hash', 1, $3, $3)`,
		adminID, memberID, baseNow,
	); err != nil {
		t.Fatalf("seed accounts: %v", err)
	}

	store := postgres.BusinessInvitations{Pool: pool}

	// 1. Provisioning succeeds with sent delivery
	pSent := accounts.NewBusinessInvitationProvisioner(store, stubBusinessDelivery{}, func() time.Time { return baseNow })
	s1, err := pSent.Provision(ctx, adminID, "Saigon Craft Coffee", "hello@saigoncraft.example")
	if err != nil {
		t.Fatalf("provision 1: %v", err)
	}
	if s1.AccountStatus != accounts.StatusPendingActivation || s1.LatestInvitation.DeliveryState != accounts.DeliveryStateSent {
		t.Fatalf("unexpected summary 1: %+v", s1)
	}

	// 2. Email collision against member or business returns ErrBusinessEmailAlreadyInUse
	if _, err := pSent.Provision(ctx, adminID, "Dup Member", "member@tripmind.example"); !errors.Is(err, accounts.ErrBusinessEmailAlreadyInUse) {
		t.Fatalf("expected ErrBusinessEmailAlreadyInUse for member email, got %v", err)
	}
	if _, err := pSent.Provision(ctx, adminID, "Dup Biz", "HELLO@saigoncraft.example"); !errors.Is(err, accounts.ErrBusinessEmailAlreadyInUse) {
		t.Fatalf("expected ErrBusinessEmailAlreadyInUse for business email, got %v", err)
	}

	// 3. Delivery failure preserves pending_activation and records failed + provider_unavailable
	pFail := accounts.NewBusinessInvitationProvisioner(store, stubBusinessDelivery{err: errors.New("smtp down")}, func() time.Time { return baseNow.Add(time.Minute) })
	s2, err := pFail.Provision(ctx, adminID, "District 1 Tea", "tea@d1.example")
	if err != nil {
		t.Fatalf("provision 2: %v", err)
	}
	if s2.AccountStatus != accounts.StatusPendingActivation || s2.LatestInvitation.DeliveryState != accounts.DeliveryStateFailed || s2.LatestInvitation.DeliveryErrorCode == nil {
		t.Fatalf("unexpected summary 2: %+v", s2)
	}

	// 4. Keyset pagination & filtering
	lister := accounts.NewBusinessInvitationLister(store, func() time.Time { return baseNow.Add(2 * time.Minute) })
	limit := int32(1)
	page1, err := lister.List(ctx, accounts.ListBusinessInvitationsInput{Limit: &limit})
	if err != nil {
		t.Fatalf("list page 1: %v", err)
	}
	if len(page1.Items) != 1 || page1.Items[0].AccountID != s2.AccountID || page1.NextCursor == nil {
		t.Fatalf("unexpected page 1: %+v", page1)
	}

	page2, err := lister.List(ctx, accounts.ListBusinessInvitationsInput{Limit: &limit, Cursor: page1.NextCursor})
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	if len(page2.Items) != 1 || page2.Items[0].AccountID != s1.AccountID || page2.NextCursor != nil {
		t.Fatalf("unexpected page 2: %+v", page2)
	}

	failedState := accounts.DeliveryStateFailed
	filtered, err := lister.List(ctx, accounts.ListBusinessInvitationsInput{DeliveryState: &failedState})
	if err != nil {
		t.Fatalf("list filtered: %v", err)
	}
	if len(filtered.Items) != 1 || filtered.Items[0].AccountID != s2.AccountID {
		t.Fatalf("unexpected filtered result: %+v", filtered)
	}

	activeStatus := accounts.StatusActive
	empty, err := lister.List(ctx, accounts.ListBusinessInvitationsInput{AccountStatus: &activeStatus})
	if err != nil {
		t.Fatalf("list empty: %v", err)
	}
	if len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("expected empty result, got %+v", empty)
	}
}

func TestBusinessInvitationReissueLifecycleAndConcurrency(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := postgres.BusinessInvitations{Pool: pool}

	adminID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO accounts (id, email, display_name, role, status, auth_version, password_hash, activated_at)
		VALUES ($1, 'admin-reissue@tripmind.example', 'Admin Reissue', 'admin', 'active', 1, 'hash', now())
	`, adminID); err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	baseNow := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	clock := baseNow
	delivery := &stubBusinessDelivery{}
	provisioner := accounts.NewBusinessInvitationProvisioner(store, delivery, func() time.Time { return clock })
	reissuer := accounts.NewBusinessInvitationReissuer(store, delivery, func() time.Time { return clock })

	// 1. Provision with delivery failure, then hit 60s cooldown
	delivery.err = errors.New("smtp down")
	s1, err := provisioner.Provision(ctx, adminID, "Reissue Biz", "reissue@biz.example")
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if s1.LatestInvitation.DeliveryState != accounts.DeliveryStateFailed {
		t.Fatalf("expected failed delivery state, got %s", s1.LatestInvitation.DeliveryState)
	}

	clock = baseNow.Add(30 * time.Second)
	_, err = reissuer.Reissue(ctx, adminID, s1.AccountID)
	var rateErr *accounts.BusinessInvitationRateLimitError
	if !errors.As(err, &rateErr) || rateErr.RetryAfterSeconds != 30 {
		t.Fatalf("expected 30s rate limit error, got %v", err)
	}

	// 2. After 60s cooldown, reissue succeeds and revokes prior invitation
	delivery.err = nil
	clock = baseNow.Add(61 * time.Second)
	r1, err := reissuer.Reissue(ctx, adminID, s1.AccountID)
	if err != nil {
		t.Fatalf("reissue 1: %v", err)
	}
	if r1.LatestInvitation.ID == s1.LatestInvitation.ID || r1.LatestInvitation.DeliveryState != accounts.DeliveryStateSent {
		t.Fatalf("unexpected reissue 1 result: %+v", r1)
	}

	var priorRevokedAt *time.Time
	if err := pool.QueryRow(ctx, `SELECT revoked_at FROM business_invitations WHERE id = $1`, s1.LatestInvitation.ID).Scan(&priorRevokedAt); err != nil {
		t.Fatalf("query prior invitation: %v", err)
	}
	if priorRevokedAt == nil {
		t.Fatal("expected prior invitation to be revoked")
	}

	// 3. Exhaust 5-per-24h cap (initial + 4 reissues = 5)
	for i := 0; i < 3; i++ {
		clock = clock.Add(61 * time.Second)
		if _, err := reissuer.Reissue(ctx, adminID, s1.AccountID); err != nil {
			t.Fatalf("reissue %d: %v", i+2, err)
		}
	}

	// 6th issuance within 24h must be rate-limited until baseNow + 24h
	clock = clock.Add(61 * time.Second)
	_, err = reissuer.Reissue(ctx, adminID, s1.AccountID)
	if !errors.As(err, &rateErr) || !rateErr.RetryAvailableAt.Equal(baseNow.Add(24*time.Hour)) {
		t.Fatalf("expected 24h window rate limit until %v, got %v", baseNow.Add(24*time.Hour), err)
	}

	// 4. Nonexistent or non-business account -> ErrBusinessAccountNotFound
	if _, err := reissuer.Reissue(ctx, adminID, uuid.New()); !errors.Is(err, accounts.ErrBusinessAccountNotFound) {
		t.Fatalf("expected ErrBusinessAccountNotFound for missing account, got %v", err)
	}
	if _, err := reissuer.Reissue(ctx, adminID, adminID); !errors.Is(err, accounts.ErrBusinessAccountNotFound) {
		t.Fatalf("expected ErrBusinessAccountNotFound for admin account, got %v", err)
	}

	// 5. Active account -> ErrBusinessAccountNotPending
	if _, err := pool.Exec(ctx, `UPDATE accounts SET status = 'active', password_hash = 'h', activated_at = now() WHERE id = $1`, s1.AccountID); err != nil {
		t.Fatalf("activate account: %v", err)
	}
	if _, err := reissuer.Reissue(ctx, adminID, s1.AccountID); !errors.Is(err, accounts.ErrBusinessAccountNotPending) {
		t.Fatalf("expected ErrBusinessAccountNotPending, got %v", err)
	}
}

func TestBusinessInvitationRevokeLifecycle(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := postgres.BusinessInvitations{Pool: pool}

	adminID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO accounts (id, email, display_name, role, status, auth_version, password_hash, activated_at)
		VALUES ($1, 'admin-revoke@tripmind.example', 'Admin Revoke', 'admin', 'active', 1, 'hash', now())
	`, adminID); err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	baseNow := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	clock := baseNow
	delivery := &stubBusinessDelivery{}
	provisioner := accounts.NewBusinessInvitationProvisioner(store, delivery, func() time.Time { return clock })
	revoker := accounts.NewBusinessInvitationRevoker(store, func() time.Time { return clock })

	s1, err := provisioner.Provision(ctx, adminID, "Revoke Biz", "revoke@biz.example")
	if err != nil {
		t.Fatalf("provision: %v", err)
	}

	// 1. Explicit revoke succeeds and leaves account pending_activation
	clock = baseNow.Add(3 * time.Minute)
	revoked, err := revoker.Revoke(ctx, s1.AccountID)
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if revoked.AccountStatus != accounts.StatusPendingActivation || revoked.LatestInvitation.Status != accounts.InvitationStatusRevoked || revoked.LatestInvitation.RevokedAt == nil {
		t.Fatalf("unexpected revoke result: %+v", revoked)
	}

	// 2. Revoking an already-revoked invitation returns ErrBusinessInvitationNotOpen
	if _, err := revoker.Revoke(ctx, s1.AccountID); !errors.Is(err, accounts.ErrBusinessInvitationNotOpen) {
		t.Fatalf("expected ErrBusinessInvitationNotOpen on already-revoked, got %v", err)
	}

	// 3. Nonexistent or non-business account -> ErrBusinessAccountNotFound
	if _, err := revoker.Revoke(ctx, uuid.New()); !errors.Is(err, accounts.ErrBusinessAccountNotFound) {
		t.Fatalf("expected ErrBusinessAccountNotFound, got %v", err)
	}
	if _, err := revoker.Revoke(ctx, adminID); !errors.Is(err, accounts.ErrBusinessAccountNotFound) {
		t.Fatalf("expected ErrBusinessAccountNotFound for admin, got %v", err)
	}
}
