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

// TestMatchingReportsPostgres covers FEAT-015-T01.4 (AC-023..AC-025, NFR-001):
// concurrent duplicate submissions store one report and replay, reused key with
// different content returns ErrIdempotencyKeyReused, and unknown/business targets
// return identical ErrMemberNotFound without binding the key.
func TestMatchingReportsPostgres(t *testing.T) {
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
	store := postgres.Matching{Pool: pool}
	reports := matching.ReportService{
		Store: store,
		Now:   func() time.Time { return time.Date(2026, 12, 19, 4, 0, 0, 0, time.UTC) },
	}
	linh := matching.Actor{AccountID: linhID, Role: "member", Status: "active"}

	t.Run("unknown and business targets return identical ErrMemberNotFound and do not bind key", func(t *testing.T) {
		key := "unused-key-00000001"
		_, unknownErr := reports.Submit(ctx, linh, matching.SubmitReportInput{
			IdempotencyKey: key, ReportedMemberID: "00000000-0000-0000-0000-00000000ffff", Reason: "Fake",
		})
		_, bizErr := reports.Submit(ctx, linh, matching.SubmitReportInput{
			IdempotencyKey: key, ReportedMemberID: businessID, Reason: "Fake",
		})
		if !errors.Is(unknownErr, matching.ErrMemberNotFound) || !errors.Is(bizErr, matching.ErrMemberNotFound) {
			t.Fatalf("unknownErr=%v bizErr=%v; want ErrMemberNotFound", unknownErr, bizErr)
		}
		// Same key can still be used for a valid member target.
		res, err := reports.Submit(ctx, linh, matching.SubmitReportInput{
			IdempotencyKey: key, ReportedMemberID: minhID, Reason: "Fake",
		})
		if err != nil || !res.Created {
			t.Fatalf("valid submit after refused target = (%+v, %v); want Created=true", res, err)
		}
	})

	t.Run("concurrent duplicate submissions create one row and replay, conflict on reuse", func(t *testing.T) {
		key := "concurrent-key-000001"
		const n = 5
		results := make([]matching.SubmitReportResult, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				results[idx], errs[idx] = reports.Submit(ctx, linh, matching.SubmitReportInput{
					IdempotencyKey:   key,
					ReportedMemberID: minhID,
					Reason:           "Fake profile",
				})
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
			if results[i].Report.ReportID != results[0].Report.ReportID {
				t.Fatalf("goroutine %d reportID %s != %s", i, results[i].Report.ReportID, results[0].Report.ReportID)
			}
		}
		if createdCount != 1 {
			t.Fatalf("createdCount = %d; want 1", createdCount)
		}

		// Reusing the key with different reason fails with ErrIdempotencyKeyReused.
		if _, err := reports.Submit(ctx, linh, matching.SubmitReportInput{
			IdempotencyKey:   key,
			ReportedMemberID: minhID,
			Reason:           "Harassment",
		}); !errors.Is(err, matching.ErrIdempotencyKeyReused) {
			t.Fatalf("reused key err = %v; want ErrIdempotencyKeyReused", err)
		}

		// New key creates a second report about the same member.
		res2, err := reports.Submit(ctx, linh, matching.SubmitReportInput{
			IdempotencyKey:   "second-key-0000000001",
			ReportedMemberID: minhID,
			Reason:           "Fake profile",
		})
		if err != nil || !res2.Created || res2.Report.ReportID == results[0].Report.ReportID {
			t.Fatalf("second report with new key = (%+v, %v)", res2, err)
		}
	})
}
