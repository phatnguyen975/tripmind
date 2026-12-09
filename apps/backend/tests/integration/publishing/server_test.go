//go:build integration

package publishingintegration

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/publishingapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// Synthetic accounts of the HTTP suites, besides Lan, Minh, Saigon Bites and An.
const (
	pendingID   = "00000000-0000-0000-0000-0000000000a5"
	suspendedID = "00000000-0000-0000-0000-0000000000a6"
)

const (
	momentsContract = "paths/publishing/moments.yaml"
	minhAvatar      = "https://media.example.test/avatars/minh.png"
)

// publishClock is a controlled clock.
type publishClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *publishClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *publishClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
}

// logCapture collects the slog default handler and the Gin access log.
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

// captureLogs must run before the router is built, because Gin binds its
// access-log writer when the logger middleware is created.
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

// server puts the publishing routes, backed by the real adapter, in front of a
// migrated PostgreSQL 18 database.
type server struct {
	t         *testing.T
	db        *sql.DB
	pool      *pgxpool.Pool
	tokens    accounts.AccessTokens
	clock     *publishClock
	contracts *contractschema.Contracts
	logs      *logCapture
	handler   http.Handler
}

func newServer(t *testing.T) *server {
	t.Helper()
	logs := captureLogs(t)
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x6b}, 32))
	clock := &publishClock{now: time.Date(2026, 12, 9, 9, 0, 0, 0, time.FixedZone("ICT", 7*3600))}
	router := httpapi.NewRouter("")
	publishingapi.RegisterRoutes(router, publishingapi.Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: postgres.AccountSessions{Pool: pool}},
		Publish:       publishing.MomentPublisher{Store: postgres.Publishing{Pool: pool}, Now: clock.Now},
		Edit:          publishing.MomentEditor{Store: postgres.Publishing{Pool: pool}, Now: clock.Now},
		Withdraw:      publishing.MomentWithdrawer{Store: postgres.Publishing{Pool: pool}},
		Read:          publishing.PostReader{Store: postgres.Publishing{Pool: pool}},
		Feed:          publishing.FeedReader{Store: postgres.Publishing{Pool: pool}},
		Like:          publishing.PostLiker{Store: postgres.Publishing{Pool: pool}},
		AddComment:    publishing.CommentAdder{Store: postgres.Publishing{Pool: pool}, Now: clock.Now},
		ListComments:  publishing.CommentLister{Store: postgres.Publishing{Pool: pool}},
		DeleteComment: publishing.CommentDeleter{Store: postgres.Publishing{Pool: pool}, Now: clock.Now},
	})
	s := &server{t: t, db: db, pool: pool, tokens: tokens, clock: clock, contracts: contractschema.New(t), logs: logs, handler: router}
	seedAccounts(t, ctx, db)
	mustExec(t, ctx, db, `UPDATE accounts SET avatar_url = $1 WHERE id = $2`, minhAvatar, minhID)
	mustExec(t, ctx, db, `INSERT INTO accounts (id, email, display_name, role, status, registration_started_at)
		VALUES ($1, 'pending@example.test', 'Pending Pat', 'member', 'pending_activation', now())`, pendingID)
	seedAccount(t, ctx, db, suspendedID, "suspended@example.test", "Suspended Sam", "member", "suspended")
	return s
}

func (s *server) exec(query string, args ...any) {
	s.t.Helper()
	mustExec(s.t, s.t.Context(), s.db, query, args...)
}

func (s *server) count(query string, args ...any) int {
	s.t.Helper()
	var n int
	if err := s.db.QueryRowContext(s.t.Context(), query, args...).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

// bearer is a valid access token of the account, or "" for signed out.
func (s *server) bearer(account string) string {
	s.t.Helper()
	if account == "" {
		return ""
	}
	raw, err := s.tokens.Issue(account, 1, time.Now())
	if err != nil {
		s.t.Fatal(err)
	}
	return "Bearer " + raw
}

// call is one HTTP request. Empty fields are not sent, except that a body with
// no content type is sent as application/json.
type call struct {
	authorization string
	contentType   string
	key           string
	body          string
}

func (s *server) publish(c call) *httptest.ResponseRecorder {
	s.t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/moments", strings.NewReader(c.body))
	if c.contentType != "" {
		request.Header.Set("Content-Type", c.contentType)
	}
	if c.authorization != "" {
		request.Header.Set("Authorization", c.authorization)
	}
	if c.key != "" {
		request.Header.Set("Idempotency-Key", c.key)
	}
	response := httptest.NewRecorder()
	s.handler.ServeHTTP(response, request)
	return response
}

// publishAs publishes content as the account under the key.
func (s *server) publishAs(account, key, document string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.publish(call{authorization: s.bearer(account), contentType: "application/json", key: key, body: `{"content":` + document + `}`})
}

// documented checks a response of POST /moments against the pinned contract.
func (s *server) documented(response *httptest.ResponseRecorder, status string) {
	s.t.Helper()
	s.documentedAt(response, momentsContract, "post", status)
}

// documentedAt checks a response against the pinned contract: the documented
// status, media type and Cache-Control header, and the documented schema of the
// operation at the path item file and lower-case method.
func (s *server) documentedAt(response *httptest.ResponseRecorder, pathItem, method, status string) {
	s.t.Helper()
	want := s.contracts.ResponseOf(s.t, pathItem, method, status)
	if strconv.Itoa(response.Code) != status {
		s.t.Fatalf("status = %d, want %s: %s", response.Code, status, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != want.CacheControl {
		s.t.Fatalf("Cache-Control = %q, want the documented %q", got, want.CacheControl)
	}
	if want.MediaType != "" {
		if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, want.MediaType) {
			s.t.Fatalf("media type = %q, want %q", got, want.MediaType)
		}
	}
	if err := s.contracts.Validate(s.t, want, response.Body.Bytes()); err != nil {
		s.t.Fatalf("response does not match the contract: %v\n%s", err, response.Body.String())
	}
}

// postOf decodes a post response.
func postOf(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", response.Body.String(), err)
	}
	return body
}

func problemType(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	body := postOf(t, response)
	kind, _ := body["type"].(string)
	return strings.TrimPrefix(kind, "urn:tripmind:problem:")
}
