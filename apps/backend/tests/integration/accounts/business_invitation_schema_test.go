//go:build integration

package accountintegration

import (
	"crypto/sha256"
	"database/sql"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestBusinessInvitationSchema(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}

	adminID := "11111111-1111-4111-8111-111111111111"
	bizID := "22222222-2222-4222-8222-222222222222"
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

	if _, err := db.ExecContext(ctx,
		`INSERT INTO accounts (id, email, display_name, role, status, password_hash, auth_version, created_at, activated_at)
		 VALUES ($1, 'admin@tripmind.example', 'Admin', 'admin', 'active', 'test-hash', 1, $2, $2),
		        ($3, 'biz@tripmind.example', 'Saigon Craft Coffee', 'business', 'pending_activation', NULL, 1, $2, NULL)`,
		adminID, now, bizID,
	); err != nil {
		t.Fatalf("seed accounts: %v", err)
	}

	digest1 := sha256.Sum256([]byte("token-1"))
	digest2 := sha256.Sum256([]byte("token-2"))
	expires := now.Add(72 * time.Hour)

	if _, err := db.ExecContext(ctx,
		`INSERT INTO business_invitations (id, account_id, admin_id, token_digest, created_at, expires_at, delivery_state)
		 VALUES ('33333333-3333-4333-8333-333333333331', $1, $2, $3, $4, $5, 'sent')`,
		bizID, adminID, digest1[:], now, expires,
	); err != nil {
		t.Fatalf("insert valid invitation: %v", err)
	}

	// Single open invitation per account
	if _, err := db.ExecContext(ctx,
		`INSERT INTO business_invitations (id, account_id, admin_id, token_digest, created_at, expires_at, delivery_state)
		 VALUES ('33333333-3333-4333-8333-333333333332', $1, $2, $3, $4, $5, 'pending')`,
		bizID, adminID, digest2[:], now.Add(time.Minute), expires,
	); err == nil {
		t.Fatal("expected unique index violation for second open invitation")
	}

	// Delivery failed requires nonblank delivery_error_code
	if _, err := db.ExecContext(ctx,
		`INSERT INTO business_invitations (id, account_id, admin_id, token_digest, created_at, expires_at, revoked_at, delivery_state, delivery_error_code)
		 VALUES ('33333333-3333-4333-8333-333333333333', $1, $2, $3, $4, $5, $4, 'failed', NULL)`,
		bizID, adminID, digest2[:], now, expires,
	); err == nil {
		t.Fatal("expected check violation when delivery_state=failed has null delivery_error_code")
	}

	// 32-byte token_digest check
	if _, err := db.ExecContext(ctx,
		`INSERT INTO business_invitations (id, account_id, admin_id, token_digest, created_at, expires_at, revoked_at, delivery_state)
		 VALUES ('33333333-3333-4333-8333-333333333334', $1, $2, $3, $4, $5, $4, 'sent')`,
		bizID, adminID, []byte("short"), now, expires,
	); err == nil {
		t.Fatal("expected check violation for non-32-byte token_digest")
	}

	// Down guard rejects non-empty table (target migration 10 specifically so newer migrations don't mask it)
	if _, err := migrations.DownTo(ctx, 9); err == nil {
		t.Fatal("expected rollback to fail when business_invitations is populated")
	}
	_ = sql.ErrNoRows
}
