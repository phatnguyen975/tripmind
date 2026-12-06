//go:build integration

package groupintegration

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestIssueInvitationStoresOnlyTheDigest covers T03.1-AC-01.
func TestIssueInvitationStoresOnlyTheDigest(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	wantExpiry := "2026-12-13T02:00:00Z"

	seen := map[string]bool{}
	for label, body := range map[string]string{"no body": "", "empty object": `{}`, "explicit default": `{"expiresInDays": 7}`} {
		s.clock.Set(issueInstant)
		response := s.issue(t, organizer, viewedGroup, body)
		s.documentedFor(t, invitationPathItem, "post", "201", response)
		got := issued(t, response)
		if got.ExpiresAt != wantExpiry || !tokenPattern.MatchString(got.Token) || seen[got.Token] {
			t.Fatalf("%s: body = %s; want expiresAt %s and a new 43-character token", label, response.Body.String(), wantExpiry)
		}
		seen[got.Token] = true
	}

	rows := s.invitationRows(t, viewedGroup)
	if len(rows) != 3 {
		t.Fatalf("stored %d links, want 3", len(rows))
	}
	// All three were issued at the same instant, so the open link is the
	// last one processed.
	latest := s.openInvitation(t, viewedGroup)
	matched := false
	for token := range seen {
		matched = matched || bytes.Equal(latest.Digest, digestOf(token))
	}
	if !matched {
		t.Fatalf("the stored digest %x matches none of the issued tokens", latest.Digest)
	}
	if latest.CreatedBy != organizer || !latest.CreatedAt.Equal(issueInstant) || !latest.ExpiresAt.Equal(issueInstant.AddDate(0, 0, 7)) || latest.RevokedAt.Valid {
		t.Fatalf("stored link = %+v, want created by Linh at %v for 7 days, not revoked", latest, issueInstant)
	}
	for token := range seen {
		var rowsWithToken int
		if err := s.db.QueryRowContext(s.ctx, `SELECT count(*) FROM group_invitations AS i WHERE i::text LIKE '%' || $1 || '%'`, token).Scan(&rowsWithToken); err != nil || rowsWithToken != 0 {
			t.Fatalf("%d stored rows contain the raw token (err %v)", rowsWithToken, err)
		}
	}

	// An empty body asks for the default whatever the media type says.
	s.clock.Set(issueInstant)
	s.documentedFor(t, invitationPathItem, "post", "201", s.invite(t, http.MethodPost, organizer, viewedGroup, "text/plain", ""))
	s.documentedFor(t, invitationPathItem, "post", "201", s.invite(t, http.MethodPost, organizer, viewedGroup, "application/json; charset=utf-8", `{}`))
}

// TestIssueInvitationHonorsTheChosenExpiry covers T03.1-AC-02.
func TestIssueInvitationHonorsTheChosenExpiry(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)

	for body, want := range map[string]string{`{"expiresInDays":1}`: "2026-12-07T02:00:00Z", `{"expiresInDays":30}`: "2027-01-05T02:00:00Z"} {
		response := s.issue(t, organizer, viewedGroup, body)
		s.documentedFor(t, invitationPathItem, "post", "201", response)
		if got := issued(t, response).ExpiresAt; got != want {
			t.Fatalf("%s: expiresAt = %s, want %s", body, got, want)
		}
	}

	live := issued(t, s.issue(t, organizer, viewedGroup, `{"expiresInDays":7}`))
	before := s.invitationRows(t, viewedGroup)
	wantOpen := s.openInvitation(t, viewedGroup)
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		status      string
		pointer     string
	}{
		{"two days", "application/json", `{"expiresInDays":2}`, "422", "/expiresInDays"},
		{"zero", "application/json", `{"expiresInDays":0}`, "422", "/expiresInDays"},
		{"negative", "application/json", `{"expiresInDays":-7}`, "422", "/expiresInDays"},
		{"fraction", "application/json", `{"expiresInDays":1.5}`, "422", "/expiresInDays"},
		{"seven as a fraction", "application/json", `{"expiresInDays":7.0}`, "422", "/expiresInDays"},
		{"exponent", "application/json", `{"expiresInDays":7e0}`, "422", "/expiresInDays"},
		{"string", "application/json", `{"expiresInDays":"7"}`, "422", "/expiresInDays"},
		{"null", "application/json", `{"expiresInDays":null}`, "422", "/expiresInDays"},
		{"beyond 64 bits", "application/json", `{"expiresInDays":99999999999999999999}`, "422", "/expiresInDays"},
		{"unknown field", "application/json", `{"expiresInDays":7,"label":"x"}`, "422", "/label"},
		{"not an object", "application/json", `[7]`, "422", ""},
		{"malformed JSON", "application/json", `{"expiresInDays":`, "400", ""},
		{"wrong media type", "text/plain", `{"expiresInDays":7}`, "415", ""},
		{"no media type", "", `{"expiresInDays":7}`, "415", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := s.invite(t, http.MethodPost, organizer, viewedGroup, test.contentType, test.body)
			s.documentedFor(t, invitationPathItem, "post", test.status, response)
			if test.pointer != "" && !strings.Contains(response.Body.String(), `"pointer":"`+test.pointer+`"`) {
				t.Fatalf("body = %s, want an issue on %s", response.Body.String(), test.pointer)
			}
		})
	}
	after := s.invitationRows(t, viewedGroup)
	if open := s.openInvitation(t, viewedGroup); len(after) != len(before) || open == nil || !bytes.Equal(open.Digest, digestOf(live.Token)) || !bytes.Equal(open.Digest, wantOpen.Digest) {
		t.Fatalf("rejected requests changed the stored links: before %d, after %d", len(before), len(after))
	}
}

// TestIssueInvitationReplacesTheOpenLink covers T03.1-AC-03.
func TestIssueInvitationReplacesTheOpenLink(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)

	s.clock.Set(issueInstant)
	first := issued(t, s.issue(t, organizer, viewedGroup, ""))
	s.clock.Set(issueInstant.Add(time.Hour))
	second := issued(t, s.issue(t, organizer, viewedGroup, `{"expiresInDays":30}`))

	rows := s.invitationRows(t, viewedGroup)
	if len(rows) != 2 || !bytes.Equal(rows[0].Digest, digestOf(first.Token)) || !bytes.Equal(rows[1].Digest, digestOf(second.Token)) {
		t.Fatalf("rows = %+v, want the first link then the second", rows)
	}
	if !rows[0].RevokedAt.Valid || !rows[0].RevokedAt.Time.Equal(issueInstant.Add(time.Hour)) || rows[1].RevokedAt.Valid {
		t.Fatalf("first revoked_at = %v, second revoked_at = %v; want the first revoked at the second issue", rows[0].RevokedAt, rows[1].RevokedAt)
	}

	// A link that expired without being revoked still counts as the open link.
	s.clock.Set(issueInstant.AddDate(0, 0, 31))
	third := issued(t, s.issue(t, organizer, viewedGroup, ""))
	rows = s.invitationRows(t, viewedGroup)
	if len(rows) != 3 || !rows[1].RevokedAt.Valid || rows[2].RevokedAt.Valid || !bytes.Equal(rows[2].Digest, digestOf(third.Token)) || s.openInvitations(t, viewedGroup) != 1 {
		t.Fatalf("rows after replacing an expired link = %+v", rows)
	}
}

// TestIssueInvitationSerializesOnTheGroupRow covers T03.1-AC-04.
func TestIssueInvitationSerializesOnTheGroupRow(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)

	t.Run("two issues at the same time leave one open link", func(t *testing.T) {
		responses := make([]*httptest.ResponseRecorder, 2)
		var wg sync.WaitGroup
		for i := range responses {
			wg.Add(1)
			go func() {
				defer wg.Done()
				responses[i] = s.issue(t, organizer, viewedGroup, "")
			}()
		}
		wg.Wait()
		tokens := map[string]bool{}
		for _, response := range responses {
			s.documentedFor(t, invitationPathItem, "post", "201", response)
			tokens[issued(t, response).Token] = true
		}
		if len(tokens) != 2 || s.openInvitations(t, viewedGroup) != 1 {
			t.Fatalf("tokens = %v, open links = %d; want two tokens and one open link", tokens, s.openInvitations(t, viewedGroup))
		}
		matches := 0
		for _, row := range s.invitationRows(t, viewedGroup) {
			for token := range tokens {
				if !row.RevokedAt.Valid && bytes.Equal(row.Digest, digestOf(token)) {
					matches++
				}
			}
		}
		if matches != 1 {
			t.Fatalf("the open link matches %d issued tokens, want exactly one", matches)
		}
	})

	t.Run("an issue waits while another transaction holds the lock, then applies", func(t *testing.T) {
		before := len(s.invitationRows(t, viewedGroup))
		tx, err := s.db.BeginTx(s.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback() })
		if _, err := tx.ExecContext(s.ctx, `SELECT 1 FROM travel_groups WHERE id = $1 FOR UPDATE`, viewedGroup); err != nil {
			t.Fatal(err)
		}
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- s.issue(t, organizer, viewedGroup, "") }()
		s.waitForBlocked(t, 1)
		select {
		case response := <-done:
			t.Fatalf("the issue finished while the lock was held: %d %s", response.Code, response.Body.String())
		case <-time.After(200 * time.Millisecond):
		}
		if got := len(s.invitationRows(t, viewedGroup)); got != before {
			t.Fatalf("the issue stored a link while the lock was held (%d rows, was %d)", got, before)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		s.documentedFor(t, invitationPathItem, "post", "201", <-done)
		if got := len(s.invitationRows(t, viewedGroup)); got != before+1 || s.openInvitations(t, viewedGroup) != 1 {
			t.Fatalf("rows = %d (was %d), open = %d; want one more row and one open link", got, before, s.openInvitations(t, viewedGroup))
		}
	})
}

// TestIssueInvitationIsOrganizerOnlyAndHidesGroups covers T03.1-AC-05.
func TestIssueInvitationIsOrganizerOnlyAndHidesGroups(t *testing.T) {
	s := newGroupsServer(t)
	s.seedViewedGroup(t)
	s.clock.Set(issueInstant)
	live := issued(t, s.issue(t, organizer, viewedGroup, ""))
	before := s.invitationRows(t, viewedGroup)

	notOrganizer := s.issue(t, earlier, viewedGroup, "")
	s.documentedFor(t, invitationPathItem, "post", "403", notOrganizer)
	if !strings.Contains(notOrganizer.Body.String(), "organizer-required") {
		t.Fatalf("body = %s", notOrganizer.Body.String())
	}

	var first *httptest.ResponseRecorder
	for label, request := range map[string][2]string{
		"non-member": {outsider, viewedGroup}, "unknown group": {earlier, unknownGroup},
		"another group": {earlier, hiddenGroup}, "malformed identifier": {earlier, "not-a-uuid"},
	} {
		response := s.issue(t, request[0], request[1], "")
		s.documentedFor(t, invitationPathItem, "post", "404", response)
		if first == nil {
			first = response
		} else if response.Body.String() != first.Body.String() {
			t.Fatalf("%s: body differs from the other 404 responses\n%s\n%s", label, response.Body.String(), first.Body.String())
		}
	}

	signedOut := s.issue(t, "", viewedGroup, "")
	s.documentedFor(t, invitationPathItem, "post", "401", signedOut)
	for _, account := range []string{admin, suspended, business, pending, retired} {
		response := s.issue(t, account, viewedGroup, "")
		s.documentedFor(t, invitationPathItem, "post", "403", response)
		if !strings.Contains(response.Body.String(), "access-denied") {
			t.Fatalf("account %s: body = %s", account, response.Body.String())
		}
	}

	after := s.invitationRows(t, viewedGroup)
	if open := s.openInvitation(t, viewedGroup); len(after) != len(before) || open == nil || !bytes.Equal(open.Digest, digestOf(live.Token)) {
		t.Fatalf("a refused request changed the stored links: %+v", after)
	}
	if rows := s.invitationRows(t, hiddenGroup); len(rows) != 0 {
		t.Fatalf("a refused request stored a link for another group: %+v", rows)
	}

	second := issued(t, s.issue(t, organizer, viewedGroup, `{"expiresInDays":1}`))
	for _, token := range []string{live.Token, second.Token} {
		if logs := s.logs.String(); strings.Contains(logs, token) {
			t.Fatalf("the logs contain an issued token:\n%s", logs)
		}
	}
	if s.logs.String() == "" {
		t.Fatal("no log output was captured, so the check proves nothing")
	}
}
