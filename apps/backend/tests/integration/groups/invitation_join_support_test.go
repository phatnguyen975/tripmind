//go:build integration

package groupintegration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	previewPathItem = "paths/groups/invitation-preview.yaml"
	acceptPathItem  = "paths/groups/invitation-acceptance.yaml"
)

// Synthetic accounts and group for the preview and join suites.
const (
	joinLinh  = "00000000-0000-0000-0000-0000000000d1"
	joinMinh  = "00000000-0000-0000-0000-0000000000d2"
	joinAn    = "00000000-0000-0000-0000-0000000000d3"
	joinBao   = "00000000-0000-0000-0000-0000000000d4"
	joinChi   = "00000000-0000-0000-0000-0000000000d5"
	joinGroup = "10000000-0000-4000-8000-0000000000d1"
)

// seedInvitationGroup creates Linh's group "Saigon Weekend" with the members
// Linh (organizer), An and Bao, plus Minh and Chi, who are not members.
func (s *groupsServer) seedInvitationGroup(t *testing.T) {
	t.Helper()
	s.addAccount(t, joinLinh, "Linh", "active")
	s.addAccount(t, joinMinh, "Minh", "active")
	s.addAccount(t, joinAn, "An", "active")
	s.addAccount(t, joinBao, "Bao", "active")
	s.addAccount(t, joinChi, "Chi", "active")
	mustExecTx(t, s.ctx, s.db,
		`INSERT INTO travel_groups (id, name, organizer_account_id, budget_vnd, created_at)
			VALUES ('`+joinGroup+`', 'Saigon Weekend', '`+joinLinh+`', 4000000, '2026-12-01 10:00:00+00')`,
		`INSERT INTO group_memberships (group_id, account_id, joined_at, personal_cap_vnd) VALUES
			('`+joinGroup+`', '`+joinLinh+`', '2026-12-01 10:00:00+00', NULL),
			('`+joinGroup+`', '`+joinAn+`', '2026-12-01 11:00:00+00', 900000),
			('`+joinGroup+`', '`+joinBao+`', '2026-12-01 12:00:00+00', NULL)`,
	)
}

// issueLink issues Linh's link at the controlled clock's current instant.
func (s *groupsServer) issueLink(t *testing.T, days int) string {
	t.Helper()
	body := ""
	if days != 0 {
		body = fmt.Sprintf(`{"expiresInDays":%d}`, days)
	}
	response := s.issue(t, joinLinh, joinGroup, body)
	if response.Code != http.StatusCreated {
		t.Fatalf("issue: status = %d, body %s", response.Code, response.Body.String())
	}
	return issued(t, response).Token
}

// postInvitationAction sends a body to POST /group-invitations/{action} as the
// account, or signed out when it is empty. An empty contentType sends none.
func (s *groupsServer) postInvitationAction(t *testing.T, action, account, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/group-invitations/"+action, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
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

func tokenJSON(token string) string { return `{"token":"` + token + `"}` }

// preview sends a well-formed JSON preview of the token.
func (s *groupsServer) preview(t *testing.T, account, token string) *httptest.ResponseRecorder {
	t.Helper()
	return s.postInvitationAction(t, "preview", account, "application/json", tokenJSON(token))
}

// membershipSnapshot is the group's membership rows, in a stable order, as
// text, so two snapshots can be compared for any change.
func (s *groupsServer) membershipSnapshot(t *testing.T, group string) string {
	t.Helper()
	rows, err := s.db.QueryContext(s.ctx, `SELECT account_id::text, joined_at::text, COALESCE(personal_cap_vnd::text, 'none')
		FROM group_memberships WHERE group_id = $1 ORDER BY account_id`, group)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var lines []string
	for rows.Next() {
		var account, joined, capVnd string
		if err := rows.Scan(&account, &joined, &capVnd); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, account+"|"+joined+"|"+capVnd)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func (s *groupsServer) isMember(t *testing.T, group, account string) bool {
	t.Helper()
	var n int
	if err := s.db.QueryRowContext(s.ctx, `SELECT count(*) FROM group_memberships WHERE group_id = $1 AND account_id = $2`, group, account).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func (s *groupsServer) memberCountOf(t *testing.T, group string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRowContext(s.ctx, `SELECT count(*) FROM group_memberships WHERE group_id = $1`, group).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// noDetails fails the test when a response body names the group or its people.
func noDetails(t *testing.T, label, body string) {
	t.Helper()
	for _, leak := range []string{"Saigon", joinGroup, "Linh", "An\"", "Bao", "memberCount", "groupName"} {
		if strings.Contains(body, leak) {
			t.Fatalf("%s: body reveals %q: %s", label, leak, body)
		}
	}
}

// accept sends a well-formed JSON join with the token.
func (s *groupsServer) accept(t *testing.T, account, token string) *httptest.ResponseRecorder {
	t.Helper()
	return s.postInvitationAction(t, "acceptance", account, "application/json", tokenJSON(token))
}

// wantJoined checks a 201 or 200 join response against the contract and the
// Location header, and returns the group as the joiner sees it.
func (s *groupsServer) wantJoined(t *testing.T, status string, response *httptest.ResponseRecorder) groupBody {
	t.Helper()
	s.documentedFor(t, acceptPathItem, "post", status, response)
	if got := response.Header().Get("Location"); got != "/groups/"+joinGroup {
		t.Fatalf("Location = %q, want /groups/%s", got, joinGroup)
	}
	var body groupBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

// Synthetic fillers that bring a group to a given size.
const fillerPrefix = "00000000-0000-0000-0000-00000000f0"

// fillGroup adds active accounts to the group, each with a membership, until it
// has total members. Every filler is a member account with no cap.
func (s *groupsServer) fillGroup(t *testing.T, group string, total int) []string {
	t.Helper()
	var added []string
	for i := s.memberCountOf(t, group); i < total; i++ {
		id := fmt.Sprintf("%s%02d", fillerPrefix, i)
		s.addAccount(t, id, fmt.Sprintf("Filler%02d", i), "active")
		mustExec(t, s.ctx, s.db, `INSERT INTO group_memberships (group_id, account_id, joined_at) VALUES ($1, $2, '2026-12-02 09:00:00+00')`, group, id)
		added = append(added, id)
	}
	return added
}

// raceAccept sends one join per account at the same moment, released together
// from a barrier, and returns the responses in the order of the accounts.
func (s *groupsServer) raceAccept(t *testing.T, token string, accounts ...string) []*httptest.ResponseRecorder {
	t.Helper()
	responses := make([]*httptest.ResponseRecorder, len(accounts))
	ready, start := make(chan struct{}, len(accounts)), make(chan struct{})
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ready <- struct{}{}
			<-start
			responses[i] = s.accept(t, account, token)
		}()
	}
	for range accounts {
		<-ready
	}
	close(start)
	wg.Wait()
	return responses
}

// attemptRow is one stored attempt window.
type attemptRow struct {
	Account string
	Action  string
	Started time.Time
	Count   int
}

func (s *groupsServer) attemptRows(t *testing.T) []attemptRow {
	t.Helper()
	rows, err := s.db.QueryContext(s.ctx, `SELECT account_id::text, action, window_started_at, attempt_count
		FROM group_invitation_attempt_windows ORDER BY account_id, action, window_started_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []attemptRow
	for rows.Next() {
		var row attemptRow
		if err := rows.Scan(&row.Account, &row.Action, &row.Started, &row.Count); err != nil {
			t.Fatal(err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// wantRateLimited checks a 429 against the contract, its Retry-After and that
// it reveals nothing about the group.
func (s *groupsServer) wantRateLimited(t *testing.T, pathItem, retryAfter string, response *httptest.ResponseRecorder) {
	t.Helper()
	s.documentedFor(t, pathItem, "post", "429", response)
	if got := response.Header().Get("Retry-After"); got != retryAfter {
		t.Fatalf("Retry-After = %q, want %q", got, retryAfter)
	}
	if !strings.Contains(response.Body.String(), "rate-limited") || response.Header().Get("Location") != "" {
		t.Fatalf("body = %s, headers = %v; want a rate-limited problem", response.Body.String(), response.Header())
	}
	noDetails(t, "rate limit", response.Body.String())
}
