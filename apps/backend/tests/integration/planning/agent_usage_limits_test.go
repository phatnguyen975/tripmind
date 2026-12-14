//go:build integration

package planningintegration

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

func TestAgentUsageLimitsLifecycleAndHistory(t *testing.T) {
	srv := newConfiguredServer(t, serverConfig{published: true, agentMode: true})
	s := srv.store
	s.exec(`UPDATE accounts SET role = 'admin', display_name = 'An' WHERE id = $1`, minhID)
	adminID := minhID

	store := postgres.PlanningAgentUsageLimits{Pool: s.pool}
	svc := planning.AgentUsageLimitsService{Store: store}

	// AC-001: Defaults apply before any administrator change.
	limits, err := svc.Get(s.ctx)
	if err != nil {
		t.Fatalf("Get() defaults err = %v", err)
	}
	if limits.Individual.DailyLimit != 5 || !limits.Individual.IsDefault || limits.Individual.Revision != 1 || limits.Individual.LastChangedAt != nil {
		t.Fatalf("unexpected individual default: %+v", limits.Individual)
	}
	if limits.Group.DailyLimit != 10 || !limits.Group.IsDefault || limits.Group.Revision != 1 || limits.Group.LastChangedAt != nil {
		t.Fatalf("unexpected group default: %+v", limits.Group)
	}

	// AC-002: Change individual limit 5 -> 8 at revision 1.
	t1 := time.Date(2026, 12, 20, 2, 15, 0, 0, time.UTC)
	svc.Now = func() time.Time { return t1 }
	updated, err := svc.Change(s.ctx, adminID, planning.AgentUsageScopeIndividual, 8, 1)
	if err != nil {
		t.Fatalf("Change(8, rev 1) err = %v", err)
	}
	if updated.DailyLimit != 8 || updated.Revision != 2 || updated.IsDefault || updated.LastChangedAt == nil {
		t.Fatalf("unexpected updated limit: %+v", updated)
	}

	// AC-006: Submitting current value (8) at current revision (2) records nothing.
	unchanged, err := svc.Change(s.ctx, adminID, planning.AgentUsageScopeIndividual, 8, 2)
	if err != nil {
		t.Fatalf("Change(8, rev 2) err = %v", err)
	}
	if unchanged.Revision != 2 || unchanged.DailyLimit != 8 {
		t.Fatalf("unchanged = %+v, want rev 2 limit 8", unchanged)
	}

	// AC-005: Stale revision returns AgentUsageLimitRevisionStaleError with CurrentLimit.
	_, err = svc.Change(s.ctx, adminID, planning.AgentUsageScopeIndividual, 9, 1)
	var stale *planning.AgentUsageLimitRevisionStaleError
	if !errors.As(err, &stale) {
		t.Fatalf("stale err = %v, want AgentUsageLimitRevisionStaleError", err)
	}
	if stale.CurrentLimit.DailyLimit != 8 || stale.CurrentLimit.Revision != 2 {
		t.Fatalf("stale.CurrentLimit = %+v, want limit 8 rev 2", stale.CurrentLimit)
	}

	// AC-007: Add group changes and verify newest-first scope-filtered cursor pagination.
	t2 := t1.Add(time.Minute)
	t3 := t1.Add(2 * time.Minute)
	svc.Now = func() time.Time { return t2 }
	if _, err := svc.Change(s.ctx, adminID, planning.AgentUsageScopeGroup, 12, 1); err != nil {
		t.Fatalf("group change 1 err = %v", err)
	}
	svc.Now = func() time.Time { return t3 }
	if _, err := svc.Change(s.ctx, adminID, planning.AgentUsageScopeGroup, 15, 2); err != nil {
		t.Fatalf("group change 2 err = %v", err)
	}

	groupScope := planning.AgentUsageScopeGroup
	page1, err := svc.ListChanges(s.ctx, planning.AgentUsageLimitChangeFilter{Scope: &groupScope, Limit: 1})
	if err != nil {
		t.Fatalf("ListChanges(page1) err = %v", err)
	}
	if len(page1.Items) != 1 || page1.Items[0].NewLimit != 15 || page1.NextCursor == nil {
		t.Fatalf("page1 = %+v, want 1 item (newLimit=15) and non-nil NextCursor", page1)
	}
	if page1.Items[0].ChangedBy.AccountID != adminID || page1.Items[0].ChangedBy.DisplayName != "An" {
		t.Fatalf("unexpected changedBy: %+v", page1.Items[0].ChangedBy)
	}

	curAt, curID, err := planning.DecodeAgentUsageLimitChangeCursor(*page1.NextCursor)
	if err != nil {
		t.Fatalf("DecodeAgentUsageLimitChangeCursor() err = %v", err)
	}
	page2, err := svc.ListChanges(s.ctx, planning.AgentUsageLimitChangeFilter{
		Scope:    &groupScope,
		Limit:    1,
		CursorAt: &curAt,
		CursorID: curID,
	})
	if err != nil {
		t.Fatalf("ListChanges(page2) err = %v", err)
	}
	if len(page2.Items) != 1 || page2.Items[0].NewLimit != 12 || page2.NextCursor != nil {
		t.Fatalf("page2 = %+v, want 1 item (newLimit=12) and nil NextCursor", page2)
	}
}

func TestAgentUsageLimitsConcurrencyAndStartRace(t *testing.T) {
	srv := newConfiguredServer(t, serverConfig{published: true, agentMode: true})
	s := srv.store
	s.exec(`UPDATE accounts SET role = 'admin', display_name = 'An' WHERE id = $1`, minhID)
	adminID := minhID
	insertAgentWorkspace(srv, sessionRow{id: sessionOne})

	store := postgres.PlanningAgentUsageLimits{Pool: s.pool}
	svc := planning.AgentUsageLimitsService{Store: store}

	// Two concurrent stale changes against revision 1: at most one commits.
	var wg sync.WaitGroup
	var mu sync.Mutex
	var succeeded, conflicted int
	for _, target := range []int{7, 9} {
		wg.Add(1)
		go func(limit int) {
			defer wg.Done()
			_, err := svc.Change(s.ctx, adminID, planning.AgentUsageScopeIndividual, limit, 1)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				succeeded++
			case errors.Is(err, planning.ErrAgentUsageLimitRevisionStale):
				conflicted++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(target)
	}
	wg.Wait()
	if succeeded != 1 || conflicted != 1 {
		t.Fatalf("concurrent stale changes: succeeded=%d conflicted=%d, want 1 and 1", succeeded, conflicted)
	}

	// AC-022 & AC-023: Lowering limit to 0 immediately blocks new starts on the same day.
	limits, err := svc.Get(s.ctx)
	if err != nil {
		t.Fatalf("Get() err = %v", err)
	}
	if _, err := svc.Change(s.ctx, adminID, planning.AgentUsageScopeIndividual, 0, limits.Individual.Revision); err != nil {
		t.Fatalf("Change(0) err = %v", err)
	}

	admissions := planning.AgentAdmissions{
		Store:          postgres.PlanningAgentAdmissions{Pool: s.pool},
		Now:            func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) },
		ProfileVersion: "v1",
		PendingLimit:   5,
	}
	actor := planning.Actor{AccountID: linhID, Role: "member", Status: "active"}
	_, err = admissions.StartWithResult(s.ctx, actor, planning.AgentStartRequest{
		SessionID:      sessionOne,
		InputRevision:  1,
		IdempotencyKey: "race-zero-limit-1",
	})
	if !errors.Is(err, planning.ErrAgentDailyAllowanceDisabled) {
		t.Fatalf("StartRun after limit=0 err = %v, want ErrAgentDailyAllowanceDisabled", err)
	}
}
