//go:build integration

package accountintegration

import (
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func TestAccountStatusActionSchema(t *testing.T) {
	ctx, db, migrations, _ := integrationtest.Postgres(t)
	if _, err := migrations.UpTo(ctx, 10); err != nil {
		t.Fatalf("migrate up to 00010: %v", err)
	}

	adminID := "11111111-1111-4111-8111-111111111111"
	memberID := "22222222-2222-4222-8222-222222222222"
	now := time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC)

	if _, err := db.ExecContext(ctx,
		`INSERT INTO accounts (id, email, display_name, role, status, password_hash, auth_version, created_at, activated_at)
		 VALUES ($1, 'admin@tripmind.example', 'Admin', 'admin', 'active', 'test-hash', 1, $2, $2),
		        ($3, 'member@tripmind.example', 'Linh Tran', 'member', 'active', 'test-hash', 1, $2, $2)`,
		adminID, now, memberID,
	); err != nil {
		t.Fatalf("seed accounts at 00010: %v", err)
	}

	if _, err := migrations.Up(ctx); err != nil {
		t.Fatalf("migrate up to latest: %v", err)
	}

	// Valid suspend action with mandatory reason and pending delivery_state.
	if _, err := db.ExecContext(ctx,
		`INSERT INTO account_status_actions (id, account_id, admin_id, action, reason, acted_at, delivery_state)
		 VALUES ('33333333-3333-4333-8333-333333333331', $1, $2, 'suspend', 'Repeated spam reports', $3, 'pending')`,
		memberID, adminID, now,
	); err != nil {
		t.Fatalf("insert valid suspend action: %v", err)
	}

	// Valid reactivate action with NULL reason and failed delivery_state + error code.
	if _, err := db.ExecContext(ctx,
		`INSERT INTO account_status_actions (id, account_id, admin_id, action, reason, acted_at, delivery_state, delivery_error_code)
		 VALUES ('33333333-3333-4333-8333-333333333332', $1, $2, 'reactivate', NULL, $3, 'failed', 'provider_unavailable')`,
		memberID, adminID, now.Add(time.Minute),
	); err != nil {
		t.Fatalf("insert valid reactivate action: %v", err)
	}

	// Suspend requires nonblank reason.
	if _, err := db.ExecContext(ctx,
		`INSERT INTO account_status_actions (id, account_id, admin_id, action, reason, acted_at, delivery_state)
		 VALUES ('33333333-3333-4333-8333-333333333333', $1, $2, 'suspend', '   ', $3, 'sent')`,
		memberID, adminID, now,
	); err == nil {
		t.Fatal("expected check violation for blank suspend reason")
	}

	// Reason longer than 500 chars is rejected.
	longReason := make([]byte, 501)
	for i := range longReason {
		longReason[i] = 'a'
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO account_status_actions (id, account_id, admin_id, action, reason, acted_at, delivery_state)
		 VALUES ('33333333-3333-4333-8333-333333333334', $1, $2, 'reactivate', $3, $4, 'sent')`,
		memberID, adminID, string(longReason), now,
	); err == nil {
		t.Fatal("expected check violation for 501-char reason")
	}

	// delivery_state = 'failed' requires nonblank delivery_error_code.
	if _, err := db.ExecContext(ctx,
		`INSERT INTO account_status_actions (id, account_id, admin_id, action, reason, acted_at, delivery_state, delivery_error_code)
		 VALUES ('33333333-3333-4333-8333-333333333335', $1, $2, 'suspend', 'Violation', $3, 'failed', NULL)`,
		memberID, adminID, now,
	); err == nil {
		t.Fatal("expected check violation when delivery_state=failed has null delivery_error_code")
	}

	// delivery_state <> 'failed' requires NULL delivery_error_code.
	if _, err := db.ExecContext(ctx,
		`INSERT INTO account_status_actions (id, account_id, admin_id, action, reason, acted_at, delivery_state, delivery_error_code)
		 VALUES ('33333333-3333-4333-8333-333333333336', $1, $2, 'suspend', 'Violation', $3, 'sent', 'err')`,
		memberID, adminID, now,
	); err == nil {
		t.Fatal("expected check violation when delivery_state=sent has non-null delivery_error_code")
	}

	// Verify targeted indexes exist.
	for _, idxName := range []string{"accounts_managed_created_idx", "account_status_actions_account_acted_idx"} {
		var exists bool
		if err := db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1)`,
			idxName,
		).Scan(&exists); err != nil {
			t.Fatalf("check index %s: %v", idxName, err)
		}
		if !exists {
			t.Fatalf("expected index %s to exist", idxName)
		}
	}
}
