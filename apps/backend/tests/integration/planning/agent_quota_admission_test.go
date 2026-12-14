//go:build integration

package planningintegration

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentQuotaAdmissionBoundariesAndPrecedence(t *testing.T) {
	srv := newConfiguredServer(t, serverConfig{published: true, agentMode: true})
	s := srv.store
	insertAgentWorkspace(srv, sessionRow{id: sessionOne})

	// Set individual limit to 1 for boundary testing.
	s.exec(`UPDATE agent_quota_settings SET daily_limit = 1 WHERE scope = 'individual'`)

	clock := time.Date(2026, 12, 6, 16, 59, 59, 999_000_000, time.UTC) // 23:59:59.999+07:00 on 2026-12-06
	admissions := planning.AgentAdmissions{
		Store:          postgres.PlanningAgentAdmissions{Pool: s.pool},
		Now:            func() time.Time { return clock },
		ProfileVersion: "test-profile-v1",
		PendingLimit:   1,
	}
	actor := planning.Actor{AccountID: linhID, Role: "member", Status: "active"}

	// 1. First start succeeds and charges 1 slot.
	res1, err := admissions.StartWithResult(s.ctx, actor, planning.AgentStartRequest{
		SessionID: sessionOne, InputRevision: 1, IdempotencyKey: "quota-start-key-0001",
	})
	if err != nil {
		t.Fatalf("first start failed: %v", err)
	}
	var counterID *string
	if err := s.conn.QueryRow(s.ctx, `SELECT usage_counter_id::text FROM agent_runs WHERE id = $1`, res1.RunID).Scan(&counterID); err != nil {
		t.Fatal(err)
	}
	if counterID == nil {
		t.Fatal("admitted run has nil usage_counter_id")
	}

	// 2. Second start on same day is rejected with exhausted allowance AHEAD of queue-full (PendingLimit=1 is also full).
	_, err = admissions.StartWithResult(s.ctx, actor, planning.AgentStartRequest{
		SessionID: sessionOne, InputRevision: 1, IdempotencyKey: "quota-start-key-0002",
	})
	var rejected *planning.DailyAllowanceRejectedError
	if !errors.As(err, &rejected) || !errors.Is(err, planning.ErrAgentDailyAllowanceExhausted) {
		t.Fatalf("second start err = %v, want ErrAgentDailyAllowanceExhausted", err)
	}
	if rejected.Scope != planning.AgentUsageScopeIndividual || rejected.DailyLimit != 1 || rejected.AccountingDate != "2026-12-06" || rejected.RetryAfterSeconds != 1 {
		t.Fatalf("rejected = %+v, want individual limit=1 date=2026-12-06 retryAfter=1", rejected)
	}

	// 3. Replay on same day succeeds without a charge.
	replay, err := admissions.StartWithResult(s.ctx, actor, planning.AgentStartRequest{
		SessionID: sessionOne, InputRevision: 1, IdempotencyKey: "quota-start-key-0001",
	})
	if err != nil || !replay.Replayed || replay.RunID != res1.RunID {
		t.Fatalf("same-day replay = (%+v, %v), want replayed %s", replay, err, res1.RunID)
	}

	// 4. Advance clock past midnight Ho Chi Minh City (17:00:00Z = 00:00:00+07:00 on 2026-12-07).
	clock = time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC)

	// 5. Previously rejected key is unbound and hits queue-full (PendingLimit=1) without consuming 2026-12-07 allowance.
	_, err = admissions.StartWithResult(s.ctx, actor, planning.AgentStartRequest{
		SessionID: sessionOne, InputRevision: 1, IdempotencyKey: "quota-start-key-0002",
	})
	if !errors.Is(err, planning.ErrAgentQueueFull) {
		t.Fatalf("start when queue full err = %v, want ErrAgentQueueFull", err)
	}
	var countDay2 int
	err = s.conn.QueryRow(s.ctx, `SELECT admitted_count FROM agent_daily_usage_counters WHERE account_id = $1 AND local_date = '2026-12-07'`, linhID).Scan(&countDay2)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	if err == nil && countDay2 != 0 {
		t.Fatalf("day2 admitted_count after queue-full = %d, want 0", countDay2)
	}

	// 6. Raise PendingLimit and admit the previously rejected key on 2026-12-21.
	admissions.PendingLimit = 5
	res2, err := admissions.StartWithResult(s.ctx, actor, planning.AgentStartRequest{
		SessionID: sessionOne, InputRevision: 1, IdempotencyKey: "quota-start-key-0002",
	})
	if err != nil || res2.Replayed {
		t.Fatalf("post-reset start = (%+v, %v), want new admitted run", res2, err)
	}

	// 7. Zero limit returns ErrAgentDailyAllowanceDisabled with RetryAfterSeconds == 0.
	s.exec(`UPDATE agent_quota_settings SET daily_limit = 0 WHERE scope = 'individual'`)
	_, err = admissions.StartWithResult(s.ctx, actor, planning.AgentStartRequest{
		SessionID: sessionOne, InputRevision: 1, IdempotencyKey: "quota-start-key-0003",
	})
	var disabled *planning.DailyAllowanceRejectedError
	if !errors.As(err, &disabled) || !errors.Is(err, planning.ErrAgentDailyAllowanceDisabled) {
		t.Fatalf("zero-limit start err = %v, want ErrAgentDailyAllowanceDisabled", err)
	}
	if disabled.RetryAfterSeconds != 0 || disabled.DailyLimit != 0 {
		t.Fatalf("disabled = %+v, want DailyLimit=0 RetryAfterSeconds=0", disabled)
	}
}

func TestAgentQuotaAdmissionConcurrency(t *testing.T) {
	srv := newConfiguredServer(t, serverConfig{published: true, agentMode: true})
	s := srv.store
	insertAgentWorkspace(srv, sessionRow{id: sessionOne})
	// Create a second group session for minhID.
	const groupSession = "00000000-0000-0000-0000-0000000000c1"
	insertAgentWorkspace(srv, sessionRow{id: groupSession, creator: minhID, group: groupID})

	// Set individual=1 and group=1.
	s.exec(`UPDATE agent_quota_settings SET daily_limit = 1 WHERE scope IN ('individual', 'group')`)

	fixedNow := time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC)
	admissions := planning.AgentAdmissions{
		Store:          postgres.PlanningAgentAdmissions{Pool: s.pool},
		Now:            func() time.Time { return fixedNow },
		ProfileVersion: "test-profile-v1",
		PendingLimit:   10,
	}

	// 5 parallel individual starts against 1 remaining slot.
	var wg sync.WaitGroup
	results := make(chan error, 5)
	for i := range 5 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := admissions.StartWithResult(s.ctx, planning.Actor{AccountID: linhID, Role: "member", Status: "active"}, planning.AgentStartRequest{
				SessionID: sessionOne, InputRevision: 1, IdempotencyKey: fmt.Sprintf("parallel-ind-key-%04d", idx),
			})
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)

	admitted, exhausted := 0, 0
	for err := range results {
		if err == nil {
			admitted++
		} else if errors.Is(err, planning.ErrAgentDailyAllowanceExhausted) {
			exhausted++
		} else {
			t.Fatalf("unexpected error in parallel individual starts: %v", err)
		}
	}
	if admitted != 1 || exhausted != 4 {
		t.Fatalf("parallel individual starts: admitted=%d exhausted=%d, want 1 and 4", admitted, exhausted)
	}

	// 5 parallel group starts (from minhID) against 1 remaining group slot.
	var gwg sync.WaitGroup
	gResults := make(chan error, 5)
	for i := range 5 {
		gwg.Add(1)
		go func(idx int) {
			defer gwg.Done()
			_, err := admissions.StartWithResult(s.ctx, planning.Actor{AccountID: minhID, Role: "member", Status: "active"}, planning.AgentStartRequest{
				SessionID: groupSession, InputRevision: 1, IdempotencyKey: fmt.Sprintf("parallel-grp-key-%04d", idx),
			})
			gResults <- err
		}(i)
	}
	gwg.Wait()
	close(gResults)

	gAdmitted, gExhausted := 0, 0
	for err := range gResults {
		if err == nil {
			gAdmitted++
		} else if errors.Is(err, planning.ErrAgentDailyAllowanceExhausted) {
			gExhausted++
		} else {
			t.Fatalf("unexpected error in parallel group starts: %v", err)
		}
	}
	if gAdmitted != 1 || gExhausted != 4 {
		t.Fatalf("parallel group starts: admitted=%d exhausted=%d, want 1 and 4", gAdmitted, gExhausted)
	}
}
