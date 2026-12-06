//go:build integration

package groupintegration

import (
	"encoding/json"
	"strings"
	"testing"
)

// Synthetic accounts and group for the effective-cap suite.
const (
	capMinh = "00000000-0000-0000-0000-0000000000b1"
	capAn   = "00000000-0000-0000-0000-0000000000b2"
	capLinh = "00000000-0000-0000-0000-0000000000b3"

	capGroup = "10000000-0000-4000-8000-0000000000b1"
)

// seedCapGroup creates a group of Linh (organizer, no cap), Minh and An with
// the given personal caps; an empty cap means none.
func (s *groupsServer) seedCapGroup(t *testing.T, minhCap, anCap string) {
	t.Helper()
	nullable := func(cap string) string {
		if cap == "" {
			return "NULL"
		}
		return cap
	}
	s.addAccount(t, capLinh, "Linh", "active")
	s.addAccount(t, capMinh, "Minh", "active")
	s.addAccount(t, capAn, "An", "active")
	mustExecTx(t, s.ctx, s.db,
		`INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
			VALUES ('`+capGroup+`', 'Da Lat Trip', '`+capLinh+`', '2026-12-01 10:00:00+00')`,
		`INSERT INTO group_memberships (group_id, account_id, joined_at, personal_cap_vnd) VALUES
			('`+capGroup+`', '`+capLinh+`', '2026-12-01 10:00:00+00', NULL),
			('`+capGroup+`', '`+capMinh+`', '2026-12-01 11:00:00+00', `+nullable(minhCap)+`),
			('`+capGroup+`', '`+capAn+`', '2026-12-01 12:00:00+00', `+nullable(anCap)+`)`,
	)
}

func (s *groupsServer) limitsOf(t *testing.T, account string) (map[string]any, string) {
	t.Helper()
	response := s.get(t, account, "/groups/"+capGroup)
	s.documentedFor(t, groupPathItem, "get", "200", response)
	var body groupBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Limits, response.Body.String()
}

// TestGetGroupShowsTheLowestCapWithoutNamingItsOwner covers T02.1-AC-01.
func TestGetGroupShowsTheLowestCapWithoutNamingItsOwner(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "800000", "600000")

	linh, raw := s.limitsOf(t, capLinh)
	if linh["myCapVnd"] != nil || linh["effectiveCapVnd"] != float64(600000) {
		t.Fatalf("Linh limits = %v, want myCapVnd null and effectiveCapVnd 600000", linh)
	}
	if strings.Contains(raw, "800000") {
		t.Fatalf("Linh's response contains Minh's cap: %s", raw)
	}
	var body struct {
		Members []map[string]any `json:"members"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil || len(body.Members) != 3 {
		t.Fatalf("members = %v, %v", body.Members, err)
	}
	for _, member := range body.Members {
		if len(member) != 4 {
			t.Fatalf("member %v has fields beyond memberId, displayName, isOrganizer and availableForTrips", member)
		}
	}

	minh, _ := s.limitsOf(t, capMinh)
	if minh["myCapVnd"] != float64(800000) || minh["effectiveCapVnd"] != float64(600000) {
		t.Fatalf("Minh limits = %v, want myCapVnd 800000 and effectiveCapVnd 600000", minh)
	}
	// The requester's own cap counts when it is the lowest.
	mustExec(t, s.ctx, s.db, `UPDATE group_memberships SET personal_cap_vnd = 300000 WHERE group_id = $1 AND account_id = $2`, capGroup, capMinh)
	if own, _ := s.limitsOf(t, capMinh); own["effectiveCapVnd"] != float64(300000) {
		t.Fatalf("Minh limits = %v, want his own lowest cap 300000", own)
	}
}

// TestEffectiveCapIgnoresMembersWhoAreNotActive covers T02.1-AC-02.
func TestEffectiveCapIgnoresMembersWhoAreNotActive(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "", "")
	if limits, _ := s.limitsOf(t, capLinh); limits["effectiveCapVnd"] != nil {
		t.Fatalf("limits = %v, want effectiveCapVnd null when no member set a cap", limits)
	}

	mustExec(t, s.ctx, s.db, `UPDATE group_memberships SET personal_cap_vnd = 500000 WHERE group_id = $1 AND account_id = $2`, capGroup, capMinh)
	mustExec(t, s.ctx, s.db, `UPDATE group_memberships SET personal_cap_vnd = 900000 WHERE group_id = $1 AND account_id = $2`, capGroup, capAn)
	if limits, _ := s.limitsOf(t, capLinh); limits["effectiveCapVnd"] != float64(500000) {
		t.Fatalf("limits = %v, want 500000", limits)
	}

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, capMinh)
	suspended, _ := s.limitsOf(t, capLinh)
	if suspended["effectiveCapVnd"] != float64(900000) {
		t.Fatalf("limits = %v, want Minh's cap ignored while suspended", suspended)
	}
	// The same rule marks the suspended member as unavailable for trips.
	var body groupBody
	if err := json.Unmarshal(s.get(t, capLinh, "/groups/"+capGroup).Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, member := range body.Members {
		if member.AvailableForTrips != (member.MemberID != capMinh) {
			t.Fatalf("member %s availableForTrips = %t", member.MemberID, member.AvailableForTrips)
		}
	}

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'active' WHERE id = $1`, capMinh)
	if limits, _ := s.limitsOf(t, capLinh); limits["effectiveCapVnd"] != float64(500000) {
		t.Fatalf("limits = %v, want 500000 after reactivation", limits)
	}

}
