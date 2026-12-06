//go:build integration

package groupintegration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const groupPathItem = "paths/groups/group.yaml"

// Synthetic accounts and groups for the view-group suite.
const (
	organizer = "00000000-0000-0000-0000-0000000000a1"
	earlier   = "00000000-0000-0000-0000-0000000000a2"
	tieHigh   = "00000000-0000-0000-0000-0000000000a9"
	tieLow    = "00000000-0000-0000-0000-0000000000a3"
	outsider  = "00000000-0000-0000-0000-0000000000a4"
	retired   = "00000000-0000-0000-0000-0000000000a5"

	viewedGroup  = "10000000-0000-4000-8000-000000000001"
	hiddenGroup  = "10000000-0000-4000-8000-000000000002"
	unknownGroup = "10000000-0000-4000-8000-0000000000ff"
)

type groupBody struct {
	GroupID     string `json:"groupId"`
	Name        string `json:"name"`
	IsOrganizer bool   `json:"isOrganizer"`
	MemberCount int    `json:"memberCount"`
	Members     []struct {
		MemberID          string `json:"memberId"`
		DisplayName       string `json:"displayName"`
		IsOrganizer       bool   `json:"isOrganizer"`
		AvailableForTrips bool   `json:"availableForTrips"`
	} `json:"members"`
	Limits map[string]any `json:"limits"`
}

func (s *groupsServer) get(t *testing.T, account, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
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

func (s *groupsServer) addAccount(t *testing.T, id, name, status string) {
	t.Helper()
	mustExec(t, s.ctx, s.db, `INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
		VALUES ($1, $2, $3, 'member', $4, 'hash', now())`, id, strings.ToLower(name)+"-"+id[len(id)-2:]+"@example.test", name, status)
}

// seedViewedGroup creates a group whose members are not in join order, with
// two members that joined at the same instant, and a second group the
// outsider and the early member do not share.
func (s *groupsServer) seedViewedGroup(t *testing.T) {
	t.Helper()
	s.addAccount(t, organizer, "Linh", "active")
	s.addAccount(t, earlier, "Earlier", "active")
	s.addAccount(t, tieHigh, "TieHigh", "active")
	s.addAccount(t, tieLow, "TieLow", "active")
	s.addAccount(t, outsider, "Outsider", "active")
	s.addAccount(t, retired, "Retired", "active")
	mustExecTx(t, s.ctx, s.db,
		`INSERT INTO travel_groups (id, name, organizer_account_id, budget_vnd, created_at)
			VALUES ('`+viewedGroup+`', 'Saigon Weekend', '`+organizer+`', 3500000, '2026-12-01 10:00:00+00')`,
		`INSERT INTO group_memberships (group_id, account_id, joined_at, personal_cap_vnd) VALUES
			('`+viewedGroup+`', '`+organizer+`', '2026-12-01 10:00:00+00', 5111),
			('`+viewedGroup+`', '`+tieHigh+`', '2026-12-01 12:00:00+00', 7222),
			('`+viewedGroup+`', '`+tieLow+`', '2026-12-01 12:00:00+00', NULL),
			('`+viewedGroup+`', '`+earlier+`', '2026-12-01 11:00:00+00', 9333),
			('`+viewedGroup+`', '`+retired+`', '2026-12-01 13:00:00+00', NULL)`,
	)
	mustExecTx(t, s.ctx, s.db,
		`INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
			VALUES ('`+hiddenGroup+`', 'Hidden Trip', '`+outsider+`', '2026-12-02 10:00:00+00')`,
		`INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ('`+hiddenGroup+`', '`+outsider+`', '2026-12-02 10:00:00+00')`,
	)
	// A member suspended after joining stays listed and is not available.
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, retired)
}

// TestGetGroupReturnsTheMemberView covers T01.3-AC-01.
func TestGetGroupReturnsTheMemberView(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)

	response := s.get(t, earlier, "/groups/"+viewedGroup)
	s.documentedFor(t, groupPathItem, "get", "200", response)
	var body groupBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.GroupID != viewedGroup || body.Name != "Saigon Weekend" || body.IsOrganizer || body.MemberCount != 5 || len(body.Members) != 5 {
		t.Fatalf("body = %+v", body)
	}
	wantOrder := []string{organizer, earlier, tieLow, tieHigh, retired}
	for i, id := range wantOrder {
		if body.Members[i].MemberID != id {
			t.Fatalf("member %d = %s, want %s (organizer first, then joined_at, then account id): %+v", i, body.Members[i].MemberID, id, body.Members)
		}
		if body.Members[i].IsOrganizer != (id == organizer) {
			t.Fatalf("member %s isOrganizer = %t", id, body.Members[i].IsOrganizer)
		}
		// The suspended member appears as unavailable; the rest are available.
		if body.Members[i].AvailableForTrips != (id != retired) {
			t.Fatalf("member %s availableForTrips = %t", id, body.Members[i].AvailableForTrips)
		}
	}
	if body.Members[0].DisplayName != "Linh" {
		t.Fatalf("organizer display name = %q", body.Members[0].DisplayName)
	}

	organizerView := s.get(t, organizer, "/groups/"+viewedGroup)
	s.documentedFor(t, groupPathItem, "get", "200", organizerView)
	body = groupBody{}
	if err := json.Unmarshal(organizerView.Body.Bytes(), &body); err != nil || !body.IsOrganizer {
		t.Fatalf("organizer view = %+v, %v", body, err)
	}
}

// TestGetGroupHidesGroupExistence covers T01.3-AC-02.
func TestGetGroupHidesGroupExistence(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)

	var first *httptest.ResponseRecorder
	for name, target := range map[string]string{
		"another member's group":    "/groups/" + hiddenGroup,
		"unknown group":             "/groups/" + unknownGroup,
		"malformed identifier":      "/groups/not-a-uuid",
		"identifier without dashes": "/groups/" + strings.ReplaceAll(viewedGroup, "-", ""),
		"braced identifier":         "/groups/%7B" + viewedGroup + "%7D",
	} {
		response := s.get(t, earlier, target)
		s.documentedFor(t, groupPathItem, "get", "404", response)
		if first == nil {
			first = response
			continue
		}
		if response.Body.String() != first.Body.String() || response.Header().Get("Content-Type") != first.Header().Get("Content-Type") {
			t.Fatalf("%s: response differs from the others\n%s\n%s", name, response.Body.String(), first.Body.String())
		}
	}
	if strings.Contains(first.Body.String(), "Hidden Trip") || strings.Contains(first.Body.String(), hiddenGroup) {
		t.Fatalf("not-found problem leaks group details: %s", first.Body.String())
	}
}

// TestGetGroupDeniesAccountsThatAreNotEligible covers T01.3-AC-03.
func TestGetGroupDeniesAccountsThatAreNotEligible(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)

	t.Run("signed out", func(t *testing.T) {
		response := s.get(t, "", "/groups/"+viewedGroup)
		s.documentedFor(t, groupPathItem, "get", "401", response)
		if response.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("WWW-Authenticate = %q", response.Header().Get("WWW-Authenticate"))
		}
	})
	t.Run("suspended after joining", func(t *testing.T) {
		response := s.get(t, retired, "/groups/"+viewedGroup)
		s.documentedFor(t, groupPathItem, "get", "403", response)
		if strings.Contains(response.Body.String(), "Saigon Weekend") {
			t.Fatalf("denial leaks the group: %s", response.Body.String())
		}
	})
	t.Run("suspended member asking for an unknown group still sees the denial", func(t *testing.T) {
		s.documentedFor(t, groupPathItem, "get", "403", s.get(t, retired, "/groups/"+unknownGroup))
	})
}

// TestGetGroupShowsOnlyTheRequestersLimits covers T01.3-AC-04.
func TestGetGroupShowsOnlyTheRequestersLimits(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)

	caps := map[string]string{organizer: "5111", tieHigh: "7222", tieLow: "", earlier: "9333"}
	for account, wantCap := range map[string]any{organizer: float64(5111), tieHigh: float64(7222), tieLow: nil, earlier: float64(9333)} {
		response := s.get(t, account, "/groups/"+viewedGroup)
		s.documentedFor(t, groupPathItem, "get", "200", response)
		var body groupBody
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Limits["groupBudgetVnd"] != float64(3500000) || body.Limits["myCapVnd"] != wantCap {
			t.Fatalf("%s limits = %v, want budget 3500000 and own cap %v", account, body.Limits, wantCap)
		}
		// The lowest cap among the active members is 5111; it names no one.
		if body.Limits["effectiveCapVnd"] != float64(5111) {
			t.Fatalf("%s effectiveCapVnd = %v, want 5111", account, body.Limits["effectiveCapVnd"])
		}
		for other, value := range caps {
			// 5111 is the effective cap, which every member may see.
			if other != account && value != "" && value != "5111" && strings.Contains(response.Body.String(), value) {
				t.Fatalf("%s response contains %s's cap %s: %s", account, other, value, response.Body.String())
			}
		}
	}

	t.Run("a group without a budget reports null", func(t *testing.T) {
		mustExec(t, s.ctx, s.db, `UPDATE travel_groups SET budget_vnd = NULL WHERE id = $1`, viewedGroup)
		response := s.get(t, organizer, "/groups/"+viewedGroup)
		s.documentedFor(t, groupPathItem, "get", "200", response)
		var body groupBody
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Limits["groupBudgetVnd"] != nil {
			t.Fatalf("limits = %v, %v", body.Limits, err)
		}
	})
}
