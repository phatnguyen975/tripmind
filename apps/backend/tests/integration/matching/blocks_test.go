//go:build integration

package matchingintegration

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// TestMatchingBlocksPostgres covers FEAT-015-T01.3 (AC-018..AC-022, NFR-001):
// concurrent duplicate blocks, non-disclosure of unknown vs business targets,
// unidirectional unblock, pagination, and block retention across opt-out/opt-in.
func TestMatchingBlocksPostgres(t *testing.T) {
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
	mustExec(t, ctx, db, `UPDATE accounts SET status = 'active', interest_tags = ARRAY['music'], matching_opted_in_at = now() WHERE id IN ($1, $2)`, minhID, anID)

	store := postgres.Matching{Pool: pool}
	consent := matching.ConsentService{Store: store}
	blocks := matching.BlockService{
		Store: store,
		Now:   func() time.Time { return time.Date(2026, 12, 19, 3, 0, 0, 0, time.UTC) },
	}

	linh := matching.Actor{AccountID: linhID, Role: "member", Status: "active"}
	minh := matching.Actor{AccountID: minhID, Role: "member", Status: "active"}

	t.Run("unknown and business targets return identical ErrMemberNotFound", func(t *testing.T) {
		unknownErr := error(nil)
		_, unknownErr = blocks.Block(ctx, linh, "00000000-0000-0000-0000-00000000ffff")
		_, bizErr := blocks.Block(ctx, linh, businessID)
		if !errors.Is(unknownErr, matching.ErrMemberNotFound) || !errors.Is(bizErr, matching.ErrMemberNotFound) {
			t.Fatalf("unknownErr=%v bizErr=%v; both want ErrMemberNotFound", unknownErr, bizErr)
		}
	})

	t.Run("concurrent duplicate blocks create one row and return Created once", func(t *testing.T) {
		const n = 4
		results := make([]matching.BlockResult, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				results[idx], errs[idx] = blocks.Block(ctx, linh, minhID)
			}(i)
		}
		wg.Wait()

		createdCount := 0
		for i, err := range errs {
			if err != nil {
				t.Fatalf("goroutine %d failed: %v", i, err)
			}
			if results[i].Created {
				createdCount++
			}
		}
		if createdCount != 1 {
			t.Fatalf("createdCount = %d; want 1", createdCount)
		}
	})

	t.Run("blocks stay private and persist across opt-out and opt-in", func(t *testing.T) {
		// Minh has not blocked Linh, so Minh's block list is empty.
		minhList, err := blocks.List(ctx, minh, matching.ListBlocksQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if len(minhList.Items) != 0 {
			t.Fatalf("minh block list = %d; want 0", len(minhList.Items))
		}

		// Linh opts out then back in; block on Minh remains.
		if _, err := consent.OptOut(ctx, linh); err != nil {
			t.Fatal(err)
		}
		if _, err := blocks.List(ctx, linh, matching.ListBlocksQuery{}); !errors.Is(err, matching.ErrConsentRequired) {
			t.Fatalf("list while opted out err = %v; want ErrConsentRequired", err)
		}
		if _, err := consent.OptIn(ctx, linh); err != nil {
			t.Fatal(err)
		}
		linhList, err := blocks.List(ctx, linh, matching.ListBlocksQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if len(linhList.Items) != 1 || linhList.Items[0].MemberID != minhID {
			t.Fatalf("linh block list after opt-in = %+v; want [%s]", linhList.Items, minhID)
		}
	})

	t.Run("pagination and idempotent unblock", func(t *testing.T) {
		blocks.Now = func() time.Time { return time.Date(2026, 12, 19, 3, 5, 0, 0, time.UTC) }
		if _, err := blocks.Block(ctx, linh, anID); err != nil {
			t.Fatal(err)
		}
		limit := 1
		p1, err := blocks.List(ctx, linh, matching.ListBlocksQuery{Limit: &limit})
		if err != nil || len(p1.Items) != 1 || p1.NextCursor == nil || p1.Items[0].MemberID != anID {
			t.Fatalf("page 1 = (%+v, %v); want anID with NextCursor", p1, err)
		}
		p2, err := blocks.List(ctx, linh, matching.ListBlocksQuery{Limit: &limit, Cursor: p1.NextCursor})
		if err != nil || len(p2.Items) != 1 || p2.NextCursor != nil || p2.Items[0].MemberID != minhID {
			t.Fatalf("page 2 = (%+v, %v); want minhID with nil NextCursor", p2, err)
		}

		// Unblocking unknown/non-member UUID succeeds idempotently.
		if err := blocks.Unblock(ctx, linh, businessID); err != nil {
			t.Fatalf("unblock businessID failed: %v", err)
		}
		if err := blocks.Unblock(ctx, linh, minhID); err != nil {
			t.Fatalf("unblock minhID failed: %v", err)
		}
		if err := blocks.Unblock(ctx, linh, minhID); err != nil {
			t.Fatalf("repeated unblock minhID failed: %v", err)
		}
	})
}
