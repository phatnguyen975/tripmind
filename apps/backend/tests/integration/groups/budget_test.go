//go:build integration

package groupintegration

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func (s *groupsServer) wantBudget(t *testing.T, want int64) {
	t.Helper()
	if got := s.groupBudget(t, viewedGroup); !got.Valid || got.Int64 != want {
		t.Fatalf("stored budget = %v, want %d", got, want)
	}
}

func (s *groupsServer) budgetOf(t *testing.T, response *httptest.ResponseRecorder) any {
	t.Helper()
	var body groupBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Limits["groupBudgetVnd"]
}

// TestUpdateGroupSetsAndChangesTheBudget covers T02.2-AC-01.
func TestUpdateGroupSetsAndChangesTheBudget(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	target := "/groups/" + viewedGroup
	mustExec(t, s.ctx, s.db, `UPDATE travel_groups SET budget_vnd = NULL WHERE id = $1`, viewedGroup)

	for _, amount := range []string{"4000000", "3500000", "1000", "1000000000", "1000000000"} {
		response := s.patch(t, organizer, target, `{"groupBudgetVnd":`+amount+`}`)
		s.documentedFor(t, groupPathItem, "patch", "200", response)
		if got := s.budgetOf(t, response); got != mustFloat(t, amount) {
			t.Fatalf("PATCH %s returned budget %v", amount, got)
		}
	}
	s.documentedFor(t, groupPathItem, "patch", "200", s.patch(t, organizer, target, `{"groupBudgetVnd":3500000}`))
	for _, member := range []string{earlier, tieHigh, organizer} {
		if got := s.budgetOf(t, s.get(t, member, target)); got != float64(3500000) {
			t.Fatalf("member %s reads budget %v, want 3500000", member, got)
		}
	}
	// A budget change leaves the name and every cap alone.
	if s.groupName(t, viewedGroup) != "Saigon Weekend" {
		t.Fatalf("name = %q", s.groupName(t, viewedGroup))
	}
}

func mustFloat(t *testing.T, text string) float64 {
	t.Helper()
	var value float64
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

// TestUpdateGroupRejectsInvalidBudgets covers T02.2-AC-02.
func TestUpdateGroupRejectsInvalidBudgets(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	target := "/groups/" + viewedGroup
	s.documentedFor(t, groupPathItem, "patch", "200", s.patch(t, organizer, target, `{"groupBudgetVnd":4000000}`))

	for _, amount := range []string{"999", "0", "1000000001", "1500.5", "-5000", `"4000000"`, "99999999999999999999", "9223372036854775808", "true", "[4000000]"} {
		response := s.patch(t, organizer, target, `{"groupBudgetVnd":`+amount+`}`)
		s.documentedFor(t, groupPathItem, "patch", "422", response)
		if !strings.Contains(response.Body.String(), `"pointer":"/groupBudgetVnd"`) {
			t.Fatalf("%s: body = %s", amount, response.Body.String())
		}
		s.wantBudget(t, 4000000)
	}
	cleared := s.patch(t, organizer, target, `{"groupBudgetVnd":null}`)
	s.documentedFor(t, groupPathItem, "patch", "422", cleared)
	if !strings.Contains(cleared.Body.String(), `"pointer":"/groupBudgetVnd"`) || !strings.Contains(cleared.Body.String(), "A group budget cannot be removed") {
		t.Fatalf("body = %s", cleared.Body.String())
	}
	s.wantBudget(t, 4000000)
}

// TestUpdateGroupAppliesNameAndBudgetTogetherOrNotAtAll covers T02.2-AC-03.
func TestUpdateGroupAppliesNameAndBudgetTogetherOrNotAtAll(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	target := "/groups/" + viewedGroup

	response := s.patch(t, organizer, target, `{"name":" Both Changed ","groupBudgetVnd":2500000}`)
	s.documentedFor(t, groupPathItem, "patch", "200", response)
	var body groupBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Name != "Both Changed" || body.Limits["groupBudgetVnd"] != float64(2500000) {
		t.Fatalf("body = %+v, %v", body, err)
	}
	s.wantBudget(t, 2500000)

	for label, request := range map[string]struct {
		body     string
		pointers []string
	}{
		"valid name, invalid budget": {`{"name":"Should Not Apply","groupBudgetVnd":999}`, []string{"/groupBudgetVnd"}},
		"invalid name, valid budget": {`{"name":"   ","groupBudgetVnd":4000000}`, []string{"/name"}},
		"both invalid":               {`{"name":"","groupBudgetVnd":null}`, []string{"/name", "/groupBudgetVnd"}},
		"empty body":                 {`{}`, []string{""}},
		"unknown field":              {`{"groupBudgetVnd":4000000,"currency":"USD"}`, []string{"/currency"}},
	} {
		response := s.patch(t, organizer, target, request.body)
		s.documentedFor(t, groupPathItem, "patch", "422", response)
		for _, pointer := range request.pointers {
			if !strings.Contains(response.Body.String(), `"pointer":"`+pointer+`"`) {
				t.Fatalf("%s: body = %s, want an issue on %q", label, response.Body.String(), pointer)
			}
		}
		if s.groupName(t, viewedGroup) != "Both Changed" {
			t.Fatalf("%s changed the name to %q", label, s.groupName(t, viewedGroup))
		}
		s.wantBudget(t, 2500000)
	}
}

// TestUpdateGroupLimitsTheBudgetToTheOrganizer covers T02.2-AC-04.
func TestUpdateGroupLimitsTheBudgetToTheOrganizer(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	target := "/groups/" + viewedGroup
	name := s.groupName(t, viewedGroup)
	const attempt = `{"name":"Taken Over","groupBudgetVnd":5000000}`
	noStore := func(label string, response *httptest.ResponseRecorder) {
		t.Helper()
		if response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: Cache-Control = %q", label, response.Header().Get("Cache-Control"))
		}
	}

	for _, member := range []string{earlier, tieHigh, tieLow} {
		response := s.patch(t, member, target, attempt)
		s.documentedFor(t, groupPathItem, "patch", "403", response)
		noStore("member", response)
		if !strings.Contains(response.Body.String(), "organizer-required") {
			t.Fatalf("body = %s", response.Body.String())
		}
	}
	// Field validation comes first, so the same member sees 422 for a bad budget.
	s.documentedFor(t, groupPathItem, "patch", "422", s.patch(t, earlier, target, `{"groupBudgetVnd":1}`))

	var first *httptest.ResponseRecorder
	for label, request := range map[string]struct{ account, target string }{
		"non-member":             {outsider, target},
		"unknown group":          {earlier, "/groups/" + unknownGroup},
		"another member's group": {earlier, "/groups/" + hiddenGroup},
	} {
		response := s.patch(t, request.account, request.target, attempt)
		s.documentedFor(t, groupPathItem, "patch", "404", response)
		noStore(label, response)
		if first == nil {
			first = response
		} else if response.Body.String() != first.Body.String() {
			t.Fatalf("%s: response differs\n%s\n%s", label, response.Body.String(), first.Body.String())
		}
	}
	unauthenticated := s.patch(t, "", target, attempt)
	s.documentedFor(t, groupPathItem, "patch", "401", unauthenticated)
	noStore("signed out", unauthenticated)
	for _, account := range []string{admin, business, pending, retired} {
		response := s.patch(t, account, target, attempt)
		s.documentedFor(t, groupPathItem, "patch", "403", response)
		noStore("ineligible", response)
		if !strings.Contains(response.Body.String(), "access-denied") {
			t.Fatalf("body = %s", response.Body.String())
		}
	}
	success := s.patch(t, organizer, target, `{"groupBudgetVnd":5000000}`)
	s.documentedFor(t, groupPathItem, "patch", "200", success)
	noStore("success", success)
	if s.groupName(t, viewedGroup) != name || s.groupBudget(t, hiddenGroup).Valid {
		t.Fatalf("a refused request changed a name or another group's budget")
	}
	s.wantBudget(t, 5000000)
}

// TestUpdateGroupBudgetWaitsForTheGroupRowLock covers T02.2-AC-05.
func TestUpdateGroupBudgetWaitsForTheGroupRowLock(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	target := "/groups/" + viewedGroup

	lock := func() func() {
		tx, err := s.db.BeginTx(s.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback() })
		if _, err := tx.ExecContext(s.ctx, `SELECT 1 FROM travel_groups WHERE id = $1 FOR UPDATE`, viewedGroup); err != nil {
			t.Fatal(err)
		}
		return func() {
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Run("a budget change waits while another transaction holds the lock, then applies", func(t *testing.T) {
		release := lock()
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- s.patch(t, organizer, target, `{"groupBudgetVnd":6000000}`) }()
		s.waitForBlocked(t, 1)
		select {
		case response := <-done:
			t.Fatalf("the change finished while the lock was held: %d %s", response.Code, response.Body.String())
		case <-time.After(200 * time.Millisecond):
		}
		s.wantBudget(t, 3500000)
		release()
		s.documentedFor(t, groupPathItem, "patch", "200", <-done)
		s.wantBudget(t, 6000000)
	})

	t.Run("concurrent changes apply one at a time and the last accepted value is kept", func(t *testing.T) {
		mustExec(t, s.ctx, s.db, `CREATE TABLE budget_log (seq bigserial PRIMARY KEY, old_budget bigint, new_budget bigint)`)
		mustExec(t, s.ctx, s.db, `CREATE FUNCTION log_budget() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN INSERT INTO budget_log (old_budget, new_budget) VALUES (OLD.budget_vnd, NEW.budget_vnd); RETURN NEW; END $$`)
		mustExec(t, s.ctx, s.db, `CREATE TRIGGER log_budget AFTER UPDATE OF budget_vnd ON travel_groups
			FOR EACH ROW EXECUTE FUNCTION log_budget()`)

		release := lock()
		amounts := []string{"7000000", "8000000", "9000000"}
		responses := make([]*httptest.ResponseRecorder, len(amounts))
		var wg sync.WaitGroup
		for i, amount := range amounts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				responses[i] = s.patch(t, organizer, target, `{"groupBudgetVnd":`+amount+`}`)
			}()
		}
		s.waitForBlocked(t, len(amounts))
		release()
		wg.Wait()
		for _, response := range responses {
			s.documentedFor(t, groupPathItem, "patch", "200", response)
		}

		rows, err := s.db.QueryContext(s.ctx, `SELECT old_budget, new_budget FROM budget_log ORDER BY seq`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		previous, applied := int64(6000000), 0
		var last int64
		for rows.Next() {
			var oldBudget, newBudget int64
			if err := rows.Scan(&oldBudget, &newBudget); err != nil {
				t.Fatal(err)
			}
			if oldBudget != previous {
				t.Fatalf("change %d started from %d, want %d: changes did not apply one at a time", applied+1, oldBudget, previous)
			}
			previous, last = newBudget, newBudget
			applied++
		}
		if err := rows.Err(); err != nil || applied != len(amounts) {
			t.Fatalf("applied %d changes, err %v; want %d", applied, err, len(amounts))
		}
		s.wantBudget(t, last)
		if got := s.budgetOf(t, s.get(t, earlier, target)); got != float64(last) {
			t.Fatalf("a later read shows %v, want the last accepted value %d", got, last)
		}
	})
}
