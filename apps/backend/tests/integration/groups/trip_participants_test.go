//go:build integration

package groupintegration

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

const tripParticipantsPathItem = "paths/groups/trip-participants.yaml"

type participantsBody struct {
	EligibleParticipants []map[string]any `json:"eligibleParticipants"`
	UnavailableMembers   []map[string]any `json:"unavailableMembers"`
	Limits               map[string]any   `json:"limits"`
}

// readParticipants requests the group's trip participants as account and
// checks that the 200 matches the contract.
func (s *groupsServer) readParticipants(t *testing.T, account string) (participantsBody, string) {
	t.Helper()
	response := s.get(t, account, "/groups/"+capGroup+"/trip-participants")
	s.documentedFor(t, tripParticipantsPathItem, "get", "200", response)
	var body participantsBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body, response.Body.String()
}

func participantIDs(members []map[string]any) []string {
	ids := make([]string, len(members))
	for i, member := range members {
		ids[i], _ = member["memberId"].(string)
	}
	return ids
}

// seedTripGroup is seedCapGroup with the group budget and every cap set.
func (s *groupsServer) seedTripGroup(t *testing.T) {
	t.Helper()
	s.seedCapGroup(t, "800000", "600000")
	mustExec(t, s.ctx, s.db, `UPDATE travel_groups SET budget_vnd = 3000000 WHERE id = $1`, capGroup)
	mustExec(t, s.ctx, s.db, `UPDATE group_memberships SET personal_cap_vnd = 1200000 WHERE group_id = $1 AND account_id = $2`, capGroup, capLinh)
}

// TestTripParticipantsListsEveryEligibleMemberWithTheirLimits covers
// T05.1-AC-01.
func TestTripParticipantsListsEveryEligibleMemberWithTheirLimits(t *testing.T) {
	s := newGroupsServer(t)
	s.seedTripGroup(t)

	body, raw := s.readParticipants(t, capMinh)
	if got := participantIDs(body.EligibleParticipants); !sameIDs(got, capLinh, capMinh, capAn) {
		t.Fatalf("eligibleParticipants = %v, want Linh, Minh and An in join order", got)
	}
	for _, participant := range body.EligibleParticipants {
		if len(participant) != 4 || participant["selectedByDefault"] != true {
			t.Fatalf("participant %v, want exactly memberId, displayName, isOrganizer and selectedByDefault: true", participant)
		}
		if participant["isOrganizer"] != (participant["memberId"] == capLinh) {
			t.Fatalf("participant %v has the wrong isOrganizer", participant)
		}
	}
	if body.UnavailableMembers == nil || len(body.UnavailableMembers) != 0 {
		t.Fatalf("unavailableMembers = %v, want an empty array", body.UnavailableMembers)
	}
	if len(body.Limits) != 3 || body.Limits["groupBudgetVnd"] != float64(3000000) ||
		body.Limits["myCapVnd"] != float64(800000) || body.Limits["effectiveCapVnd"] != float64(600000) {
		t.Fatalf("limits = %v, want budget 3000000, own cap 800000 and effective cap 600000", body.Limits)
	}
	if strings.Contains(raw, "1200000") {
		t.Fatalf("response contains Linh's cap: %s", raw)
	}
}

// TestTripParticipantsMovesASuspendedMemberToUnavailableAndBack covers
// T05.1-AC-02.
func TestTripParticipantsMovesASuspendedMemberToUnavailableAndBack(t *testing.T) {
	s := newGroupsServer(t)
	s.seedTripGroup(t)
	mustExec(t, s.ctx, s.db, `UPDATE group_memberships SET personal_cap_vnd = NULL WHERE group_id = $1 AND account_id = $2`, capGroup, capLinh)
	var joinedBefore string
	if err := s.db.QueryRowContext(s.ctx, `SELECT joined_at::text FROM group_memberships WHERE group_id = $1 AND account_id = $2`, capGroup, capAn).Scan(&joinedBefore); err != nil {
		t.Fatal(err)
	}

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, capAn)
	body, raw := s.readParticipants(t, capLinh)
	if got := participantIDs(body.EligibleParticipants); !sameIDs(got, capLinh, capMinh) {
		t.Fatalf("eligibleParticipants = %v, want Linh and Minh", got)
	}
	for _, participant := range body.EligibleParticipants {
		if participant["selectedByDefault"] != true {
			t.Fatalf("participant %v is not selected by default", participant)
		}
	}
	if len(body.UnavailableMembers) != 1 || len(body.UnavailableMembers[0]) != 2 ||
		body.UnavailableMembers[0]["memberId"] != capAn || body.UnavailableMembers[0]["displayName"] != "An" {
		t.Fatalf("unavailableMembers = %v, want only An's memberId and displayName", body.UnavailableMembers)
	}
	if body.Limits["effectiveCapVnd"] != float64(800000) || body.Limits["myCapVnd"] != nil || body.Limits["groupBudgetVnd"] != float64(3000000) {
		t.Fatalf("limits = %v, want effective cap 800000 that excludes An's 600000", body.Limits)
	}
	if strings.Contains(raw, "600000") {
		t.Fatalf("response contains the suspended member's cap: %s", raw)
	}

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'active' WHERE id = $1`, capAn)
	body, _ = s.readParticipants(t, capLinh)
	if got := participantIDs(body.EligibleParticipants); !sameIDs(got, capLinh, capMinh, capAn) {
		t.Fatalf("eligibleParticipants = %v, want Linh, Minh and An after reactivation", got)
	}
	if body.EligibleParticipants[2]["selectedByDefault"] != true || len(body.UnavailableMembers) != 0 || body.Limits["effectiveCapVnd"] != float64(600000) {
		t.Fatalf("body = %+v, want An selected again, nobody unavailable and effective cap 600000", body)
	}

	var joinedAfter string
	var anCap int64
	if err := s.db.QueryRowContext(s.ctx, `SELECT joined_at::text, personal_cap_vnd FROM group_memberships WHERE group_id = $1 AND account_id = $2`,
		capGroup, capAn).Scan(&joinedAfter, &anCap); err != nil || joinedAfter != joinedBefore || anCap != 600000 {
		t.Fatalf("An's membership = (%s, %d, %v), want it unchanged at 600000", joinedAfter, anCap, err)
	}
}

// TestTripParticipantsKeepsTheBudgetWhileTheOrganizerIsSuspended covers
// T05.1-AC-03.
func TestTripParticipantsKeepsTheBudgetWhileTheOrganizerIsSuspended(t *testing.T) {
	s := newGroupsServer(t)
	s.seedTripGroup(t)
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, capLinh)

	body, _ := s.readParticipants(t, capMinh)
	if got := participantIDs(body.EligibleParticipants); !sameIDs(got, capMinh, capAn) {
		t.Fatalf("eligibleParticipants = %v, want Minh and An", got)
	}
	for _, participant := range body.EligibleParticipants {
		if participant["isOrganizer"] != false {
			t.Fatalf("participant %v is marked organizer while the organizer is suspended", participant)
		}
	}
	if got := participantIDs(body.UnavailableMembers); !sameIDs(got, capLinh) || body.UnavailableMembers[0]["displayName"] != "Linh" {
		t.Fatalf("unavailableMembers = %v, want Linh", body.UnavailableMembers)
	}
	if body.Limits["groupBudgetVnd"] != float64(3000000) {
		t.Fatalf("limits = %v, want the group budget kept", body.Limits)
	}
}

// TestTripParticipantsReportsNullLimitsForAGroupWithoutLimits covers
// T05.1-AC-04.
func TestTripParticipantsReportsNullLimitsForAGroupWithoutLimits(t *testing.T) {
	s := newGroupsServer(t)
	response := s.post(t, creator, "application/json", `{"name":"Fresh Trip"}`)
	var created struct {
		GroupID string `json:"groupId"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil || created.GroupID == "" {
		t.Fatalf("create = %d %s, %v", response.Code, response.Body.String(), err)
	}

	read := s.get(t, creator, "/groups/"+created.GroupID+"/trip-participants")
	s.documentedFor(t, tripParticipantsPathItem, "get", "200", read)
	var body participantsBody
	if err := json.Unmarshal(read.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if got := participantIDs(body.EligibleParticipants); !sameIDs(got, creator) || body.EligibleParticipants[0]["isOrganizer"] != true {
		t.Fatalf("eligibleParticipants = %v, want only the organizer", body.EligibleParticipants)
	}
	if len(body.Limits) != 3 || body.Limits["groupBudgetVnd"] != nil || body.Limits["myCapVnd"] != nil || body.Limits["effectiveCapVnd"] != nil {
		t.Fatalf("limits = %v, want all three null", body.Limits)
	}
}

// TestTripParticipantsDeniesAndHidesLikeTheGroupView covers T05.1-AC-05.
func TestTripParticipantsDeniesAndHidesLikeTheGroupView(t *testing.T) {
	s := newGroupsServer(t)
	s.seedTripGroup(t)
	s.addAccount(t, outsider, "Bao", "active")
	target := "/groups/" + capGroup + "/trip-participants"

	s.documentedFor(t, tripParticipantsPathItem, "get", "401", s.get(t, "", target))
	for _, account := range []string{pending, business, admin} {
		s.documentedFor(t, tripParticipantsPathItem, "get", "403", s.get(t, account, target))
	}
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, capAn)
	denied := s.get(t, capAn, target)
	s.documentedFor(t, tripParticipantsPathItem, "get", "403", denied)
	if strings.Contains(denied.Body.String(), "Da Lat Trip") || strings.Contains(denied.Body.String(), "3000000") {
		t.Fatalf("denial leaks the group: %s", denied.Body.String())
	}

	var first *httptest.ResponseRecorder
	for label, request := range map[string]struct{ account, target string }{
		"non-member":                {outsider, target},
		"unknown group":             {capMinh, "/groups/" + unknownGroup + "/trip-participants"},
		"malformed identifier":      {capMinh, "/groups/not-a-uuid/trip-participants"},
		"unknown group, non-member": {outsider, "/groups/" + unknownGroup + "/trip-participants"},
	} {
		response := s.get(t, request.account, request.target)
		s.documentedFor(t, tripParticipantsPathItem, "get", "404", response)
		if first == nil {
			first = response
		} else if response.Body.String() != first.Body.String() || response.Header().Get("Content-Type") != first.Header().Get("Content-Type") {
			t.Fatalf("%s: response differs\n%s\n%s", label, response.Body.String(), first.Body.String())
		}
	}
	for _, leaked := range []string{"Da Lat Trip", "Minh", "Linh", "3000000", "800000", capGroup, capMinh} {
		if strings.Contains(first.Body.String(), leaked) {
			t.Fatalf("not-found problem leaks %q: %s", leaked, first.Body.String())
		}
	}
}

// TestTripParticipantsResponsesAreNeverCached covers T05.1-AC-06; every
// response is also checked against the contract by documentedFor.
func TestTripParticipantsResponsesAreNeverCached(t *testing.T) {
	s := newGroupsServer(t)
	s.seedTripGroup(t)
	target := "/groups/" + capGroup + "/trip-participants"
	for status, response := range map[string]*httptest.ResponseRecorder{
		"200": s.get(t, capMinh, target),
		"401": s.get(t, "", target),
		"403": s.get(t, business, target),
		"404": s.get(t, capMinh, "/groups/"+unknownGroup+"/trip-participants"),
	} {
		s.documentedFor(t, tripParticipantsPathItem, "get", status, response)
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s: Cache-Control = %q", status, got)
		}
	}
}
