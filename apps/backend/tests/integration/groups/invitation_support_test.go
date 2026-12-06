//go:build integration

package groupintegration

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

const invitationPathItem = "paths/groups/invitation.yaml"

// issueInstant is the controlled clock reading the invitation examples use.
var issueInstant = time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// testClock is a controlled clock safe for concurrent requests.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestClock() *testClock { return &testClock{now: issueInstant} }

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
}

// logCapture collects what the slog default handler and the Gin access-log
// writer produce while a test runs.
type logCapture struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logCapture) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logCapture) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// captureLogs routes both log writers into one buffer until the test ends. It
// must run before the router is built, because Gin binds its access-log writer
// when the logger middleware is created.
func captureLogs(t *testing.T) *logCapture {
	t.Helper()
	logs := &logCapture{}
	previousWriter, previousLogger := gin.DefaultWriter, slog.Default()
	gin.DefaultWriter = logs
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() {
		gin.DefaultWriter = previousWriter
		slog.SetDefault(previousLogger)
	})
	return logs
}

// invite sends a request to /groups/{group}/invitation as the account, or
// signed out when it is empty. An empty contentType sends no Content-Type.
func (s *groupsServer) invite(t *testing.T, method, account, group, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, "/groups/"+group+"/invitation", strings.NewReader(body))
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

// issue is POST with a JSON body, or with none when body is empty.
func (s *groupsServer) issue(t *testing.T, account, group, body string) *httptest.ResponseRecorder {
	t.Helper()
	contentType := ""
	if body != "" {
		contentType = "application/json"
	}
	return s.invite(t, http.MethodPost, account, group, contentType, body)
}

type issuedBody struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
}

func issued(t *testing.T, response *httptest.ResponseRecorder) issuedBody {
	t.Helper()
	var body issuedBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

// invitationRow is one stored link, without any token.
type invitationRow struct {
	CreatedBy string
	Digest    []byte
	CreatedAt time.Time
	ExpiresAt time.Time
	RevokedAt sql.NullTime
}

func (s *groupsServer) invitationRows(t *testing.T, group string) []invitationRow {
	t.Helper()
	rows, err := s.db.QueryContext(s.ctx, `SELECT created_by::text, token_digest, created_at, expires_at, revoked_at
		FROM group_invitations WHERE group_id = $1 ORDER BY created_at, id`, group)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []invitationRow
	for rows.Next() {
		var row invitationRow
		if err := rows.Scan(&row.CreatedBy, &row.Digest, &row.CreatedAt, &row.ExpiresAt, &row.RevokedAt); err != nil {
			t.Fatal(err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (s *groupsServer) openInvitations(t *testing.T, group string) int {
	t.Helper()
	open := 0
	for _, row := range s.invitationRows(t, group) {
		if !row.RevokedAt.Valid {
			open++
		}
	}
	return open
}

// openInvitation is the group's only link with no revoked_at, or nil.
func (s *groupsServer) openInvitation(t *testing.T, group string) *invitationRow {
	t.Helper()
	var open *invitationRow
	for _, row := range s.invitationRows(t, group) {
		if !row.RevokedAt.Valid {
			if open != nil {
				t.Fatalf("group %s has more than one open link", group)
			}
			open = &row
		}
	}
	return open
}

func digestOf(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
