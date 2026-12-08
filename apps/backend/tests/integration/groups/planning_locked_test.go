//go:build integration

package groupintegration

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

// beginLockedRead opens a transaction the way Itinerary Planning's Save does
// and returns it, rolled back when the test ends.
func (s *groupsServer) beginLockedRead(t *testing.T) pgx.Tx {
	t.Helper()
	tx, err := s.pool.Begin(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

// finishesWithin reports whether done delivers a response before the limit.
func finishesWithin(done <-chan *httptest.ResponseRecorder, limit time.Duration) (*httptest.ResponseRecorder, bool) {
	select {
	case response := <-done:
		return response, true
	case <-time.After(limit):
		return nil, false
	}
}

// TestLockedPlanningReadReturnsTheGroupSnapshot covers T05.1-AC-01.
func TestLockedPlanningReadReturnsTheGroupSnapshot(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "", "")
	mustExec(t, s.ctx, s.db, `UPDATE travel_groups SET budget_vnd = 3000000 WHERE id = $1`, capGroup)
	mustExec(t, s.ctx, s.db, `UPDATE group_memberships SET personal_cap_vnd = 800000 WHERE group_id = $1 AND account_id = $2`, capGroup, capLinh)
	// An's cap exists in the table but must not be returned for a suspended account.
	mustExec(t, s.ctx, s.db, `UPDATE group_memberships SET personal_cap_vnd = 600000 WHERE group_id = $1 AND account_id = $2`, capGroup, capAn)
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, capAn)

	tx := s.beginLockedRead(t)
	inputs, err := postgres.LockedGroupPlanningInputs(s.ctx, tx, capGroup, capMinh)
	if err != nil {
		t.Fatalf("locked read as Minh: %v", err)
	}
	if budgetOf(inputs) != int64(3000000) {
		t.Fatalf("budget = %v, want 3000000", budgetOf(inputs))
	}
	if !sameIDs(planningIDs(inputs), capLinh, capMinh, capAn) {
		t.Fatalf("members = %v, want Linh, Minh and An in that order", planningIDs(inputs))
	}
	want := []struct {
		name     string
		eligible bool
		cap      any
	}{{"Linh", true, int64(800000)}, {"Minh", true, nil}, {"An", false, nil}}
	for i, member := range inputs.Members {
		if member.DisplayName != want[i].name || member.Eligible != want[i].eligible || capOf(member) != want[i].cap {
			t.Fatalf("member %d = %+v, want %s, eligible %v, cap %v", i, member, want[i].name, want[i].eligible, want[i].cap)
		}
	}
	if !inputs.Members[0].IsOrganizer || inputs.Members[1].IsOrganizer || inputs.Members[2].IsOrganizer {
		t.Fatalf("organizer flags = %+v, want only Linh", inputs.Members)
	}
}

// TestLockedPlanningReadBlocksGroupWritesUntilTheTransactionEnds covers
// T05.1-AC-02.
func TestLockedPlanningReadBlocksGroupWritesUntilTheTransactionEnds(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "", "")
	mustExec(t, s.ctx, s.db, `UPDATE travel_groups SET budget_vnd = 3000000 WHERE id = $1`, capGroup)
	target := "/groups/" + capGroup

	tx := s.beginLockedRead(t)
	if _, err := postgres.LockedGroupPlanningInputs(s.ctx, tx, capGroup, capMinh); err != nil {
		t.Fatalf("locked read: %v", err)
	}

	budget := make(chan *httptest.ResponseRecorder, 1)
	capChange := make(chan *httptest.ResponseRecorder, 1)
	go func() { budget <- s.patch(t, capLinh, target, `{"groupBudgetVnd":3500000}`) }()
	go func() { capChange <- s.putCap(t, capLinh, target+"/my-cap", `{"personalCapVnd":700000}`) }()
	s.waitForBlocked(t, 2)

	// A plain read of the same group does not wait for the lock.
	plain := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		recorder := httptest.NewRecorder()
		if _, err := s.planning().Read(s.ctx, activeActor(capMinh), capGroup); err != nil {
			recorder.WriteHeader(http.StatusInternalServerError)
		}
		plain <- recorder
	}()
	if response, ok := finishesWithin(plain, 2*time.Second); !ok {
		t.Fatal("GroupPlanning.Read waited for the group lock")
	} else if response.Code != http.StatusOK {
		t.Fatalf("GroupPlanning.Read failed with %d", response.Code)
	}

	if response, ok := finishesWithin(budget, 500*time.Millisecond); ok {
		t.Fatalf("the budget change finished while the lock was held: %d %s", response.Code, response.Body.String())
	}
	if response, ok := finishesWithin(capChange, 10*time.Millisecond); ok {
		t.Fatalf("the cap change finished while the lock was held: %d %s", response.Code, response.Body.String())
	}
	var stored int64
	if err := s.db.QueryRowContext(s.ctx, `SELECT budget_vnd FROM travel_groups WHERE id = $1`, capGroup).Scan(&stored); err != nil || stored != 3000000 {
		t.Fatalf("budget = %d (%v) while the lock was held, want 3000000", stored, err)
	}
	if s.storedCap(t, capLinh).Valid {
		t.Fatal("Linh's cap applied while the lock was held")
	}

	if err := tx.Commit(s.ctx); err != nil {
		t.Fatal(err)
	}
	for name, done := range map[string]chan *httptest.ResponseRecorder{"budget": budget, "cap": capChange} {
		response, ok := finishesWithin(done, 10*time.Second)
		if !ok {
			t.Fatalf("the %s change did not complete after the transaction committed", name)
		}
		if response.Code != http.StatusOK {
			t.Fatalf("the %s change = %d %s, want 200", name, response.Code, response.Body.String())
		}
	}
	s.wantCap(t, capLinh, 700000)
	if err := s.db.QueryRowContext(s.ctx, `SELECT budget_vnd FROM travel_groups WHERE id = $1`, capGroup).Scan(&stored); err != nil || stored != 3500000 {
		t.Fatalf("budget = %d (%v) after commit, want 3500000", stored, err)
	}
}

// TestLockedPlanningReadHidesNonMembersAndTakesNoLock covers T05.1-AC-03.
func TestLockedPlanningReadHidesNonMembersAndTakesNoLock(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "", "")
	mustExec(t, s.ctx, s.db, `UPDATE travel_groups SET budget_vnd = 3000000 WHERE id = $1`, capGroup)
	s.addAccount(t, outsider, "Bao", "active")

	tx := s.beginLockedRead(t)
	for label, request := range map[string]struct{ account, group string }{
		"non-member":    {outsider, capGroup},
		"unknown group": {capMinh, unknownGroup},
	} {
		inputs, err := postgres.LockedGroupPlanningInputs(s.ctx, tx, request.group, request.account)
		if !errors.Is(err, groups.ErrGroupNotFound) || len(inputs.Members) != 0 || inputs.GroupBudgetVnd != nil {
			t.Fatalf("%s: (%+v, %v), want ErrGroupNotFound and no data", label, inputs, err)
		}
	}

	// Neither refusal took the group lock, so a budget change does not wait.
	change := make(chan *httptest.ResponseRecorder, 1)
	go func() { change <- s.patch(t, capLinh, "/groups/"+capGroup, `{"groupBudgetVnd":3500000}`) }()
	response, ok := finishesWithin(change, 5*time.Second)
	if !ok {
		t.Fatal("the budget change waited although the locked reads were refused")
	}
	if response.Code != http.StatusOK {
		t.Fatalf("budget change = %d %s, want 200", response.Code, response.Body.String())
	}
}
