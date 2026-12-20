//go:build integration

package matchingintegration

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// recordingScorer scores every label with the current value.
type recordingScorer struct {
	score    int
	requests []matching.ScoringRequest
}

func (s *recordingScorer) Score(_ context.Context, request matching.ScoringRequest) (map[string]int, error) {
	s.requests = append(s.requests, request)
	scores := map[string]int{}
	for _, c := range request.Candidates {
		scores[c.Label] = s.score
	}
	return scores, nil
}

// queryRecorder keeps the last candidate list statement the adapter sent.
type queryRecorder struct {
	sql  string
	args []any
}

func (r *queryRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "ListEligibleCandidates") {
		r.sql, r.args = data.SQL, data.Args
	}
	return ctx
}

func (*queryRecorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func candidateID(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-0000000000%02d", n) }

// seedCandidate inserts one account. optedIn is nil for an opted-out member.
func seedCandidate(t *testing.T, ctx context.Context, db *sql.DB, id, status string, tags []string, optedIn *time.Time) {
	t.Helper()
	activated, password := any(time.Now()), any("hash")
	if status == "pending_activation" {
		activated, password = nil, nil
	}
	mustExec(t, ctx, db, `INSERT INTO accounts (
		id, email, display_name, role, status, password_hash, activated_at, interest_tags, matching_opted_in_at
	) VALUES ($1, $2, $3, 'member', $4, $5, $6, $7, $8)`,
		id, "m"+id[34:]+"@example.test", "Member "+id[34:], status, password, activated, tags, optedIn)
}

func memberIDs(page matching.CandidatePage) []string {
	ids := []string{}
	for _, item := range page.Items {
		ids = append(ids, item.MemberID)
	}
	return ids
}

// TestMatchingCandidatesPostgres covers FEAT-015-T02.1-AC-1, AC-2, AC-3 and
// AC-6 (NFR-001): eligibility, retained consent, keyset continuation, index use
// and unstored scores.
func TestMatchingCandidatesPostgres(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.UpTo(ctx, companionMatchingVersion); err != nil {
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	recorder := &queryRecorder{}
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	requester := candidateID(1)
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	at := func(minutes int) *time.Time {
		v := base.Add(time.Duration(minutes) * time.Minute)
		return &v
	}
	tags := []string{"museums"}
	seedCandidate(t, ctx, db, requester, "active", tags, at(100))
	// Twelve eligible candidates. 10..13 share one opt-in time, so the 10/2
	// page boundary falls inside a tie that only the identifier breaks.
	eligible := []string{}
	for n := 10; n <= 21; n++ {
		minutes := n
		if n <= 13 {
			minutes = 10
		}
		seedCandidate(t, ctx, db, candidateID(n), "active", tags, at(minutes))
		eligible = append(eligible, candidateID(n))
	}
	slices.Reverse(eligible)
	// Excluded, each newer than every eligible candidate.
	seedCandidate(t, ctx, db, candidateID(30), "active", []string{}, at(200))
	seedCandidate(t, ctx, db, candidateID(31), "pending_activation", tags, at(200))
	seedCandidate(t, ctx, db, candidateID(32), "suspended", tags, at(200))
	seedCandidate(t, ctx, db, candidateID(33), "active", tags, nil)
	seedCandidate(t, ctx, db, candidateID(34), "active", tags, at(200))
	seedCandidate(t, ctx, db, candidateID(35), "active", tags, at(200))
	mustExec(t, ctx, db, `INSERT INTO member_blocks (blocker_id, blocked_id, blocked_at)
		VALUES ($1, $2, now()), ($3, $1, now())`, requester, candidateID(34), candidateID(35))

	scorer := &recordingScorer{score: 72}
	service := matching.CandidateService{Store: postgres.Matching{Pool: pool}, Scorer: scorer}
	actor := matching.Actor{AccountID: requester, Role: "member", Status: "active"}
	list := func(t *testing.T, query matching.ListCandidatesQuery) matching.CandidatePage {
		t.Helper()
		page, err := service.List(ctx, actor, query)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}

	t.Run("pages hold only eligible candidates, newest first, without gaps", func(t *testing.T) {
		first := list(t, matching.ListCandidatesQuery{})
		if got := memberIDs(first); !slices.Equal(got, eligible[:10]) {
			t.Fatalf("first page = %v\nwant %v", got, eligible[:10])
		}
		if first.NextCursor == nil {
			t.Fatal("first page has no cursor")
		}
		second := list(t, matching.ListCandidatesQuery{Cursor: first.NextCursor})
		if got := memberIDs(second); !slices.Equal(got, eligible[10:]) || second.NextCursor != nil {
			t.Fatalf("second page = %v, cursor %v\nwant %v and no cursor", got, second.NextCursor, eligible[10:])
		}
		sent := 0
		for _, request := range scorer.requests {
			sent += len(request.Candidates)
		}
		if sent != len(eligible) {
			t.Fatalf("scorer received %d candidates; want only the %d eligible", sent, len(eligible))
		}
		item := first.Items[0]
		if item.Email != "m21@example.test" || item.DisplayName != "Member 21" || item.AvatarURL != nil ||
			!slices.Equal(item.InterestTags, tags) {
			t.Fatalf("first item = %+v", item)
		}
	})

	t.Run("the candidate query can use the eligible index", func(t *testing.T) {
		if recorder.sql == "" {
			t.Fatal("no candidate query was sent")
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
			t.Fatal(err)
		}
		rows, err := tx.Query(ctx, "EXPLAIN "+recorder.sql, recorder.args...)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if plan := strings.Join(lines, "\n"); !strings.Contains(plan, "accounts_matching_eligible_idx") {
			t.Fatalf("plan does not use accounts_matching_eligible_idx:\n%s", plan)
		}
	})

	t.Run("cleared tags and suspension hide a member without removing consent", func(t *testing.T) {
		newest := eligible[0]
		limit := 1
		for _, change := range []struct{ name, apply, revert string }{
			{"tags cleared", `interest_tags = '{}'`, `interest_tags = ARRAY['museums']`},
			{"suspended", `status = 'suspended'`, `status = 'active'`},
		} {
			mustExec(t, ctx, db, `UPDATE accounts SET `+change.apply+` WHERE id = $1`, newest)
			if got := memberIDs(list(t, matching.ListCandidatesQuery{Limit: &limit})); !slices.Equal(got, eligible[1:2]) {
				t.Fatalf("%s: page = %v; want %v", change.name, got, eligible[1:2])
			}
			var consented bool
			if err := db.QueryRowContext(ctx, `SELECT matching_opted_in_at IS NOT NULL FROM accounts WHERE id = $1`, newest).Scan(&consented); err != nil {
				t.Fatal(err)
			}
			if !consented {
				t.Fatalf("%s: consent was removed", change.name)
			}
			mustExec(t, ctx, db, `UPDATE accounts SET `+change.revert+` WHERE id = $1`, newest)
			if got := memberIDs(list(t, matching.ListCandidatesQuery{Limit: &limit})); !slices.Equal(got, eligible[:1]) {
				t.Fatalf("%s reverted: page = %v; want %v", change.name, got, eligible[:1])
			}
		}
	})

	t.Run("requester preconditions come from storage", func(t *testing.T) {
		optedOut := matching.Actor{AccountID: candidateID(33), Role: "member", Status: "active"}
		if _, err := service.List(ctx, optedOut, matching.ListCandidatesQuery{}); !errors.Is(err, matching.ErrConsentRequired) {
			t.Fatalf("opted-out requester: %v; want ErrConsentRequired", err)
		}
		noTags := matching.Actor{AccountID: candidateID(30), Role: "member", Status: "active"}
		if _, err := service.List(ctx, noTags, matching.ListCandidatesQuery{}); !errors.Is(err, matching.ErrInterestsRequired) {
			t.Fatalf("requester without tags: %v; want ErrInterestsRequired", err)
		}
	})

	t.Run("scores are computed per request and leave no row behind", func(t *testing.T) {
		writes := func() (n int64) {
			t.Helper()
			// xmin changes on any rewrite of an account row.
			if err := db.QueryRowContext(ctx, `SELECT sum(xmin::text::bigint) FROM accounts`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		before := writes()
		limit := 1
		for _, want := range []int{72, 65} {
			scorer.score = want
			page := list(t, matching.ListCandidatesQuery{Limit: &limit})
			if len(page.Items) != 1 || page.Items[0].MatchScore != want {
				t.Fatalf("items = %+v; want score %d", page.Items, want)
			}
		}
		if after := writes(); after != before {
			t.Fatal("listing candidates rewrote account rows")
		}
	})
}

// TestMatchingCandidatesWithoutModelSettings covers FEAT-015-T02.1-AC-7 through
// the production composition root: the server starts without MATCHING_MODEL_*,
// the other matching routes work and candidate listing is unavailable.
func TestMatchingCandidatesWithoutModelSettings(t *testing.T) {
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedAccounts(t, ctx, db)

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
	}
	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string { return values[name] }, values["WEB_ORIGIN"])
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	token, err := accounts.NewAccessTokens([]byte(strings.Repeat("a", 32))).Issue(linhID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) (*httptest.ResponseRecorder, string) {
		var reader io.Reader
		if body != "" {
			reader = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "candidates-ac7-key-01")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec, rec.Body.String()
	}

	// Linh has no Eligible Candidate yet, so no score is needed.
	if rec, body := call(http.MethodGet, "/matching/candidates", ""); rec.Code != http.StatusOK || body != `{"items":[],"nextCursor":null}` {
		t.Fatalf("empty page = %d %s", rec.Code, body)
	}
	mustExec(t, ctx, db, `UPDATE accounts SET matching_opted_in_at = now() WHERE id = $1`, minhID)
	rec, body := call(http.MethodGet, "/matching/candidates", "")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(body, "urn:tripmind:problem:matching-unavailable") ||
		rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(body, "minh@example.test") {
		t.Fatalf("candidates = %d %q %s; want 503 matching-unavailable without candidate data", rec.Code, rec.Header().Get("Cache-Control"), body)
	}
	for _, step := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/matching/consent", "", http.StatusOK},
		{http.MethodPut, "/matching/blocks/" + minhID, "", http.StatusCreated},
		{http.MethodGet, "/matching/blocks", "", http.StatusOK},
		{http.MethodPost, "/matching/reports", `{"reportedMemberId":"` + minhID + `","reason":"Spam"}`, http.StatusCreated},
	} {
		if rec, body := call(step.method, step.path, step.body); rec.Code != step.want {
			t.Fatalf("%s %s = %d, want %d: %s", step.method, step.path, rec.Code, step.want, body)
		}
	}
}
