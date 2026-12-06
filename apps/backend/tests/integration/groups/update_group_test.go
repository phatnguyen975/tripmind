//go:build integration

package groupintegration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

func (s *groupsServer) patch(t *testing.T, account, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPatch, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if account != "" {
		raw, err := s.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

func (s *groupsServer) groupName(t *testing.T, id string) string {
	t.Helper()
	var name string
	if err := s.db.QueryRowContext(s.ctx, `SELECT name FROM travel_groups WHERE id = $1`, id).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func (s *groupsServer) groupBudget(t *testing.T, id string) sql.NullInt64 {
	t.Helper()
	var budget sql.NullInt64
	if err := s.db.QueryRowContext(s.ctx, `SELECT budget_vnd FROM travel_groups WHERE id = $1`, id).Scan(&budget); err != nil {
		t.Fatal(err)
	}
	return budget
}

// TestUpdateGroupRenamesAsOrganizer covers T01.5-AC-01.
func TestUpdateGroupRenamesAsOrganizer(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	target := "/groups/" + viewedGroup

	t.Run("the name is trimmed and every member reads it", func(t *testing.T) {
		response := s.patch(t, organizer, target, `{"name":"  Q "}`)
		s.documentedFor(t, groupPathItem, "patch", "200", response)
		var body groupBody
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Name != "Q" || !body.IsOrganizer || body.MemberCount != 5 || body.Limits["groupBudgetVnd"] != float64(3500000) || body.Limits["myCapVnd"] != float64(5111) {
			t.Fatalf("body = %+v", body)
		}
		// T02.1-AC-03: the response read under the lock carries the same
		// effective cap as a following GET.
		var read groupBody
		if err := json.Unmarshal(s.get(t, organizer, target).Body.Bytes(), &read); err != nil || body.Limits["effectiveCapVnd"] != float64(5111) || read.Limits["effectiveCapVnd"] != body.Limits["effectiveCapVnd"] {
			t.Fatalf("effectiveCapVnd: patch %v, get %v, %v; want 5111 for both", body.Limits["effectiveCapVnd"], read.Limits["effectiveCapVnd"], err)
		}
		for _, member := range []string{organizer, earlier, tieHigh, tieLow} {
			var read groupBody
			if err := json.Unmarshal(s.get(t, member, target).Body.Bytes(), &read); err != nil || read.Name != "Q" {
				t.Fatalf("member %s reads %q, %v", member, read.Name, err)
			}
		}
		var list listBody
		if err := json.Unmarshal(s.get(t, earlier, "/groups").Body.Bytes(), &list); err != nil || len(list.Items) != 1 || list.Items[0].Name != "Q" {
			t.Fatalf("list = %+v, %v", list, err)
		}
	})
	t.Run("a 60-character name is accepted", func(t *testing.T) {
		name := strings.Repeat("a", 60)
		s.documentedFor(t, groupPathItem, "patch", "200", s.patch(t, organizer, target, `{"name":"`+name+`"}`))
		if got := s.groupName(t, viewedGroup); got != name {
			t.Fatalf("name = %q", got)
		}
		multibyte := strings.Repeat("á", 60)
		s.documentedFor(t, groupPathItem, "patch", "200", s.patch(t, organizer, target, `{"name":" `+multibyte+` "}`))
		if got := s.groupName(t, viewedGroup); got != multibyte {
			t.Fatalf("name = %q", got)
		}
	})
	t.Run("rejected requests leave the name unchanged", func(t *testing.T) {
		before := s.groupName(t, viewedGroup)
		for name, body := range map[string]string{
			"empty name":    `{"name":""}`,
			"blank name":    `{"name":"   "}`,
			"61 characters": `{"name":"` + strings.Repeat("a", 61) + `"}`,
			"NUL":           `{"name":"a\u0000b"}`,
			"null name":     `{"name":null}`,
			"empty body":    `{}`,
			"unknown field": `{"name":"Fine","organizer":"x"}`,
			"not an object": `"Fine"`,
		} {
			response := s.patch(t, organizer, target, body)
			s.documentedFor(t, groupPathItem, "patch", "422", response)
			if got := s.groupName(t, viewedGroup); got != before {
				t.Fatalf("%s changed the name to %q", name, got)
			}
		}
		s.documentedFor(t, groupPathItem, "patch", "400", s.patch(t, organizer, target, `{"name":`))
	})
}

// TestUpdateGroupLimitsRenameToTheOrganizer covers T01.5-AC-02.
func TestUpdateGroupLimitsRenameToTheOrganizer(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	target := "/groups/" + viewedGroup
	before := s.groupName(t, viewedGroup)

	t.Run("a member who is not the organizer", func(t *testing.T) {
		for _, member := range []string{earlier, tieHigh} {
			response := s.patch(t, member, target, `{"name":"Taken Over"}`)
			s.documentedFor(t, groupPathItem, "patch", "403", response)
			if !strings.Contains(response.Body.String(), "organizer-required") {
				t.Fatalf("body = %s", response.Body.String())
			}
		}
		if got := s.groupName(t, viewedGroup); got != before {
			t.Fatalf("name = %q, want it unchanged", got)
		}
	})
	t.Run("non-members and unknown groups get one 404 and never organizer-required", func(t *testing.T) {
		var first *httptest.ResponseRecorder
		for name, request := range map[string]struct{ account, target string }{
			"non-member of an existing group": {outsider, target},
			"unknown group":                   {earlier, "/groups/" + unknownGroup},
			"malformed identifier":            {earlier, "/groups/not-a-uuid"},
			"another member's group":          {earlier, "/groups/" + hiddenGroup},
		} {
			response := s.patch(t, request.account, request.target, `{"name":"Probe"}`)
			s.documentedFor(t, groupPathItem, "patch", "404", response)
			if strings.Contains(response.Body.String(), "organizer-required") {
				t.Fatalf("%s: %s", name, response.Body.String())
			}
			if first == nil {
				first = response
			} else if response.Body.String() != first.Body.String() {
				t.Fatalf("%s: response differs\n%s\n%s", name, response.Body.String(), first.Body.String())
			}
		}
		if s.groupName(t, viewedGroup) != before || s.groupName(t, hiddenGroup) != "Hidden Trip" {
			t.Fatal("a refused rename changed a name")
		}
	})
	t.Run("signed out and ineligible accounts", func(t *testing.T) {
		response := s.patch(t, "", target, `{"name":"Probe"}`)
		s.documentedFor(t, groupPathItem, "patch", "401", response)
		if response.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("WWW-Authenticate = %q", response.Header().Get("WWW-Authenticate"))
		}
		// A member suspended after joining, and accounts that never were members.
		for _, account := range []string{retired, pending, business, admin} {
			s.documentedFor(t, groupPathItem, "patch", "403", s.patch(t, account, target, `{"name":"Probe"}`))
			s.documentedFor(t, groupPathItem, "patch", "403", s.patch(t, account, target, `{}`))
		}
		if got := s.groupName(t, viewedGroup); got != before {
			t.Fatalf("name = %q, want it unchanged", got)
		}
	})
}

// waitForBlocked waits until count statements on travel_groups wait for a lock.
func (s *groupsServer) waitForBlocked(t *testing.T, count int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var blocked int
		if err := s.db.QueryRowContext(s.ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND query ILIKE '%travel_groups%' AND pid <> pg_backend_pid()`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked >= count {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d statements waiting for the group lock after 10s, want %d", blocked, count)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestUpdateGroupWaitsForTheGroupRowLock covers T01.5-AC-03.
func TestUpdateGroupWaitsForTheGroupRowLock(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	target := "/groups/" + viewedGroup

	t.Run("a rename waits while another transaction holds the lock, then applies", func(t *testing.T) {
		tx, err := s.db.BeginTx(s.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(s.ctx, `SELECT 1 FROM travel_groups WHERE id = $1 FOR UPDATE`, viewedGroup); err != nil {
			t.Fatal(err)
		}
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- s.patch(t, organizer, target, `{"name":"After The Lock"}`) }()

		s.waitForBlocked(t, 1)
		select {
		case response := <-done:
			t.Fatalf("the rename finished while the lock was held: %d %s", response.Code, response.Body.String())
		case <-time.After(200 * time.Millisecond):
		}
		if got := s.groupName(t, viewedGroup); got == "After The Lock" {
			t.Fatal("the rename applied while the lock was held")
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		response := <-done
		s.documentedFor(t, groupPathItem, "patch", "200", response)
		if got := s.groupName(t, viewedGroup); got != "After The Lock" {
			t.Fatalf("name = %q after the lock was released", got)
		}
	})

	t.Run("concurrent renames apply one at a time and the last accepted name is kept", func(t *testing.T) {
		mustExec(t, s.ctx, s.db, `CREATE TABLE rename_log (seq bigserial PRIMARY KEY, old_name text, new_name text)`)
		mustExec(t, s.ctx, s.db, `CREATE FUNCTION log_rename() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN INSERT INTO rename_log (old_name, new_name) VALUES (OLD.name, NEW.name); RETURN NEW; END $$`)
		mustExec(t, s.ctx, s.db, `CREATE TRIGGER log_rename AFTER UPDATE OF name ON travel_groups
			FOR EACH ROW EXECUTE FUNCTION log_rename()`)
		start := s.groupName(t, viewedGroup)

		tx, err := s.db.BeginTx(s.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(s.ctx, `SELECT 1 FROM travel_groups WHERE id = $1 FOR UPDATE`, viewedGroup); err != nil {
			t.Fatal(err)
		}
		names := []string{"First Writer", "Second Writer", "Third Writer"}
		responses := make([]*httptest.ResponseRecorder, len(names))
		var wg sync.WaitGroup
		for i, name := range names {
			wg.Add(1)
			go func() {
				defer wg.Done()
				responses[i] = s.patch(t, organizer, target, `{"name":"`+name+`"}`)
			}()
		}
		s.waitForBlocked(t, len(names))
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		for _, response := range responses {
			s.documentedFor(t, groupPathItem, "patch", "200", response)
		}

		rows, err := s.db.QueryContext(s.ctx, `SELECT old_name, new_name FROM rename_log ORDER BY seq`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		previous, applied := start, 0
		var last string
		for rows.Next() {
			var oldName, newName string
			if err := rows.Scan(&oldName, &newName); err != nil {
				t.Fatal(err)
			}
			if oldName != previous {
				t.Fatalf("rename %d started from %q, want %q: renames did not apply one at a time", applied+1, oldName, previous)
			}
			previous, last = newName, newName
			applied++
		}
		if err := rows.Err(); err != nil || applied != len(names) {
			t.Fatalf("applied %d renames, err %v; want %d", applied, err, len(names))
		}
		if got := s.groupName(t, viewedGroup); got != last {
			t.Fatalf("name = %q, want the last applied rename %q", got, last)
		}
	})
}

// TestWithGroupLockIsTheReusableGroupChange covers the groups capability's
// lock operation that later group changes call (T01.5-AC-03).
func TestWithGroupLockIsTheReusableGroupChange(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	store := postgres.TravelGroups{Pool: s.pool}
	noop := func(context.Context, groups.GroupChange) error { return nil }

	t.Run("a non-member and an unknown group are not found and the change does not run", func(t *testing.T) {
		ran := false
		change := func(context.Context, groups.GroupChange) error { ran = true; return nil }
		for _, request := range [][2]string{{viewedGroup, outsider}, {unknownGroup, earlier}, {hiddenGroup, earlier}, {"not-a-uuid", earlier}} {
			if err := store.WithGroupLock(s.ctx, request[0], request[1], change); !errors.Is(err, groups.ErrGroupNotFound) {
				t.Fatalf("%v: error = %v, want ErrGroupNotFound", request, err)
			}
		}
		if ran {
			t.Fatal("the change ran for someone who cannot see the group")
		}
	})
	t.Run("an account that stopped being eligible is denied", func(t *testing.T) {
		if err := store.WithGroupLock(s.ctx, viewedGroup, retired, noop); !errors.Is(err, groups.ErrAccessDenied) {
			t.Fatalf("error = %v, want ErrAccessDenied", err)
		}
	})
	t.Run("the change sees the requester's role and reads its own writes", func(t *testing.T) {
		for account, want := range map[string]bool{organizer: true, earlier: false} {
			err := store.WithGroupLock(s.ctx, viewedGroup, account, func(_ context.Context, change groups.GroupChange) error {
				if change.IsOrganizer() != want {
					t.Errorf("IsOrganizer for %s = %t, want %t", account, change.IsOrganizer(), want)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		err := store.WithGroupLock(s.ctx, viewedGroup, organizer, func(ctx context.Context, change groups.GroupChange) error {
			if err := change.SetName(ctx, "Read Back"); err != nil {
				return err
			}
			group, err := change.Group(ctx)
			if err != nil {
				return err
			}
			if group.Name != "Read Back" || len(group.Members) != 5 || group.Limits.MyCapVnd == nil || *group.Limits.MyCapVnd != 5111 {
				t.Errorf("group read inside the change = %+v", group)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a failed change leaves nothing applied", func(t *testing.T) {
		before := s.groupName(t, viewedGroup)
		failure := errors.New("later step failed")
		err := store.WithGroupLock(s.ctx, viewedGroup, organizer, func(ctx context.Context, change groups.GroupChange) error {
			if err := change.SetName(ctx, "Rolled Back"); err != nil {
				return err
			}
			return failure
		})
		if !errors.Is(err, failure) || s.groupName(t, viewedGroup) != before {
			t.Fatalf("error = %v, name = %q, want the failure and %q", err, s.groupName(t, viewedGroup), before)
		}
	})
}

// TestUpdateGroupRejectsTheBudgetUntilItIsSupported covers T01.5-AC-04.
func TestUpdateGroupRejectsTheBudgetUntilItIsSupported(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	target := "/groups/" + viewedGroup
	name := s.groupName(t, viewedGroup)

	for label, body := range map[string]string{
		"budget alone":     `{"groupBudgetVnd":4000000}`,
		"budget with name": `{"name":"Renamed Anyway","groupBudgetVnd":4000000}`,
		"null budget":      `{"groupBudgetVnd":null}`,
		"invalid budget":   `{"groupBudgetVnd":"lots"}`,
	} {
		response := s.patch(t, organizer, target, body)
		s.documentedFor(t, groupPathItem, "patch", "422", response)
		if !strings.Contains(response.Body.String(), `"pointer":"/groupBudgetVnd"`) {
			t.Fatalf("%s: body = %s", label, response.Body.String())
		}
		if got := s.groupName(t, viewedGroup); got != name {
			t.Fatalf("%s: name = %q, want it unchanged", label, got)
		}
		if budget := s.groupBudget(t, viewedGroup); !budget.Valid || budget.Int64 != 3500000 {
			t.Fatalf("%s: budget = %v, want it unchanged", label, budget)
		}
	}
}
