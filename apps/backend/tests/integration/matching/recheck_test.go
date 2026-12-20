//go:build integration

package matchingintegration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// syncBuffer collects log output written by concurrent requests.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// liveMatching is the production handler over PostgreSQL 18 with a fake model
// provider that scores every label 50.
type liveMatching struct {
	ctx     context.Context
	db      *sql.DB
	handler http.Handler
	token   string
	logs    *syncBuffer

	mu     sync.Mutex
	calls  int
	during func(call int)
}

func (l *liveMatching) provider(w http.ResponseWriter, r *http.Request) {
	var sent struct {
		Messages []struct{ Content string }
	}
	var data struct {
		Candidates []struct{ Label string }
	}
	if json.NewDecoder(r.Body).Decode(&sent) != nil || len(sent.Messages) != 2 ||
		json.Unmarshal([]byte(sent.Messages[1].Content), &data) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	l.mu.Lock()
	l.calls++
	call, during := l.calls, l.during
	l.mu.Unlock()
	if during != nil {
		during(call)
	}
	scores := map[string]int{}
	for _, c := range data.Candidates {
		scores[c.Label] = 50
	}
	content, _ := json.Marshal(scores)
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
		"finish_reason": "stop", "message": map[string]any{"content": string(content)},
	}}})
}

func (l *liveMatching) script(during func(call int)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls, l.during = 0, during
}

func (l *liveMatching) providerCalls() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls
}

// The requester Linh, then candidates newest first.
var (
	linh = candidateID(1)
	minh = candidateID(2)
	an   = candidateID(3)
	bo   = candidateID(4)
)

func newLiveMatching(t *testing.T, maxInFlight string) *liveMatching {
	t.Helper()
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for minutes, id := range []string{bo, an, minh, linh} {
		at := base.Add(time.Duration(minutes) * time.Minute)
		seedCandidate(t, ctx, db, id, "active", []string{"museums"}, &at)
	}
	mustExec(t, ctx, db, `UPDATE accounts SET display_name = 'SENTINEL-name-' || right(id::text, 2),
		email = 'sentinel' || right(id::text, 2) || '@example.test', interest_tags = ARRAY['SENTINEL-tag']`)
	if err := tryInsertReport(ctx, db, "00000000-0000-0000-0000-000000000f01", linh, bo, "SENTINEL-reason", "key-0000000000000001"); err != nil {
		t.Fatal(err)
	}

	l := &liveMatching{ctx: ctx, db: db, logs: &syncBuffer{}}
	model := httptest.NewServer(http.HandlerFunc(l.provider))
	t.Cleanup(model.Close)
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(l.logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	key := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(value, 32))) }
	values := map[string]string{
		"DATABASE_URL":                 dsn,
		"WEB_ORIGIN":                   "https://tripmind.example.test",
		"ACCESS_TOKEN_SIGNING_KEY":     key("a"),
		"REGISTRATION_REF_SIGNING_KEY": key("b"),
		"ACTIVATION_CODE_DIGEST_KEY":   key("c"),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <no-reply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1025",
		"MATCHING_MODEL_ENDPOINT":      model.URL + "/v1beta/openai/chat/completions",
		"MATCHING_MODEL_ID":            "fake-matching-model",
		"MATCHING_MODEL_API_KEY":       "fake-matching-key",
		"MATCHING_MODEL_MAX_IN_FLIGHT": maxInFlight,
	}
	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string { return values[name] }, values["WEB_ORIGIN"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeHandler)
	l.handler = handler
	l.token, err = accounts.NewAccessTokens([]byte(strings.Repeat("a", 32))).Issue(linh, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

type listed struct {
	status     int
	cache      string
	body       string
	Type       string
	Items      []struct{ MemberID string }
	NextCursor *string
}

func (l *liveMatching) list(query string) listed {
	req := httptest.NewRequest(http.MethodGet, "/matching/candidates"+query, nil)
	req.Header.Set("Authorization", "Bearer "+l.token)
	rec := httptest.NewRecorder()
	l.handler.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Body)
	out := listed{status: rec.Code, cache: rec.Header().Get("Cache-Control"), body: string(body)}
	_ = json.Unmarshal(body, &out)
	return out
}

func (l listed) ids() []string {
	ids := []string{}
	for _, item := range l.Items {
		ids = append(ids, item.MemberID)
	}
	return ids
}

// TestMatchingRecheckPostgres covers FEAT-015-T02.3-AC-1, AC-2 and AC-5: the
// database changes while the provider holds the request.
func TestMatchingRecheckPostgres(t *testing.T) {
	l := newLiveMatching(t, "4")
	// The hook runs on the provider's goroutine, so it must not call t.Fatal.
	change := func(statement string, args ...any) {
		l.script(func(int) {
			if _, err := l.db.ExecContext(l.ctx, statement, args...); err != nil {
				t.Error(err)
			}
		})
	}
	restore := func(t *testing.T) {
		t.Helper()
		l.script(nil)
		mustExec(t, l.ctx, l.db, `UPDATE accounts SET status = 'active', interest_tags = ARRAY['SENTINEL-tag'],
			matching_opted_in_at = COALESCE(matching_opted_in_at,
				timestamptz '2026-12-01 00:00:00+00' + make_interval(mins => CASE id::text WHEN $1 THEN 2 ELSE 3 END))`, minh)
		mustExec(t, l.ctx, l.db, `DELETE FROM member_blocks`)
	}

	baseline := l.list("?limit=2")
	if baseline.status != http.StatusOK || !slices.Equal(baseline.ids(), []string{minh, an}) || baseline.NextCursor == nil {
		t.Fatalf("baseline = %d %s", baseline.status, baseline.body)
	}

	for name, statement := range map[string]struct {
		sql  string
		args []any
	}{
		"Minh opts out":        {`UPDATE accounts SET matching_opted_in_at = NULL WHERE id = $1`, []any{minh}},
		"Minh is suspended":    {`UPDATE accounts SET status = 'suspended' WHERE id = $1`, []any{minh}},
		"Minh clears all tags": {`UPDATE accounts SET interest_tags = '{}' WHERE id = $1`, []any{minh}},
		"Minh blocks Linh":     {`INSERT INTO member_blocks (blocker_id, blocked_id, blocked_at) VALUES ($1, $2, now())`, []any{minh, linh}},
		"Linh blocks Minh":     {`INSERT INTO member_blocks (blocker_id, blocked_id, blocked_at) VALUES ($1, $2, now())`, []any{linh, minh}},
	} {
		t.Run(name, func(t *testing.T) {
			defer restore(t)
			change(statement.sql, statement.args...)
			page := l.list("?limit=2")
			if page.status != http.StatusOK || !slices.Equal(page.ids(), []string{an}) {
				t.Fatalf("page = %d %v; want only An, with no replacement", page.status, page.ids())
			}
			if page.NextCursor == nil || *page.NextCursor != *baseline.NextCursor {
				t.Fatalf("cursor = %v; want the cursor of the selected page", page.NextCursor)
			}
		})
	}

	t.Run("an all-omitted page is empty and still continues", func(t *testing.T) {
		defer restore(t)
		change(`UPDATE accounts SET matching_opted_in_at = NULL WHERE id = $1`, minh)
		page := l.list("?limit=1")
		if page.status != http.StatusOK || !strings.HasPrefix(page.body, `{"items":[],"nextCursor":"`) {
			t.Fatalf("page = %d %s", page.status, page.body)
		}
		l.script(nil)
		if next := l.list("?limit=1&cursor=" + *page.NextCursor); !slices.Equal(next.ids(), []string{an}) {
			t.Fatalf("next page = %v; want An", next.ids())
		}
	})

	for name, tt := range map[string]struct {
		statement string
		status    int
		kind      string
	}{
		"Linh opts out":     {`UPDATE accounts SET matching_opted_in_at = NULL WHERE id = $1`, http.StatusConflict, "matching-consent-required"},
		"Linh is suspended": {`UPDATE accounts SET status = 'suspended' WHERE id = $1`, http.StatusForbidden, "access-denied"},
	} {
		t.Run(name, func(t *testing.T) {
			defer restore(t)
			change(tt.statement, linh)
			page := l.list("?limit=2")
			if page.status != tt.status || page.Type != "urn:tripmind:problem:"+tt.kind || page.cache != "no-store" ||
				strings.Contains(page.body, "matchScore") || strings.Contains(page.body, "SENTINEL") {
				t.Fatalf("response = %d %q %s", page.status, page.cache, page.body)
			}
		})
	}

	t.Run("logs hold no member content", func(t *testing.T) {
		logs := l.logs.String()
		if !strings.Contains(logs, `"msg":"matching candidates request finished"`) {
			t.Fatalf("no request record: %s", logs)
		}
		if strings.Contains(strings.ToLower(logs), "sentinel") {
			t.Fatalf("logs contain member content: %s", logs)
		}
	})
}

// TestMatchingInFlightLimitPostgres covers FEAT-015-T02.3-AC-4 through the
// production composition root and the configured model adapter.
func TestMatchingInFlightLimitPostgres(t *testing.T) {
	l := newLiveMatching(t, "1")
	entered, release := make(chan struct{}), make(chan struct{})
	l.script(func(call int) {
		if call != 1 {
			return
		}
		close(entered)
		select {
		case <-release:
		case <-time.After(5 * time.Second):
		}
	})
	first := make(chan listed, 1)
	go func() { first <- l.list("") }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first request never reached the provider")
	}

	second := l.list("")
	if second.status != http.StatusServiceUnavailable || second.Type != "urn:tripmind:problem:matching-unavailable" ||
		second.cache != "no-store" || strings.Contains(second.body, "SENTINEL") {
		t.Errorf("second request = %d %q %s; want 503 without candidates", second.status, second.cache, second.body)
	}
	if calls := l.providerCalls(); calls != 1 {
		t.Errorf("provider calls = %d; want 1", calls)
	}
	close(release)
	if got := <-first; got.status != http.StatusOK || len(got.Items) != 3 {
		t.Errorf("first request = %d %s", got.status, got.body)
	}
	if third := l.list(""); third.status != http.StatusOK || len(third.Items) != 3 {
		t.Errorf("after the slot freed = %d %s", third.status, third.body)
	}
}
