//go:build integration

package groupintegration

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// TestPreviewShowsOnlyTheNameAndCount covers T04.1-AC-01.
func TestPreviewShowsOnlyTheNameAndCount(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)
	membersBefore, linksBefore := s.membershipSnapshot(t, joinGroup), s.invitationRows(t, joinGroup)

	want := `{"groupName":"Saigon Weekend","memberCount":3}`
	for range 2 {
		response := s.preview(t, joinMinh, token)
		s.documentedFor(t, previewPathItem, "post", "200", response)
		if response.Body.String() != want {
			t.Fatalf("body = %s, want exactly %s", response.Body.String(), want)
		}
	}
	if got := s.membershipSnapshot(t, joinGroup); got != membersBefore {
		t.Fatalf("a preview changed the memberships:\n%s\nwas\n%s", got, membersBefore)
	}
	if after := s.invitationRows(t, joinGroup); len(after) != len(linksBefore) || !sameLink(after[0], linksBefore[0]) {
		t.Fatalf("a preview changed the link: %+v, was %+v", after, linksBefore)
	}
	if s.isMember(t, joinGroup, joinMinh) {
		t.Fatal("previewing made Minh a member")
	}

	// A suspended member is still counted.
	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, joinBao)
	response := s.preview(t, joinMinh, token)
	s.documentedFor(t, previewPathItem, "post", "200", response)
	if response.Body.String() != want {
		t.Fatalf("with a suspended member, body = %s, want %s", response.Body.String(), want)
	}

	// A current member previewing the same token also receives 200.
	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinAn, token))
}

// TestPreviewAnswersEveryUnusableLinkAlike covers T04.1-AC-02.
func TestPreviewAnswersEveryUnusableLinkAlike(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)

	s.clock.Set(issueInstant)
	revoked := s.issueLink(t, 0)
	s.documentedFor(t, invitationPathItem, "delete", "204", s.revokeInvitation(t, joinLinh, joinGroup))
	replaced := s.issueLink(t, 0)
	live := s.issueLink(t, 1) // replaces the previous one
	never := strings.Repeat("Z", 43)

	// The 1-day link, one second before and at its expiry instant.
	expiry := issueInstant.Add(24 * time.Hour)
	s.clock.Set(expiry.Add(-time.Second))
	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, live))
	s.clock.Set(expiry)

	var bodies []string
	for label, token := range map[string]string{"revoked": revoked, "replaced": replaced, "expired": live, "never issued": never} {
		response := s.preview(t, joinMinh, token)
		s.documentedFor(t, previewPathItem, "post", "404", response)
		noDetails(t, label, response.Body.String())
		bodies = append(bodies, response.Body.String())
	}
	for _, body := range bodies[1:] {
		if body != bodies[0] {
			t.Fatalf("unusable responses differ:\n%s\n%s", bodies[0], body)
		}
	}
	if s.isMember(t, joinGroup, joinMinh) {
		t.Fatal("a refused preview made Minh a member")
	}
}

// TestPreviewFollowsTheOrganizersAccount covers T04.1-AC-03.
func TestPreviewFollowsTheOrganizersAccount(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 30)

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, joinLinh)
	response := s.preview(t, joinMinh, token)
	s.documentedFor(t, previewPathItem, "post", "404", response)
	noDetails(t, "suspended organizer", response.Body.String())
	unknown := s.preview(t, joinMinh, strings.Repeat("Z", 43))
	if response.Body.String() != unknown.Body.String() {
		t.Fatalf("a suspended organizer is distinguishable:\n%s\n%s", response.Body.String(), unknown.Body.String())
	}

	mustExec(t, s.ctx, s.db, `UPDATE accounts SET status = 'active' WHERE id = $1`, joinLinh)
	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, token))
}

// TestPreviewChecksRequestsInTheDocumentedOrder covers T04.1-AC-04.
func TestPreviewChecksRequestsInTheDocumentedOrder(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)

	// Signed out, and every account that cannot use groups, fail before the
	// body is read, even when it holds a usable token.
	s.documentedFor(t, previewPathItem, "post", "401", s.postInvitationAction(t, "preview", "", "application/json", tokenJSON(token)))
	for label, account := range map[string]string{"pending": pending, "suspended": suspended, "business": business, "administrator": admin} {
		response := s.postInvitationAction(t, "preview", account, "application/json", tokenJSON(token))
		s.documentedFor(t, previewPathItem, "post", "403", response)
		noDetails(t, label, response.Body.String())
	}

	good := strings.Repeat("a", 42)
	for _, test := range []struct {
		name, contentType, body string
		status, pointer         string
	}{
		{"malformed JSON", "application/json", `{"token":`, "400", ""},
		{"wrong media type", "text/plain", tokenJSON(token), "415", ""},
		{"missing token", "application/json", `{}`, "422", "/token"},
		{"unknown field", "application/json", `{"token":"` + token + `","extra":1}`, "422", "/extra"},
		{"15 characters", "application/json", tokenJSON(good[:15]), "422", "/token"},
		{"129 characters", "application/json", tokenJSON(strings.Repeat("a", 129)), "422", "/token"},
		{"outside the alphabet", "application/json", tokenJSON(good + "!"), "422", "/token"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := s.postInvitationAction(t, "preview", joinMinh, test.contentType, test.body)
			s.documentedFor(t, previewPathItem, "post", test.status, response)
			noDetails(t, test.name, response.Body.String())
			if test.pointer != "" && !strings.Contains(response.Body.String(), `"pointer":"`+test.pointer+`"`) {
				t.Fatalf("body = %s, want an issue on %s", response.Body.String(), test.pointer)
			}
		})
	}
	if s.isMember(t, joinGroup, joinMinh) {
		t.Fatal("a rejected preview made Minh a member")
	}
}

// TestPreviewKeepsTheTokenOutOfLogs covers T04.1-AC-05.
func TestPreviewKeepsTheTokenOutOfLogs(t *testing.T) {
	s := newGroupsServer(t)
	s.seedInvitationGroup(t)
	s.clock.Set(issueInstant)
	token := s.issueLink(t, 0)
	stale := strings.Repeat("Q", 43)

	s.documentedFor(t, previewPathItem, "post", "200", s.preview(t, joinMinh, token))
	s.documentedFor(t, previewPathItem, "post", "404", s.preview(t, joinMinh, stale))
	s.documentedFor(t, previewPathItem, "post", "422", s.postInvitationAction(t, "preview", joinMinh, "application/json", `{"token":"`+token+`","extra":true}`))
	s.documentedFor(t, previewPathItem, "post", "400", s.postInvitationAction(t, "preview", joinMinh, "application/json", `{"token":"`+token))
	s.documentedFor(t, previewPathItem, "post", "415", s.postInvitationAction(t, "preview", joinMinh, "text/plain", tokenJSON(token)))

	logged := s.logs.String()
	if !strings.Contains(logged, "/group-invitations/preview") {
		t.Fatalf("the access log did not record the requests: %q", logged)
	}
	for _, secret := range []string{token, stale} {
		if strings.Contains(logged, secret) {
			t.Fatalf("logs contain an invitation token:\n%s", logged)
		}
	}
}

// sameLink reports whether two stored links are identical.
func sameLink(a, b invitationRow) bool {
	return a.CreatedBy == b.CreatedBy && bytes.Equal(a.Digest, b.Digest) && a.CreatedAt.Equal(b.CreatedAt) &&
		a.ExpiresAt.Equal(b.ExpiresAt) && a.RevokedAt == b.RevokedAt
}
