//go:build integration

package groupintegration

import (
	"context"
	"errors"
	"sort"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

const (
	saigonWeekend = "20000000-0000-4000-8000-000000000031"
	danangTrip    = "20000000-0000-4000-8000-000000000032"
	baosGroup     = "20000000-0000-4000-8000-000000000033"
)

// seedMemberGroups gives Linh two groups, Saigon Weekend that she organizes and
// Da Nang Trip that Minh organizes, and gives Bao a group of their own with no
// other member. An has an account but no group.
func (s *groupsServer) seedMemberGroups(t *testing.T) {
	t.Helper()
	s.addAccount(t, capLinh, "Linh", "active")
	s.addAccount(t, capMinh, "Minh", "active")
	s.addAccount(t, capAn, "An", "active")
	s.addAccount(t, outsider, "Bao", "active")
	s.seedGroup(t, saigonWeekend, "Saigon Weekend", capLinh, "2026-12-01 10:00:00+00")
	s.seedGroup(t, danangTrip, "Da Nang Trip", capMinh, "2026-12-02 10:00:00+00")
	s.join(t, danangTrip, capLinh, "2026-12-03 10:00:00+00")
	s.seedGroup(t, baosGroup, "Hue Getaway", outsider, "2026-12-04 10:00:00+00")
}

func (s *groupsServer) eligibleGroupIDs(t *testing.T, account string) []string {
	t.Helper()
	ids, err := s.planning().EligibleGroupIDs(context.Background(), activeActor(account))
	if err != nil {
		t.Fatalf("EligibleGroupIDs as %s: %v", account, err)
	}
	sort.Strings(ids)
	return ids
}

// TestEligibleGroupIDsListsEveryGroupOfTheActor covers T06.1-AC-01.
func TestEligibleGroupIDsListsEveryGroupOfTheActor(t *testing.T) {
	s := newGroupsServer(t)
	s.seedMemberGroups(t)

	if got := s.eligibleGroupIDs(t, capLinh); !sameIDs(got, saigonWeekend, danangTrip) {
		t.Fatalf("Linh's groups = %v, want Saigon Weekend and Da Nang Trip", got)
	}
	if got := s.eligibleGroupIDs(t, outsider); !sameIDs(got, baosGroup) {
		t.Fatalf("Bao's groups = %v, want only their own group", got)
	}
}

// TestEligibleGroupIDsFollowsMembershipChanges covers T06.1-AC-02.
func TestEligibleGroupIDsFollowsMembershipChanges(t *testing.T) {
	s := newGroupsServer(t)
	s.seedMemberGroups(t)

	mustExec(t, s.ctx, s.db, `DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, danangTrip, capLinh)
	if got := s.eligibleGroupIDs(t, capLinh); !sameIDs(got, saigonWeekend) {
		t.Fatalf("Linh's groups after leaving = %v, want only Saigon Weekend", got)
	}

	got := s.eligibleGroupIDs(t, capAn)
	if got == nil || len(got) != 0 {
		t.Fatalf("An's groups = %#v, want an empty non-nil list", got)
	}
}

// TestEligibleGroupIDsDeniesAnActorWhoIsNotEligible covers T06.1-AC-03.
func TestEligibleGroupIDsDeniesAnActorWhoIsNotEligible(t *testing.T) {
	s := newGroupsServer(t)
	s.seedMemberGroups(t)

	for _, actor := range []groups.Actor{
		{},
		{AccountID: capLinh, Role: "member", Status: "suspended"},
		{AccountID: pending, Role: "member", Status: "pending_activation"},
		{AccountID: business, Role: "business", Status: "active"},
		{AccountID: admin, Role: "admin", Status: "active"},
	} {
		ids, err := s.planning().EligibleGroupIDs(context.Background(), actor)
		_, readErr := s.planning().Read(context.Background(), actor, saigonWeekend)
		if !errors.Is(err, groups.ErrAccessDenied) || err != readErr || len(ids) != 0 {
			t.Fatalf("%+v: (%v, %v), want the same denial as Read and no data", actor, ids, err)
		}
	}
}
