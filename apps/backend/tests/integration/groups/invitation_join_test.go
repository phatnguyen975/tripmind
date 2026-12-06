//go:build integration

package groupintegration

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// memberView returns the listed member with the account's display name.
func memberView(body groupBody, name string) (available, found bool) {
	for _, member := range body.Members {
		if member.DisplayName == name {
			return member.AvailableForTrips, true
		}
	}
	return false, false
}

// TestJoinAddsAnEligibleMemberWithNoCap covers T04.2-AC-01.
func TestJoinAddsAnEligibleMemberWithNoCap(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)
	linkBefore := s.openInvitation(t, joinGroup)

	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, token))
	s.clock.Set(issueInstant.Add(time.Hour))
	body := s.wantJoined(t, "201", s.accept(t, joinMinh, token))
	if body.GroupID != joinGroup || body.IsOrganizer || body.MemberCount != 4 || len(body.Members) != 4 || body.Limits["myCapVnd"] != nil {
		t.Fatalf("joined group = %+v, want a non-organizer view of 4 members with no personal cap", body)
	}
	if available, found := memberView(body, "Minh"); !found || !available {
		t.Fatalf("members = %+v, want Minh listed as available for trips", body.Members)
	}
	var capVnd *int64
	var joined time.Time
	if err := s.db.QueryRowContext(s.ctx, `SELECT personal_cap_vnd, joined_at FROM group_memberships WHERE group_id = $1 AND account_id = $2`, joinGroup, joinMinh).Scan(&capVnd, &joined); err != nil {
		t.Fatalf("Minh has no stored membership: %v", err)
	}
	if capVnd != nil || !joined.Equal(issueInstant.Add(time.Hour)) {
		t.Fatalf("stored membership cap = %v, joined_at = %v; want no cap and the clock's instant", capVnd, joined)
	}

	status := s.invitationStatus(t, joinLinh, joinGroup)
	s.documentedFor(t, invitationPathItem, "get", "200", status)
	if !strings.Contains(status.Body.String(), `"live":true`) {
		t.Fatalf("Linh's link status = %s, want live", status.Body.String())
	}
	if link := s.openInvitation(t, joinGroup); !sameLink(*link, *linkBefore) {
		t.Fatalf("joining changed the link: %+v, was %+v", link, linkBefore)
	}
}

// TestJoinKeepsTheLinkLiveForOthers covers T04.2-AC-02.
func TestJoinKeepsTheLinkLiveForOthers(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	mustExec(t, s.ctx, s.db, `DELETE FROM group_memberships WHERE group_id = $1 AND account_id = $2`, joinGroup, joinAn)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)
	linkBefore := s.openInvitation(t, joinGroup)

	s.wantJoined(t, "201", s.accept(t, joinMinh, token))
	s.wantJoined(t, "201", s.accept(t, joinAn, token))
	if !s.isMember(t, joinGroup, joinMinh) || !s.isMember(t, joinGroup, joinAn) || s.memberCountOf(t, joinGroup) != 4 {
		t.Fatal("Minh and An are not both members of the group")
	}
	if link := s.openInvitation(t, joinGroup); link == nil || !sameLink(*link, *linkBefore) {
		t.Fatalf("the link changed after two joins: %+v, was %+v", link, linkBefore)
	}
}

// TestJoinByAMemberChangesNothing covers T04.2-AC-03.
func TestJoinByAMemberChangesNothing(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	mustExec(t, s.ctx, s.db, `INSERT INTO group_memberships (group_id, account_id, joined_at, personal_cap_vnd) VALUES ($1, $2, '2026-12-02 09:00:00+00', 800000)`, joinGroup, joinMinh)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)
	before := s.membershipSnapshot(t, joinGroup)

	body := s.wantJoined(t, "200", s.accept(t, joinMinh, token))
	if body.MemberCount != 4 || body.Limits["myCapVnd"] != float64(800000) {
		t.Fatalf("body = %+v, want 4 members and Minh's cap of 800000", body)
	}
	if after := s.membershipSnapshot(t, joinGroup); after != before {
		t.Fatalf("a repeat join changed the memberships:\n%s\nwas\n%s", after, before)
	}
	var rows int
	if err := s.db.QueryRowContext(s.ctx, `SELECT count(*) FROM group_memberships WHERE group_id = $1 AND account_id = $2`, joinGroup, joinMinh).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("Minh has %d membership rows (err %v), want exactly one", rows, err)
	}
}

// TestJoinRefusesEveryUnusableLinkAsPreviewDoes covers T04.2-AC-04.
func TestJoinRefusesEveryUnusableLinkAsPreviewDoes(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	revoked := s.issueLink(t, 0)
	s.documentedFor(t, invitationPathItem, "delete", "204", s.revokeInvitation(t, joinLinh, joinGroup))
	replaced := s.issueLink(t, 0)
	s.issueLink(t, 0)
	never := strings.Repeat("Z", 43)

	before := s.membershipSnapshot(t, joinGroup)
	for label, token := range map[string]string{"revoked": revoked, "replaced": replaced, "never issued": never} {
		joined := s.accept(t, joinMinh, token)
		s.documentedFor(t, acceptPathItem, "post", "404", joined)
		noDetails(t, label, joined.Body.String())
		if previewed := s.preview(t, joinMinh, token); previewed.Body.String() != joined.Body.String() {
			t.Fatalf("%s: join and preview answers differ:\n%s\n%s", label, joined.Body.String(), previewed.Body.String())
		}
		if joined.Header().Get("Location") != "" {
			t.Fatalf("%s: a refused join sets Location", label)
		}
	}
	// A current member holding a revoked link is refused as well.
	s.documentedFor(t, acceptPathItem, "post", "404", s.accept(t, joinAn, revoked))
	if s.isMember(t, joinGroup, joinMinh) || s.membershipSnapshot(t, joinGroup) != before {
		t.Fatal("a refused join changed the memberships")
	}

	// A 1-day link issued at 02:00 UTC, which is 09:00 +07:00, expires at 02:00 UTC the next day.
	s.clock.Set(issueInstant)
	oneDay := s.issueLink(t, 1)
	s.clock.Set(time.Date(2026, 12, 7, 2, 0, 0, 0, time.UTC))
	s.documentedFor(t, acceptPathItem, "post", "404", s.accept(t, joinMinh, oneDay))
	if s.isMember(t, joinGroup, joinMinh) {
		t.Fatal("a join at the expiry instant added Minh")
	}
	s.clock.Set(time.Date(2026, 12, 7, 1, 59, 59, 0, time.UTC))
	s.wantJoined(t, "201", s.accept(t, joinMinh, oneDay))
	if !s.isMember(t, joinGroup, joinMinh) {
		t.Fatal("a join one second before expiry did not add Minh")
	}
}

// TestJoinFollowsTheOrganizersAccount covers T04.2-AC-05.
func TestJoinFollowsTheOrganizersAccount(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 30)

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, joinLinh)
	response := s.accept(t, joinMinh, token)
	s.documentedFor(t, acceptPathItem, "post", "404", response)
	noDetails(t, "suspended organizer", response.Body.String())
	if s.isMember(t, joinGroup, joinMinh) {
		t.Fatal("a join under a suspended organizer added Minh")
	}

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'active' WHERE id = $1`, joinLinh)
	s.wantJoined(t, "201", s.accept(t, joinMinh, token))
	if !s.isMember(t, joinGroup, joinMinh) {
		t.Fatal("Minh is not a member after the organizer was reactivated")
	}
}

// TestJoinChecksRequestsInTheDocumentedOrder covers T04.2-AC-06.
func TestJoinChecksRequestsInTheDocumentedOrder(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)
	before := s.membershipSnapshot(t, joinGroup)

	s.documentedFor(t, acceptPathItem, "post", "401", s.postInvitationAction(t, "acceptance", "", "application/json", tokenJSON(token)))
	for label, account := range map[string]string{"pending": pending, "suspended": suspended, "business": business, "administrator": admin} {
		response := s.postInvitationAction(t, "acceptance", account, "application/json", tokenJSON(token))
		s.documentedFor(t, acceptPathItem, "post", "403", response)
		if !strings.Contains(response.Body.String(), "access-denied") {
			t.Fatalf("%s: body = %s", label, response.Body.String())
		}
	}
	good := strings.Repeat("a", 42)
	for _, test := range []struct {
		name, contentType, body, status string
	}{
		{"malformed JSON", "application/json", `{"token":`, "400"},
		{"wrong media type", "text/plain", tokenJSON(token), "415"},
		{"missing token", "application/json", `{}`, "422"},
		{"unknown field", "application/json", `{"token":"` + token + `","extra":1}`, "422"},
		{"15 characters", "application/json", tokenJSON(good[:15]), "422"},
		{"outside the alphabet", "application/json", tokenJSON(good + "!"), "422"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s.documentedFor(t, acceptPathItem, "post", test.status, s.postInvitationAction(t, "acceptance", joinMinh, test.contentType, test.body))
		})
	}
	if after := s.membershipSnapshot(t, joinGroup); after != before {
		t.Fatalf("a rejected join changed the memberships:\n%s\nwas\n%s", after, before)
	}
}

// TestJoinRechecksTheLinkInsideTheGroupLock covers T04.2-AC-07.
func TestJoinRechecksTheLinkInsideTheGroupLock(t *testing.T) {
	hold := func(t *testing.T, s *groupsServer, revoke bool) func() {
		t.Helper()
		tx, err := s.db.BeginTx(s.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback() })
		if _, err := tx.ExecContext(s.ctx, `SELECT 1 FROM travel_groups WHERE id = $1 FOR UPDATE`, joinGroup); err != nil {
			t.Fatal(err)
		}
		if revoke {
			if _, err := tx.ExecContext(s.ctx, `UPDATE group_invitations SET revoked_at = $2 WHERE group_id = $1 AND revoked_at IS NULL`, joinGroup, issueInstant); err != nil {
				t.Fatal(err)
			}
		}
		return func() {
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}
	run := func(t *testing.T, revoke bool) *httptest.ResponseRecorder {
		s := newGroupsServer(t)
		s.seedInvitationGroup(t)
		s.clock.Set(issueInstant)
		token := s.issueLink(t, 0)
		release := hold(t, s, revoke)
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- s.accept(t, joinMinh, token) }()
		s.waitForBlocked(t, 1)
		select {
		case response := <-done:
			t.Fatalf("the join finished while the lock was held: %d", response.Code)
		case <-time.After(200 * time.Millisecond):
		}
		if s.isMember(t, joinGroup, joinMinh) {
			t.Fatal("Minh joined while the lock was held")
		}
		release()
		response := <-done
		if revoke == s.isMember(t, joinGroup, joinMinh) {
			t.Fatalf("revoke = %v but Minh membership = %v", revoke, s.isMember(t, joinGroup, joinMinh))
		}
		return response
	}

	t.Run("a revocation that commits while the join waits rejects it", func(t *testing.T) {
		response := run(t, true)
		if response.Code != 404 || !strings.Contains(response.Body.String(), "invitation-unusable") {
			t.Fatalf("status = %d, body %s; want 404 invitation-unusable", response.Code, response.Body.String())
		}
	})
	t.Run("a lock holder that changes nothing lets the join apply", func(t *testing.T) {
		response := run(t, false)
		if response.Code != 201 {
			t.Fatalf("status = %d, body %s; want 201", response.Code, response.Body.String())
		}
	})
}

// TestJoinKeepsTheTokenOutOfLogs covers T04.2-AC-08.
func TestJoinKeepsTheTokenOutOfLogs(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)
	stale := strings.Repeat("Q", 43)

	s.wantJoined(t, "201", s.accept(t, joinMinh, token))
	s.wantJoined(t, "200", s.accept(t, joinMinh, token))
	s.documentedFor(t, acceptPathItem, "post", "404", s.accept(t, joinAn, stale))
	s.documentedFor(t, acceptPathItem, "post", "422", s.postInvitationAction(t, "acceptance", joinAn, "application/json", `{"token":"`+token+`","extra":true}`))
	s.documentedFor(t, acceptPathItem, "post", "400", s.postInvitationAction(t, "acceptance", joinAn, "application/json", `{"token":"`+token))
	s.documentedFor(t, acceptPathItem, "post", "415", s.postInvitationAction(t, "acceptance", joinAn, "text/plain", tokenJSON(token)))

	logged := s.logs.String()
	if !strings.Contains(logged, "/group-invitations/acceptance") {
		t.Fatalf("the access log did not record the requests: %q", logged)
	}
	for _, secret := range []string{token, stale} {
		if strings.Contains(logged, secret) {
			t.Fatalf("logs contain an invitation token:\n%s", logged)
		}
	}
}
