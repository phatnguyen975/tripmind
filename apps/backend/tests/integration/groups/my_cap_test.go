//go:build integration

package groupintegration

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const myCapPathItem = "paths/groups/my-cap.yaml"

func (s *groupsServer) putCap(t *testing.T, account, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPut, target, strings.NewReader(body))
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

// storedCap reads a member's cap straight from the database.
func (s *groupsServer) storedCap(t *testing.T, account string) sql.NullInt64 {
	t.Helper()
	var value sql.NullInt64
	if err := s.db.QueryRowContext(s.ctx, `SELECT personal_cap_vnd FROM group_memberships WHERE group_id = $1 AND account_id = $2`,
		capGroup, account).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func (s *groupsServer) wantCap(t *testing.T, account string, want int64) {
	t.Helper()
	if got := s.storedCap(t, account); !got.Valid || got.Int64 != want {
		t.Fatalf("stored cap of %s = %v, want %d", account, got, want)
	}
}

type myCapBody struct {
	Limits map[string]any `json:"limits"`
}

func myCapLimits(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body myCapBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Limits
}

// TestReplaceMyCapSetsChangesAndClearsTheRequestersCap covers T02.3-AC-01.
func TestReplaceMyCapSetsChangesAndClearsTheRequestersCap(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "", "")
	target := "/groups/" + capGroup + "/my-cap"

	for _, amount := range []string{"900000", "700000", "700000"} {
		response := s.putCap(t, capMinh, target, `{"personalCapVnd":`+amount+`}`)
		s.documentedFor(t, myCapPathItem, "put", "200", response)
		if got := myCapLimits(t, response)["myCapVnd"]; got != mustFloat(t, amount) {
			t.Fatalf("PUT %s returned myCapVnd %v", amount, got)
		}
	}
	if limits, _ := s.limitsOf(t, capMinh); limits["myCapVnd"] != float64(700000) {
		t.Fatalf("later GET limits = %v", limits)
	}

	cleared := s.putCap(t, capMinh, target, `{"personalCapVnd":null}`)
	s.documentedFor(t, myCapPathItem, "put", "200", cleared)
	if limits := myCapLimits(t, cleared); limits["myCapVnd"] != nil {
		t.Fatalf("limits = %v, want myCapVnd null", limits)
	}
	if s.storedCap(t, capMinh).Valid {
		t.Fatal("the stored cap was not cleared")
	}

	// The cap may exceed the group budget, and both bounds are accepted.
	mustExec(t, s.ctx, s.db, `UPDATE travel_groups SET budget_vnd = 2000000 WHERE id = $1`, capGroup)
	for _, amount := range []int64{3000000, 1000, 1000000000} {
		response := s.putCap(t, capMinh, target, `{"personalCapVnd":`+jsonInt(amount)+`}`)
		s.documentedFor(t, myCapPathItem, "put", "200", response)
		s.wantCap(t, capMinh, amount)
	}
}

func jsonInt(v int64) string {
	out, _ := json.Marshal(v)
	return string(out)
}

// TestReplaceMyCapRejectsInvalidAmounts covers T02.3-AC-02.
func TestReplaceMyCapRejectsInvalidAmounts(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "800000", "")
	target := "/groups/" + capGroup + "/my-cap"

	for _, body := range []string{
		`{"personalCapVnd":-5000}`, `{"personalCapVnd":1500.5}`, `{"personalCapVnd":999}`, `{"personalCapVnd":1000000001}`,
		`{"personalCapVnd":"800000"}`, `{"personalCapVnd":99999999999999999999}`, `{"personalCapVnd":9223372036854775808}`,
		`{}`, `{"personalCapVnd":true}`,
	} {
		response := s.putCap(t, capMinh, target, body)
		s.documentedFor(t, myCapPathItem, "put", "422", response)
		if !strings.Contains(response.Body.String(), `"pointer":"/personalCapVnd"`) {
			t.Fatalf("%s: body = %s", body, response.Body.String())
		}
		s.wantCap(t, capMinh, 800000)
	}
	s.documentedFor(t, myCapPathItem, "put", "422", s.putCap(t, capMinh, target, `[800000]`))
	s.documentedFor(t, myCapPathItem, "put", "400", s.putCap(t, capMinh, target, `{"personalCapVnd":`))

	request := httptest.NewRequest(http.MethodPut, target, strings.NewReader(`personalCapVnd=1000`))
	request.Header.Set("Content-Type", "text/plain")
	raw, err := s.tokens.Issue(capMinh, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+raw)
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	s.documentedFor(t, myCapPathItem, "put", "415", response)
	s.wantCap(t, capMinh, 800000)
}

// TestReplaceMyCapNeverChangesAnotherMembersCap covers T02.3-AC-03.
func TestReplaceMyCapNeverChangesAnotherMembersCap(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "800000", "")
	target := "/groups/" + capGroup + "/my-cap"

	for _, caller := range []string{capLinh, capAn} {
		for _, field := range []string{"memberId", "accountId"} {
			body := `{"personalCapVnd":2000000,"` + field + `":"` + capMinh + `"}`
			response := s.putCap(t, caller, target, body)
			s.documentedFor(t, myCapPathItem, "put", "422", response)
			if !strings.Contains(response.Body.String(), `"pointer":"/`+field+`"`) {
				t.Fatalf("%s: body = %s", body, response.Body.String())
			}
			s.wantCap(t, capMinh, 800000)
			if s.storedCap(t, caller).Valid {
				t.Fatalf("a rejected request stored a cap for %s", caller)
			}
		}
	}
	// The organizer's valid request changes only the organizer's cap.
	s.documentedFor(t, myCapPathItem, "put", "200", s.putCap(t, capLinh, target, `{"personalCapVnd":2000000}`))
	s.wantCap(t, capLinh, 2000000)
	s.wantCap(t, capMinh, 800000)
	if s.storedCap(t, capAn).Valid {
		t.Fatal("the organizer's request stored a cap for An")
	}
	// An administrator is refused and changes nothing.
	s.documentedFor(t, myCapPathItem, "put", "403", s.putCap(t, admin, target, `{"personalCapVnd":2000000}`))
	s.wantCap(t, capMinh, 800000)
}

// TestReplaceMyCapHidesGroupsAndLimitsTheResponse covers T02.3-AC-04.
func TestReplaceMyCapHidesGroupsAndLimitsTheResponse(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "800000", "600000")
	s.addAccount(t, outsider, "Outsider", "active")
	target := "/groups/" + capGroup + "/my-cap"

	var first *httptest.ResponseRecorder
	for label, request := range map[string]struct{ account, target string }{
		"non-member":           {outsider, target},
		"unknown group":        {capMinh, "/groups/" + unknownGroup + "/my-cap"},
		"malformed identifier": {capMinh, "/groups/not-a-uuid/my-cap"},
	} {
		response := s.putCap(t, request.account, request.target, `{"personalCapVnd":1500}`)
		s.documentedFor(t, myCapPathItem, "put", "404", response)
		if response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: Cache-Control = %q", label, response.Header().Get("Cache-Control"))
		}
		if first == nil {
			first = response
		} else if response.Body.String() != first.Body.String() {
			t.Fatalf("%s: response differs\n%s\n%s", label, response.Body.String(), first.Body.String())
		}
	}
	var stored int
	if err := s.db.QueryRowContext(s.ctx, `SELECT count(*) FROM group_memberships WHERE personal_cap_vnd = 1500`).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("%d caps stored by refused requests, err %v", stored, err)
	}

	unauthenticated := s.putCap(t, "", target, `{"personalCapVnd":1500}`)
	s.documentedFor(t, myCapPathItem, "put", "401", unauthenticated)
	for _, account := range []string{pending, business, admin} {
		response := s.putCap(t, account, target, `{"personalCapVnd":1500}`)
		s.documentedFor(t, myCapPathItem, "put", "403", response)
		if response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control = %q", response.Header().Get("Cache-Control"))
		}
	}
	// A member suspended after joining is ineligible too.
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, capAn)
	s.documentedFor(t, myCapPathItem, "put", "403", s.putCap(t, capAn, target, `{"personalCapVnd":1500}`))
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'active' WHERE id = $1`, capAn)

	success := s.putCap(t, capLinh, target, `{"personalCapVnd":900000}`)
	s.documentedFor(t, myCapPathItem, "put", "200", success)
	if success.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", success.Header().Get("Cache-Control"))
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(success.Body.Bytes(), &raw); err != nil || len(raw) != 1 {
		t.Fatalf("body = %s, want only limits", success.Body.String())
	}
	limits := myCapLimits(t, success)
	if len(limits) != 3 || limits["myCapVnd"] != float64(900000) || limits["effectiveCapVnd"] != float64(600000) {
		t.Fatalf("limits = %v", limits)
	}
	if strings.Contains(success.Body.String(), "800000") {
		t.Fatalf("the response contains another member's cap: %s", success.Body.String())
	}
}

// TestReplaceMyCapSerializesChangesOnTheGroupRow covers T02.3-AC-05.
func TestReplaceMyCapSerializesChangesOnTheGroupRow(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "", "")
	target := "/groups/" + capGroup + "/my-cap"

	lock := func() func() {
		tx, err := s.db.BeginTx(s.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback() })
		if _, err := tx.ExecContext(s.ctx, `SELECT 1 FROM travel_groups WHERE id = $1 FOR UPDATE`, capGroup); err != nil {
			t.Fatal(err)
		}
		return func() {
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Run("a cap change waits while another transaction holds the lock, then applies", func(t *testing.T) {
		release := lock()
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- s.putCap(t, capMinh, target, `{"personalCapVnd":650000}`) }()
		s.waitForBlocked(t, 1)
		select {
		case response := <-done:
			t.Fatalf("the change finished while the lock was held: %d %s", response.Code, response.Body.String())
		case <-time.After(200 * time.Millisecond):
		}
		if s.storedCap(t, capMinh).Valid {
			t.Fatal("the cap applied while the lock was held")
		}
		release()
		s.documentedFor(t, myCapPathItem, "put", "200", <-done)
		s.wantCap(t, capMinh, 650000)
	})

	t.Run("simultaneous changes by different members are all kept", func(t *testing.T) {
		release := lock()
		var wg sync.WaitGroup
		responses := make([]*httptest.ResponseRecorder, 2)
		for i, change := range []struct{ account, amount string }{{capMinh, "700000"}, {capAn, "900000"}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				responses[i] = s.putCap(t, change.account, target, `{"personalCapVnd":`+change.amount+`}`)
			}()
		}
		s.waitForBlocked(t, 2)
		release()
		wg.Wait()
		for _, response := range responses {
			s.documentedFor(t, myCapPathItem, "put", "200", response)
		}
		s.wantCap(t, capMinh, 700000)
		s.wantCap(t, capAn, 900000)
		for account, want := range map[string]float64{capMinh: 700000, capAn: 900000, capLinh: 0} {
			limits, _ := s.limitsOf(t, account)
			if limits["effectiveCapVnd"] != float64(700000) {
				t.Fatalf("%s sees effectiveCapVnd %v, want 700000", account, limits["effectiveCapVnd"])
			}
			if want == 0 && limits["myCapVnd"] != nil || want != 0 && limits["myCapVnd"] != want {
				t.Fatalf("%s sees myCapVnd %v, want %v", account, limits["myCapVnd"], want)
			}
		}
	})
}
