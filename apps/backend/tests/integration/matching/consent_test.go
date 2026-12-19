//go:build integration

package matchingintegration

import (
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// TestMatchingConsentPostgres covers FEAT-015-T01.2 (AC-001..AC-004, NFR-001):
// consent requires interests, repeated/concurrent opt-in preserves original optedInAt,
// opt-out clears consent without touching blocks/reports, and clearing interests or
// suspending an account retains matching_opted_in_at.
func TestMatchingConsentPostgres(t *testing.T) {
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
	// Make anID active with no interest tags to test AC-002 and AC-004.
	mustExec(t, ctx, db, `UPDATE accounts SET status = 'active', matching_opted_in_at = NULL WHERE id = $1`, anID)

	store := postgres.Matching{Pool: pool}
	svc := matching.ConsentService{Store: store}

	t.Run("opt-in without interests is rejected", func(t *testing.T) {
		an := matching.Actor{AccountID: anID, Role: "member", Status: "active"}
		if _, err := svc.OptIn(ctx, an); !errors.Is(err, matching.ErrInterestsRequired) {
			t.Fatalf("got err %v; want ErrInterestsRequired", err)
		}
		got, err := svc.Get(ctx, an)
		if err != nil {
			t.Fatal(err)
		}
		if got.OptedIn || got.OptedInAt != nil || got.HasInterests {
			t.Fatalf("expected opted out with no interests, got %+v", got)
		}
	})

	t.Run("concurrent and repeated opt-in preserves original optedInAt", func(t *testing.T) {
		minh := matching.Actor{AccountID: minhID, Role: "member", Status: "active"}
		const n = 5
		results := make([]matching.ConsentState, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				results[idx], errs[idx] = svc.OptIn(ctx, minh)
			}(i)
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("goroutine %d failed: %v", i, err)
			}
			if !results[i].OptedIn || results[i].OptedInAt == nil {
				t.Fatalf("goroutine %d returned invalid state: %+v", i, results[i])
			}
			if !results[i].OptedInAt.Equal(*results[0].OptedInAt) {
				t.Fatalf("goroutine %d optedInAt %v != %v", i, results[i].OptedInAt, results[0].OptedInAt)
			}
		}

		again, err := svc.OptIn(ctx, minh)
		if err != nil {
			t.Fatal(err)
		}
		if !again.OptedInAt.Equal(*results[0].OptedInAt) {
			t.Fatalf("repeated OptIn changed optedInAt: %v -> %v", results[0].OptedInAt, again.OptedInAt)
		}
	})

	t.Run("opt-out is idempotent and retains blocks", func(t *testing.T) {
		linh := matching.Actor{AccountID: linhID, Role: "member", Status: "active"}
		if err := tryInsertBlock(ctx, db, linhID, minhID); err != nil {
			t.Fatal(err)
		}
		out1, err := svc.OptOut(ctx, linh)
		if err != nil {
			t.Fatal(err)
		}
		out2, err := svc.OptOut(ctx, linh)
		if err != nil {
			t.Fatal(err)
		}
		if out1.OptedIn || out2.OptedIn || out1.OptedInAt != nil || out2.OptedInAt != nil {
			t.Fatalf("expected opted out, got %+v / %+v", out1, out2)
		}
		if got := rowCount(t, ctx, db, "member_blocks"); got != 1 {
			t.Fatalf("member_blocks count = %d; want 1 retained after opt-out", got)
		}
	})

	t.Run("consent retained across cleared interests and suspension", func(t *testing.T) {
		minh := matching.Actor{AccountID: minhID, Role: "member", Status: "active"}
		before, err := svc.Get(ctx, minh)
		if err != nil {
			t.Fatal(err)
		}
		if !before.OptedIn || before.OptedInAt == nil {
			t.Fatalf("expected minh opted in, got %+v", before)
		}

		// Clear interests: consent stays, hasInterests becomes false.
		mustExec(t, ctx, db, `UPDATE accounts SET interest_tags = '{}' WHERE id = $1`, minhID)
		afterClear, err := svc.Get(ctx, minh)
		if err != nil {
			t.Fatal(err)
		}
		if !afterClear.OptedIn || afterClear.HasInterests || !afterClear.OptedInAt.Equal(*before.OptedInAt) {
			t.Fatalf("unexpected state after clearing interests: %+v", afterClear)
		}

		// Restore interests, suspend, then reactivate: consent stays intact.
		mustExec(t, ctx, db, `UPDATE accounts SET interest_tags = ARRAY['museums'], status = 'suspended' WHERE id = $1`, minhID)
		mustExec(t, ctx, db, `UPDATE accounts SET status = 'active' WHERE id = $1`, minhID)
		afterReactivate, err := svc.Get(ctx, minh)
		if err != nil {
			t.Fatal(err)
		}
		if !afterReactivate.OptedIn || !afterReactivate.OptedInAt.Equal(*before.OptedInAt) {
			t.Fatalf("unexpected state after reactivation: %+v", afterReactivate)
		}
	})
}
