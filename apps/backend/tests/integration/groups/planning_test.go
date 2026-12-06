//go:build integration

package groupintegration

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

func (s *groupsServer) planning() groups.GroupPlanning {
	return groups.GroupPlanning{Store: postgres.TravelGroups{Pool: s.pool}}
}

func activeActor(account string) groups.Actor {
	return groups.Actor{AccountID: account, Role: "member", Status: "active"}
}

func (s *groupsServer) readPlanning(t *testing.T, account string) groups.PlanningInputs {
	t.Helper()
	inputs, err := s.planning().Read(context.Background(), activeActor(account), capGroup)
	if err != nil {
		t.Fatalf("Read as %s: %v", account, err)
	}
	return inputs
}

func capOf(member groups.PlanningMember) any {
	if member.PersonalCapVnd == nil {
		return nil
	}
	return *member.PersonalCapVnd
}

func budgetOf(inputs groups.PlanningInputs) any {
	if inputs.GroupBudgetVnd == nil {
		return nil
	}
	return *inputs.GroupBudgetVnd
}

func planningIDs(inputs groups.PlanningInputs) []string {
	ids := make([]string, len(inputs.Members))
	for i, member := range inputs.Members {
		ids[i] = member.AccountID
	}
	return ids
}

// TestPlanningSuppliesMembershipBudgetAndCaps covers T05.2-AC-01.
func TestPlanningSuppliesMembershipBudgetAndCaps(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "800000", "600000")
	mustExec(t, s.ctx, s.db, `UPDATE travel_groups SET budget_vnd = 3000000 WHERE id = $1`, capGroup)

	inputs := s.readPlanning(t, capMinh)
	if budgetOf(inputs) != int64(3000000) {
		t.Fatalf("budget = %v, want 3000000", budgetOf(inputs))
	}
	if !sameIDs(planningIDs(inputs), capLinh, capMinh, capAn) {
		t.Fatalf("members = %v, want Linh, Minh and An in that order", planningIDs(inputs))
	}
	want := []struct {
		name      string
		organizer bool
		cap       any
	}{{"Linh", true, nil}, {"Minh", false, int64(800000)}, {"An", false, int64(600000)}}
	for i, member := range inputs.Members {
		if member.DisplayName != want[i].name || member.IsOrganizer != want[i].organizer || !member.Eligible || capOf(member) != want[i].cap {
			t.Fatalf("member %d = %+v, want %+v, eligible, with cap %v", i, member, want[i], want[i].cap)
		}
	}
}

// TestPlanningReportsASuspendedMemberWithoutACap covers T05.2-AC-02.
func TestPlanningReportsASuspendedMemberWithoutACap(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "800000", "600000")

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, capAn)
	inputs := s.readPlanning(t, capMinh)
	if !sameIDs(planningIDs(inputs), capLinh, capMinh, capAn) {
		t.Fatalf("members = %v, want An still listed", planningIDs(inputs))
	}
	an := inputs.Members[2]
	if an.Eligible || an.PersonalCapVnd != nil || an.DisplayName != "An" {
		t.Fatalf("An = %+v, want not eligible with no cap", an)
	}
	if !inputs.Members[0].Eligible || !inputs.Members[1].Eligible || capOf(inputs.Members[0]) != nil || capOf(inputs.Members[1]) != int64(800000) {
		t.Fatalf("Linh and Minh = %+v, want them unchanged", inputs.Members[:2])
	}

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'active' WHERE id = $1`, capAn)
	an = s.readPlanning(t, capMinh).Members[2]
	if !an.Eligible || capOf(an) != int64(600000) {
		t.Fatalf("An after reactivation = %+v, want eligible with cap 600000", an)
	}

	// A suspended organizer stays first and is listed without a cap.
	mustExec(t, s.ctx, s.db, `UPDATE group_memberships SET personal_cap_vnd = 1200000 WHERE group_id = $1 AND account_id = $2`, capGroup, capLinh)
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, capLinh)
	linh := s.readPlanning(t, capMinh).Members[0]
	if linh.AccountID != capLinh || !linh.IsOrganizer || linh.Eligible || linh.PersonalCapVnd != nil {
		t.Fatalf("suspended organizer = %+v, want first, organizer, not eligible and no cap", linh)
	}
}

// TestPlanningReadsCurrentValuesAfterEveryChange covers T05.2-AC-03.
func TestPlanningReadsCurrentValuesAfterEveryChange(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "800000", "600000")
	target := "/groups/" + capGroup

	if got := budgetOf(s.readPlanning(t, capMinh)); got != nil {
		t.Fatalf("budget = %v, want none for a group whose budget was never set", got)
	}

	s.documentedFor(t, myCapPathItem, "put", "200", s.putCap(t, capMinh, target+"/my-cap", `{"personalCapVnd":700000}`))
	if got := capOf(s.readPlanning(t, capMinh).Members[1]); got != int64(700000) {
		t.Fatalf("Minh's cap = %v after changing it, want 700000", got)
	}
	s.documentedFor(t, myCapPathItem, "put", "200", s.putCap(t, capMinh, target+"/my-cap", `{"personalCapVnd":null}`))
	if got := capOf(s.readPlanning(t, capMinh).Members[1]); got != nil {
		t.Fatalf("Minh's cap = %v after clearing it, want none", got)
	}

	s.documentedFor(t, groupPathItem, "patch", "200", s.patch(t, capLinh, target, `{"groupBudgetVnd":3500000}`))
	if got := budgetOf(s.readPlanning(t, capMinh)); got != int64(3500000) {
		t.Fatalf("budget = %v after the organizer changed it, want 3500000", got)
	}
}

// TestPlanningAuthorizesTheActorLikeTheGroupView covers T05.2-AC-04.
func TestPlanningAuthorizesTheActorLikeTheGroupView(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "800000", "600000")
	s.addAccount(t, outsider, "Bao", "active")

	for label, request := range map[string]struct{ account, group string }{
		"non-member":           {outsider, capGroup},
		"unknown group":        {capMinh, unknownGroup},
		"malformed identifier": {capMinh, "not-a-uuid"},
		"unknown, non-member":  {outsider, unknownGroup},
	} {
		inputs, err := s.planning().Read(context.Background(), activeActor(request.account), request.group)
		if !errors.Is(err, groups.ErrGroupNotFound) || len(inputs.Members) != 0 || inputs.GroupBudgetVnd != nil {
			t.Fatalf("%s: (%+v, %v), want ErrGroupNotFound and no data", label, inputs, err)
		}
	}
	// The error is the same value in every case, so nothing tells them apart.
	_, first := s.planning().Read(context.Background(), activeActor(outsider), capGroup)
	_, second := s.planning().Read(context.Background(), activeActor(capMinh), "not-a-uuid")
	if first == nil || first.Error() != second.Error() {
		t.Fatalf("errors differ: %v and %v", first, second)
	}

	for _, actor := range []groups.Actor{
		{},
		{AccountID: capMinh, Role: "member", Status: "suspended"},
		{AccountID: pending, Role: "member", Status: "pending_activation"},
		{AccountID: business, Role: "business", Status: "active"},
		{AccountID: admin, Role: "admin", Status: "active"},
	} {
		_, err := s.planning().Read(context.Background(), actor, capGroup)
		if !errors.Is(err, groups.ErrAccessDenied) {
			t.Fatalf("%+v: error = %v, want ErrAccessDenied", actor, err)
		}
	}
}

// TestNoGroupHttpResponseCarriesAnotherMembersCap covers T05.2-AC-05. The
// planning operation has no route; the existing group operations keep
// showing only the requester's own cap and the unattributed effective cap.
func TestNoGroupHttpResponseCarriesAnotherMembersCap(t *testing.T) {
	s := newGroupsServer(t)
	s.seedCapGroup(t, "500000", "777777")
	mustExec(t, s.ctx, s.db, `UPDATE group_memberships SET personal_cap_vnd = 1234567 WHERE group_id = $1 AND account_id = $2`, capGroup, capLinh)
	target := "/groups/" + capGroup

	responses := map[string]string{
		"get group":         s.get(t, capMinh, target).Body.String(),
		"trip participants": s.get(t, capMinh, target+"/trip-participants").Body.String(),
		"my cap":            s.putCap(t, capMinh, target+"/my-cap", `{"personalCapVnd":500000}`).Body.String(),
		"update group":      s.patch(t, capLinh, target, `{"name":"Da Lat Trip"}`).Body.String(),
	}
	for name, body := range responses {
		for _, other := range []string{"777777"} {
			if strings.Contains(body, other) {
				t.Fatalf("%s response contains another member's cap %s: %s", name, other, body)
			}
		}
	}
	if strings.Contains(responses["get group"], "1234567") || strings.Contains(responses["trip participants"], "1234567") || strings.Contains(responses["my cap"], "1234567") {
		t.Fatalf("a member's response contains the organizer's cap: %v", responses)
	}

	for _, path := range []string{"/planning", "/planning-inputs", "/members", "/caps"} {
		if response := s.get(t, capMinh, target+path); response.Code != 404 || strings.Contains(response.Body.String(), "777777") {
			t.Fatalf("GET %s = %d %s, want no such route", path, response.Code, response.Body.String())
		}
	}
}
