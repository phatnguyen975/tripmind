//go:build integration

package groupintegration

import (
	"net/http"
	"strings"
	"testing"
)

// TestJoinRefusesAFullGroup covers T04.3-AC-01.
func TestJoinRefusesAFullGroup(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	fillers := s.fillGroup(t, joinGroup, 20)
	// Suspended members still count toward the 20.
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, fillers[0])
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)
	before := s.membershipSnapshot(t, joinGroup)

	response := s.accept(t, joinChi, token)
	s.documentedFor(t, acceptPathItem, "post", "409", response)
	if !strings.Contains(response.Body.String(), "group-full") || response.Header().Get("Location") != "" {
		t.Fatalf("body = %s, headers = %v; want group-full with no Location", response.Body.String(), response.Header())
	}
	noDetails(t, "full group", response.Body.String())
	if after := s.membershipSnapshot(t, joinGroup); after != before || s.memberCountOf(t, joinGroup) != 20 {
		t.Fatalf("a refused join changed the memberships: %d members\n%s", s.memberCountOf(t, joinGroup), after)
	}

	// A current member of the full group gets their membership back unchanged.
	body := s.wantJoined(t, "200", s.accept(t, joinAn, token))
	if body.MemberCount != 20 || s.membershipSnapshot(t, joinGroup) != before {
		t.Fatalf("a repeat join by a member of a full group changed it: %d members", body.MemberCount)
	}

	// An unusable link is still 404, never 409, for a full group.
	s.documentedFor(t, acceptPathItem, "post", "404", s.accept(t, joinMinh, strings.Repeat("Z", 43)))
}

// TestConcurrentJoinsNeverExceedTwentyMembers covers T04.3-AC-02.
func TestConcurrentJoinsNeverExceedTwentyMembers(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.fillGroup(t, joinGroup, 19)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)

	for round := 1; round <= 25; round++ {
		responses := s.raceAccept(t, token, joinMinh, joinChi)
		var created, full int
		for _, response := range responses {
			switch response.Code {
			case http.StatusCreated:
				created++
			case http.StatusConflict:
				full++
			default:
				t.Fatalf("round %d: status = %d, body %s", round, response.Code, response.Body.String())
			}
		}
		if created != 1 || full != 1 || s.memberCountOf(t, joinGroup) != 20 {
			t.Fatalf("round %d: %d created, %d full, %d members; want 1, 1 and 20", round, created, full, s.memberCountOf(t, joinGroup))
		}
		// Back to 19 members for the next round.
		mustExec(t, s.ctx, s.db, `DELETE FROM group_memberships WHERE group_id = $1 AND account_id IN ($2, $3)`, joinGroup, joinMinh, joinChi)
	}
}

// TestConcurrentJoinsBySameAccountAreOneMembership covers T04.3-AC-03.
func TestConcurrentJoinsBySameAccountAreOneMembership(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)

	for round := 1; round <= 20; round++ {
		responses := s.raceAccept(t, token, joinMinh, joinMinh)
		var created, existing int
		for _, response := range responses {
			switch response.Code {
			case http.StatusCreated:
				created++
			case http.StatusOK:
				existing++
			default:
				t.Fatalf("round %d: status = %d, body %s", round, response.Code, response.Body.String())
			}
		}
		var rows int
		if err := s.db.QueryRowContext(s.ctx, `SELECT count(*) FROM group_memberships WHERE group_id = $1 AND account_id = $2`, joinGroup, joinMinh).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if created != 1 || existing != 1 || rows != 1 {
			t.Fatalf("round %d: %d created, %d existing, %d rows; want 1, 1 and 1", round, created, existing, rows)
		}
		mustExec(t, s.ctx, s.db, `DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, joinGroup, joinMinh)
	}
}
