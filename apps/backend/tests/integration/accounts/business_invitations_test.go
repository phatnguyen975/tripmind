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
