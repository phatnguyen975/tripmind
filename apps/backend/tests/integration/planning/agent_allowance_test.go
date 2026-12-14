//go:build integration

package planningintegration

import (
	"errors"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentAllowanceReadAndBoundaries(t *testing.T) {
	srv := newConfiguredServer(t, serverConfig{published: true, agentMode: true})
	s := srv.store

	// Individual session for linhID.
	insertAgentWorkspace(srv, sessionRow{id: sessionOne})

	// Group session created by minhID (non-organizer member of groupID).
	const groupSessionID = "77777777-7777-4777-8777-777777777771"
	insertAgentWorkspace(srv, sessionRow{id: groupSessionID, creator: minhID})
	s.exec(`UPDATE planning_sessions SET group_id = $1 WHERE id = $2`, groupID, groupSessionID)

	clock := time.Date(2026, 12, 6, 16, 59, 59, 999_000_000, time.UTC) // 23:59:59.999+07:00
	reader := planning.AgentAllowanceReader{
		Sessions:   postgres.PlanningSessions{Pool: s.pool, AgentModeEnabled: true},
		Groups:     bootstrap.PlanningGroups(groups.GroupPlanning{Store: postgres.TravelGroups{Pool: s.pool}}),
		Allowances: postgres.PlanningAgentAllowances{Pool: s.pool},
		Now:        func() time.Time { return clock },
	}
	admissions := planning.AgentAdmissions{
		Store:          postgres.PlanningAgentAdmissions{Pool: s.pool},
		Now:            func() time.Time { return clock },
		ProfileVersion: "test-profile-v1",
		PendingLimit:   5,
	}

	linh := planning.Actor{AccountID: linhID, Role: "member", Status: "active"}
	minh := planning.Actor{AccountID: minhID, Role: "member", Status: "active"}

	// 1. Missing counter reads as used=0, individual default=5, group default=10.
	ind, err := reader.Get(s.ctx, linh, sessionOne)
	if err != nil {
		t.Fatalf("read individual allowance: %v", err)
	}
	if ind.Scope != planning.AgentUsageScopeIndividual || ind.Status != planning.AgentAllowanceStatusAvailable ||
		ind.DailyLimit != 5 || ind.Used != 0 || ind.Remaining != 5 || ind.AccountingDate != "2026-12-06" {
		t.Fatalf("unexpected individual allowance: %+v", ind)
	}

	grp, err := reader.Get(s.ctx, minh, groupSessionID)
	if err != nil {
		t.Fatalf("read group allowance: %v", err)
	}
	if grp.Scope != planning.AgentUsageScopeGroup || grp.DailyLimit != 10 || grp.Used != 0 || grp.Remaining != 10 {
		t.Fatalf("unexpected group allowance: %+v", grp)
	}

	// 2. Non-creator (even a group member) gets ErrSessionNotFound.
	if _, err := reader.Get(s.ctx, linh, groupSessionID); !errors.Is(err, planning.ErrSessionNotFound) {
		t.Fatalf("non-creator got err=%v, want ErrSessionNotFound", err)
	}

	// 3. Individual start reduces individual allowance only; group stays 10.
	if _, err := admissions.StartWithResult(s.ctx, linh, planning.AgentStartRequest{
		SessionID: sessionOne, InputRevision: 1, IdempotencyKey: "allow-ind-start-0001",
	}); err != nil {
		t.Fatalf("individual start: %v", err)
	}
	ind, err = reader.Get(s.ctx, linh, sessionOne)
	if err != nil || ind.Used != 1 || ind.Remaining != 4 {
		t.Fatalf("after individual start: ind=%+v err=%v", ind, err)
	}
	grp, err = reader.Get(s.ctx, minh, groupSessionID)
	if err != nil || grp.Used != 0 || grp.Remaining != 10 {
		t.Fatalf("group should be untouched: grp=%+v err=%v", grp, err)
	}

	// 4. Lowered limit clamps remaining at 0 and reports exhausted.
	s.exec(`UPDATE agent_quota_settings SET daily_limit = 1 WHERE scope = 'individual'`)
	ind, err = reader.Get(s.ctx, linh, sessionOne)
	if err != nil || ind.Status != planning.AgentAllowanceStatusExhausted || ind.Remaining != 0 {
		t.Fatalf("after lowered limit: ind=%+v err=%v", ind, err)
	}

	// 5. Stale read (remaining=1) followed by competing start leads to 429.
	s.exec(`UPDATE agent_quota_settings SET daily_limit = 2 WHERE scope = 'individual'`)
	stale, err := reader.Get(s.ctx, linh, sessionOne)
	if err != nil || stale.Remaining != 1 {
		t.Fatalf("stale read: %+v err=%v", stale, err)
	}
	if _, err := admissions.StartWithResult(s.ctx, linh, planning.AgentStartRequest{
		SessionID: sessionOne, InputRevision: 1, IdempotencyKey: "allow-ind-start-0002",
	}); err != nil {
		t.Fatalf("competing start: %v", err)
	}
	_, err = admissions.StartWithResult(s.ctx, linh, planning.AgentStartRequest{
		SessionID: sessionOne, InputRevision: 1, IdempotencyKey: "allow-ind-start-0003",
	})
	if !errors.Is(err, planning.ErrAgentDailyAllowanceExhausted) {
		t.Fatalf("expected ErrAgentDailyAllowanceExhausted, got %v", err)
	}

	// 6. Crossing 17:00:00Z resets to used=0 on 2026-12-07.
	clock = time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC)
	ind, err = reader.Get(s.ctx, linh, sessionOne)
	if err != nil || ind.Used != 0 || ind.Remaining != 2 || ind.AccountingDate != "2026-12-07" {
		t.Fatalf("after midnight reset: ind=%+v err=%v", ind, err)
	}

	// 7. Zero limit reports disabled.
	s.exec(`UPDATE agent_quota_settings SET daily_limit = 0 WHERE scope = 'group'`)
	grp, err = reader.Get(s.ctx, minh, groupSessionID)
	if err != nil || grp.Status != planning.AgentAllowanceStatusDisabled || grp.Remaining != 0 {
		t.Fatalf("zero limit: grp=%+v err=%v", grp, err)
	}

	// 8. Former group member receives ErrSessionNotFound.
	s.exec(`DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, groupID, minhID)
	if _, err := reader.Get(s.ctx, minh, groupSessionID); !errors.Is(err, planning.ErrSessionNotFound) {
		t.Fatalf("former member got err=%v, want ErrSessionNotFound", err)
	}
}
