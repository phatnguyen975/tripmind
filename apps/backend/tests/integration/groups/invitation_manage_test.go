//go:build integration

package groupintegration

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func (s *groupsServer) invitationStatus(t *testing.T, account, group string) *httptest.ResponseRecorder {
	t.Helper()
	return s.invite(t, http.MethodGet, account, group, "", "")
}

func (s *groupsServer) revokeInvitation(t *testing.T, account, group string) *httptest.ResponseRecorder {
	t.Helper()
	return s.invite(t, http.MethodDelete, account, group, "", "")
}

// wantStatus checks the exact status body an organizer reads.
func (s *groupsServer) wantStatus(t *testing.T, group, want string) {
	t.Helper()
	response := s.invitationStatus(t, organizer, group)
	s.documentedFor(t, invitationPathItem, "get", "200", response)
	if response.Body.String() != want {
		t.Fatalf("status body = %s, want %s", response.Body.String(), want)
	}
}

// encodings lists every plain way a token's SHA-256 digest could be written.
func encodings(token string) []string {
	sum := sha256.Sum256([]byte(token))
	return []string{
		hex.EncodeToString(sum[:]), strings.ToUpper(hex.EncodeToString(sum[:])),
		base64.StdEncoding.EncodeToString(sum[:]), base64.RawStdEncoding.EncodeToString(sum[:]),
		base64.URLEncoding.EncodeToString(sum[:]), base64.RawURLEncoding.EncodeToString(sum[:]),
	}
}

// TestInvitationStatusReportsLivenessWithoutTheToken covers T03.2-AC-01.
func TestInvitationStatusReportsLivenessWithoutTheToken(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)

	s.wantStatus(t, viewedGroup, `{"live":false,"expiresAt":null}`)

	token := issued(t, s.issue(t, organizer, viewedGroup, "")).Token
	s.wantStatus(t, viewedGroup, `{"live":true,"expiresAt":"2026-12-13T02:00:00Z"}`)
	body := s.invitationStatus(t, organizer, viewedGroup).Body.String()
	for _, secret := range append(encodings(token), token) {
		if strings.Contains(body, secret) {
			t.Fatalf("the status body contains the token or its digest %q: %s", secret, body)
		}
	}

	s.clock.Set(time.Date(2026, 12, 13, 1, 59, 59, 0, time.UTC))
	s.wantStatus(t, viewedGroup, `{"live":true,"expiresAt":"2026-12-13T02:00:00Z"}`)
	for _, at := range []time.Time{time.Date(2026, 12, 13, 2, 0, 0, 0, time.UTC), time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)} {
		s.clock.Set(at)
		s.wantStatus(t, viewedGroup, `{"live":false,"expiresAt":null}`)
	}
	// The expired link was never revoked, so reading it changed nothing.
	if open := s.openInvitation(t, viewedGroup); open == nil {
		t.Fatal("reading the status revoked the expired link")
	}
}

// TestRevokeInvitationEndsTheLiveLinkAndIsRepeatable covers T03.2-AC-02.
func TestRevokeInvitationEndsTheLiveLinkAndIsRepeatable(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)
	issued(t, s.issue(t, organizer, viewedGroup, ""))

	s.clock.Set(issueInstant.Add(time.Hour))
	response := s.revokeInvitation(t, organizer, viewedGroup)
	s.documentedFor(t, invitationPathItem, "delete", "204", response)
	if response.Body.Len() != 0 {
		t.Fatalf("body = %q, want none", response.Body.String())
	}
	rows := s.invitationRows(t, viewedGroup)
	if len(rows) != 1 || !rows[0].RevokedAt.Valid || !rows[0].RevokedAt.Time.Equal(issueInstant.Add(time.Hour)) {
		t.Fatalf("rows = %+v, want the link revoked at the clock instant", rows)
	}
	s.wantStatus(t, viewedGroup, `{"live":false,"expiresAt":null}`)

	s.documentedFor(t, invitationPathItem, "delete", "204", s.revokeInvitation(t, organizer, viewedGroup))
	if again := s.invitationRows(t, viewedGroup); len(again) != 1 || !again[0].RevokedAt.Time.Equal(rows[0].RevokedAt.Time) {
		t.Fatalf("a second revoke changed the link: %+v", again)
	}

	// A link that expired without being revoked is still the open link.
	s.clock.Set(issueInstant.Add(2 * time.Hour))
	issued(t, s.issue(t, organizer, viewedGroup, `{"expiresInDays":1}`))
	s.clock.Set(issueInstant.AddDate(0, 0, 2))
	s.wantStatus(t, viewedGroup, `{"live":false,"expiresAt":null}`)
	if s.openInvitation(t, viewedGroup) == nil {
		t.Fatal("the expired link should still be open before the revoke")
	}
	s.documentedFor(t, invitationPathItem, "delete", "204", s.revokeInvitation(t, organizer, viewedGroup))
	if s.openInvitation(t, viewedGroup) != nil {
		t.Fatal("the revoke left the expired link open")
	}

	// A group that never had a link, and another group's link, stay untouched.
	hidden := s.invitationRows(t, hiddenGroup)
	s.documentedFor(t, invitationPathItem, "delete", "204", s.revokeInvitation(t, outsider, hiddenGroup))
	if len(hidden) != 0 || len(s.invitationRows(t, hiddenGroup)) != 0 {
		t.Fatal("revoking a group without a link stored or changed a row")
	}
}

// TestInvitationStatusAndRevokeAreOrganizerOnly covers T03.2-AC-03.
func TestInvitationStatusAndRevokeAreOrganizerOnly(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)
	token := issued(t, s.issue(t, organizer, viewedGroup, "")).Token
	before := s.invitationRows(t, viewedGroup)

	type call func(*testing.T, string, string) *httptest.ResponseRecorder
	for method, run := range map[string]call{"get": s.invitationStatus, "delete": s.revokeInvitation} {
		t.Run(method, func(t *testing.T) {
			notOrganizer := run(t, earlier, viewedGroup)
			s.documentedFor(t, invitationPathItem, method, "403", notOrganizer)
			if !strings.Contains(notOrganizer.Body.String(), "organizer-required") {
				t.Fatalf("body = %s", notOrganizer.Body.String())
			}
			var first *httptest.ResponseRecorder
			for label, request := range map[string][2]string{
				"non-member": {outsider, viewedGroup}, "unknown group": {earlier, unknownGroup},
				"another group": {earlier, hiddenGroup}, "malformed identifier": {earlier, "not-a-uuid"},
			} {
				response := run(t, request[0], request[1])
				s.documentedFor(t, invitationPathItem, method, "404", response)
				if first == nil {
					first = response
				} else if response.Body.String() != first.Body.String() {
					t.Fatalf("%s: body differs from the other 404 responses\n%s\n%s", label, response.Body.String(), first.Body.String())
				}
			}
			s.documentedFor(t, invitationPathItem, method, "401", run(t, "", viewedGroup))
			for _, account := range []string{admin, suspended, business, pending, retired} {
				response := run(t, account, viewedGroup)
				s.documentedFor(t, invitationPathItem, method, "403", response)
				if !strings.Contains(response.Body.String(), "access-denied") {
					t.Fatalf("account %s: body = %s", account, response.Body.String())
				}
			}
			after := s.invitationRows(t, viewedGroup)
			if len(after) != len(before) || after[0].RevokedAt.Valid || !bytes.Equal(after[0].Digest, digestOf(token)) {
				t.Fatalf("a refused request changed the link: %+v", after)
			}
		})
	}

	// Allowed requests run after the refusals so the logs cover both paths.
	s.wantStatus(t, viewedGroup, `{"live":true,"expiresAt":"2026-12-13T02:00:00Z"}`)
	s.documentedFor(t, invitationPathItem, "delete", "204", s.revokeInvitation(t, organizer, viewedGroup))
	if logs := s.logs.String(); logs == "" || strings.Contains(logs, token) {
		t.Fatalf("logs must be captured and free of the issued token:\n%s", logs)
	}
}

// TestInvitationRevokeWaitsForTheGroupRowLock covers T03.2-AC-04.
func TestInvitationRevokeWaitsForTheGroupRowLock(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)
	hold := func() func() {
		tx, err := s.db.BeginTx(s.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback() })
		if _, err := tx.ExecContext(s.ctx, `SELECT 1 FROM travel_groups WHERE id = $1 FOR UPDATE`, viewedGroup); err != nil {
			t.Fatal(err)
		}
		return func() {
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Run("a revocation waits while another transaction holds the lock, then applies", func(t *testing.T) {
		issued(t, s.issue(t, organizer, viewedGroup, ""))
		release := hold()
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- s.revokeInvitation(t, organizer, viewedGroup) }()
		s.waitForBlocked(t, 1)
		select {
		case response := <-done:
			t.Fatalf("the revocation finished while the lock was held: %d", response.Code)
		case <-time.After(200 * time.Millisecond):
		}
		if s.openInvitation(t, viewedGroup) == nil {
			t.Fatal("the link was revoked while the lock was held")
		}
		release()
		s.documentedFor(t, invitationPathItem, "delete", "204", <-done)
		if s.openInvitation(t, viewedGroup) != nil {
			t.Fatal("the revocation did not apply after the lock was released")
		}
	})

	t.Run("a revocation and an issue submitted together apply one at a time", func(t *testing.T) {
		issued(t, s.issue(t, organizer, viewedGroup, ""))
		release := hold()
		var wg sync.WaitGroup
		var revoked, issuedResponse *httptest.ResponseRecorder
		wg.Add(2)
		go func() { defer wg.Done(); revoked = s.revokeInvitation(t, organizer, viewedGroup) }()
		go func() { defer wg.Done(); issuedResponse = s.issue(t, organizer, viewedGroup, "") }()
		s.waitForBlocked(t, 2)
		release()
		wg.Wait()
		s.documentedFor(t, invitationPathItem, "delete", "204", revoked)
		s.documentedFor(t, invitationPathItem, "post", "201", issuedResponse)

		open := s.openInvitations(t, viewedGroup)
		if open > 1 {
			t.Fatalf("%d open links after a revoke and an issue together, want at most one", open)
		}
		// Either order is valid: revoke then issue leaves the new link open,
		// issue then revoke leaves none. Never the old link, never both.
		if link := s.openInvitation(t, viewedGroup); link != nil && !bytes.Equal(link.Digest, digestOf(issued(t, issuedResponse).Token)) {
			t.Fatal("the open link is not the one just issued")
		}
	})
}
