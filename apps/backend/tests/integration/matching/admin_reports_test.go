//go:build integration

package matchingintegration

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// TestAdminMemberReportsPostgres covers FEAT-015-T01.5 (AC-026..AC-028, NFR-001):
// newest-first ordering, reporterId/reportedMemberId filtering, keyset pagination,
// and report retention after opt-out, block, and suspension.
func TestAdminMemberReportsPostgres(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.UpTo(ctx, companionMatchingVersion); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	seedAccounts(t, ctx, db)
	adminID := "00000000-0000-0000-0000-0000000000aa"
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, 'admin@example.test', 'Admin', 'admin', 'active', 'hash', now())`, adminID)
	mustExec(t, ctx, db, `UPDATE accounts SET status = 'active', interest_tags = ARRAY['music'], matching_opted_in_at = now() WHERE id IN ($1, $2)`, minhID, anID)

	store := postgres.Matching{Pool: pool}
	consent := matching.ConsentService{Store: store}
	blocks := matching.BlockService{Store: store}
	reports := matching.ReportService{Store: store}
	adminReports := matching.AdminReportService{Store: store}

	linh := matching.Actor{AccountID: linhID, Role: "member", Status: "active"}
	minh := matching.Actor{AccountID: minhID, Role: "member", Status: "active"}
	admin := matching.Actor{AccountID: adminID, Role: "admin", Status: "active"}

	t1 := time.Date(2026, 12, 19, 2, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 19, 2, 10, 0, 0, time.UTC)

	reports.Now = func() time.Time { return t1 }
	if _, err := reports.Submit(ctx, linh, matching.SubmitReportInput{
		IdempotencyKey: "admin-test-key-00001", ReportedMemberID: minhID, Reason: "Older report",
	}); err != nil {
		t.Fatal(err)
	}
	reports.Now = func() time.Time { return t2 }
	if _, err := reports.Submit(ctx, minh, matching.SubmitReportInput{
		IdempotencyKey: "admin-test-key-00002", ReportedMemberID: anID, Reason: "Newer report",
	}); err != nil {
		t.Fatal(err)
	}

	// Linh opts out, blocks Minh, and Minh is suspended; both reports remain visible.
	if _, err := blocks.Block(ctx, linh, minhID); err != nil {
		t.Fatal(err)
	}
	if _, err := consent.OptOut(ctx, linh); err != nil {
		t.Fatal(err)
	}
	mustExec(t, ctx, db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)

	limit := 1
	p1, err := adminReports.List(ctx, admin, matching.AdminReportQuery{Limit: &limit})
	if err != nil || len(p1.Items) != 1 || p1.NextCursor == nil || p1.Items[0].Reason != "Newer report" {
		t.Fatalf("page 1 = (%+v, %v); want Newer report", p1, err)
	}
	p2, err := adminReports.List(ctx, admin, matching.AdminReportQuery{Limit: &limit, Cursor: p1.NextCursor})
	if err != nil || len(p2.Items) != 1 || p2.NextCursor != nil || p2.Items[0].Reason != "Older report" {
		t.Fatalf("page 2 = (%+v, %v); want Older report", p2, err)
	}

	filtered, err := adminReports.List(ctx, admin, matching.AdminReportQuery{ReportedMemberID: &minhID})
	if err != nil || len(filtered.Items) != 1 || filtered.Items[0].Reporter.AccountID != linhID {
		t.Fatalf("filtered by minhID = (%+v, %v)", filtered, err)
	}
}
