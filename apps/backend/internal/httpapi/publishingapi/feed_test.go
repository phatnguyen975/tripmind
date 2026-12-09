package publishingapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

// feedStub records each call and returns what the test sets.
type feedStub struct {
	page publishing.FeedPage
	err  error

	calls []feedCall
}

type feedCall struct {
	viewer *publishing.Actor
	query  publishing.FeedQuery
}

func (s *feedStub) List(_ context.Context, viewer *publishing.Actor, query publishing.FeedQuery) (publishing.FeedPage, error) {
	var copied *publishing.Actor
	if viewer != nil {
		actor := *viewer
		copied = &actor
	}
	s.calls = append(s.calls, feedCall{copied, query})
	return s.page, s.err
}

// feedRig is a router over GET /posts with a real token verifier.
type feedRig struct {
	router *gin.Engine
	tokens accounts.AccessTokens
	stub   *feedStub
}

func newFeedRig(authority accounts.Authority) *feedRig {
	gin.SetMode(gin.TestMode)
	r := &feedRig{tokens: accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32)), stub: &feedStub{}}
	r.router = httpapi.NewRouter("")
	RegisterRoutes(r.router, Services{
		Authorization: accounts.Authorization{Tokens: r.tokens, Store: authorityStub{authority}},
		Feed:          r.stub,
	})
	return r
}

func (r *feedRig) token(t *testing.T, issuedAt time.Time) string {
	t.Helper()
	raw, err := r.tokens.Issue(lanID, 1, issuedAt)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// get reads the feed with the raw query string and Authorization value.
func (r *feedRig) get(rawQuery, authorization string) *httptest.ResponseRecorder {
	target := "/posts"
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	request := httptest.NewRequest(http.MethodGet, target, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, request)
	return response
}

// TestListPostsRespondsWithAPage covers the wire of FEAT-012-T01.5-AC-01: the
// posts as FEAT-012-T01.4 projects them, and a cursor that is null on the last
// page.
func TestListPostsRespondsWithAPage(t *testing.T) {
	var content any
	if err := json.Unmarshal([]byte(breakfast), &content); err != nil {
		t.Fatal(err)
	}
	wantPost := map[string]any{
		"postId": postID, "kind": "moment", "revision": float64(1),
		"author":      map[string]any{"displayName": "Lan", "avatarUrl": nil},
		"content":     content,
		"publishedAt": "2026-12-09T02:00:00Z", "editedAt": nil,
		"likeCount": float64(3), "commentCount": float64(2), "viewer": nil,
	}
	for name, test := range map[string]struct {
		cursor string
		want   any
	}{
		"another page follows": {"next-page-cursor", "next-page-cursor"},
		"the last page":        {"", nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := newFeedRig(account("member", "active"))
			r.stub.page = publishing.FeedPage{Items: []publishing.Post{readPost()}, NextCursor: test.cursor}
			response := r.get("", "")

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			want := map[string]any{"items": []any{wantPost}, "nextCursor": test.want}
			if got := decodeBody(t, response); !reflect.DeepEqual(got, want) {
				t.Fatalf("body = %v\nwant   %v", got, want)
			}
		})
	}
}

// An empty feed is a page with an empty list, never null.
func TestListPostsOfAnEmptyFeedHasAnEmptyList(t *testing.T) {
	r := newFeedRig(account("member", "active"))
	r.stub.page = publishing.FeedPage{}
	response := r.get("", "")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if got := strings.TrimSpace(response.Body.String()); got != `{"items":[],"nextCursor":null}` {
		t.Fatalf("body = %s, want {\"items\":[],\"nextCursor\":null}", got)
	}
}

// TestListPostsPassesTheDocumentedQuery proves the operation receives the page
// size, with its default, and the cursor unchanged.
func TestListPostsPassesTheDocumentedQuery(t *testing.T) {
	for name, test := range map[string]struct {
		rawQuery string
		want     publishing.FeedQuery
	}{
		"no parameters":              {"", publishing.FeedQuery{Limit: 20}},
		"a limit":                    {"limit=10", publishing.FeedQuery{Limit: 10}},
		"the largest limit":          {"limit=50", publishing.FeedQuery{Limit: 50}},
		"a cursor":                   {"cursor=abc_DEF-123", publishing.FeedQuery{Limit: 20, Cursor: "abc_DEF-123"}},
		"a cursor and another size":  {"limit=5&cursor=abc_DEF-123", publishing.FeedQuery{Limit: 5, Cursor: "abc_DEF-123"}},
		"a cursor of 512 characters": {"cursor=" + strings.Repeat("c", 512), publishing.FeedQuery{Limit: 20, Cursor: strings.Repeat("c", 512)}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newFeedRig(account("member", "active"))
			if response := r.get(test.rawQuery, ""); response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
			}
			want := []feedCall{{nil, test.want}}
			if !reflect.DeepEqual(r.stub.calls, want) {
				t.Fatalf("calls = %+v, want %+v", r.stub.calls, want)
			}
		})
	}
}

// TestListPostsRejectsAQueryItCannotRead covers FEAT-012-T01.5-AC-03 for the
// shape of the query: the operation is never asked.
func TestListPostsRejectsAQueryItCannotRead(t *testing.T) {
	for name, rawQuery := range map[string]string{
		"non-numeric limit":       "limit=ten",
		"decimal limit":           "limit=1.5",
		"negative limit":          "limit=-1",
		"signed limit":            "limit=%2B5",
		"exponent limit":          "limit=1e1",
		"empty limit":             "limit=",
		"limit with a space":      "limit=%205",
		"limit too large to read": "limit=99999999999999999999",
		"repeated limit":          "limit=1&limit=2",
		"repeated cursor":         "cursor=a&cursor=b",
		"empty cursor":            "cursor=",
		"cursor over 512":         "cursor=" + strings.Repeat("c", 513),
		"unknown parameter":       "authorId=" + lanID,
		"parameter in other case": "Limit=5",
		"unknown beside valid":    "limit=5&sort=asc",
		"bad escape":              "limit=%zz",
		"semicolon separator":     "limit=5;cursor=x",
	} {
		t.Run(name, func(t *testing.T) {
			r := newFeedRig(account("member", "active"))
			response := r.get(rawQuery, "")
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", response.Code, response.Body.String())
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:invalid-post-list-query" {
				t.Fatalf("type = %q, want invalid-post-list-query", got)
			}
			if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
				t.Errorf("Content-Type = %q, want application/problem+json", got)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if len(r.stub.calls) != 0 {
				t.Fatal("the operation was asked for a query that could not be read")
			}
		})
	}
}

// TestListPostsMapsTheOperationsRejections covers the range of limit and the
// cursor, which the operation decides.
func TestListPostsMapsTheOperationsRejections(t *testing.T) {
	r := newFeedRig(account("member", "active"))
	r.stub.err = publishing.ErrInvalidFeedQuery
	for _, rawQuery := range []string{"limit=0", "limit=51", "cursor=forged"} {
		response := r.get(rawQuery, "")
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400", rawQuery, response.Code)
		}
		if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:invalid-post-list-query" {
			t.Fatalf("%s: type = %q", rawQuery, got)
		}
	}
	if len(r.stub.calls) != 3 {
		t.Fatalf("calls = %d, want the operation to decide all three", len(r.stub.calls))
	}
}

// TestListPostsPassesTheViewerFromTheSession proves the operation receives the
// viewer from the session: any active role, never a pending or suspended one.
func TestListPostsPassesTheViewerFromTheSession(t *testing.T) {
	for name, test := range map[string]struct {
		state accounts.Authority
		want  *publishing.Actor
	}{
		"active member":   {account("member", "active"), &publishing.Actor{AccountID: lanID, Role: "member", Status: "active"}},
		"active business": {account("business", "active"), &publishing.Actor{AccountID: lanID, Role: "business", Status: "active"}},
		"active admin":    {account("admin", "active"), &publishing.Actor{AccountID: lanID, Role: "admin", Status: "active"}},
		"pending":         {account("member", "pending_activation"), nil},
		"suspended":       {account("member", "suspended"), nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := newFeedRig(test.state)
			response := r.get("", "Bearer "+r.token(t, time.Now()))
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
			}
			want := []feedCall{{test.want, publishing.FeedQuery{Limit: 20}}}
			if !reflect.DeepEqual(r.stub.calls, want) {
				t.Fatalf("calls = %+v, want %+v", r.stub.calls, want)
			}
		})
	}
}

// TestListPostsNeverRejectsABadToken: a token that is not valid is a signed-out
// read, never a 401 or 403.
func TestListPostsNeverRejectsABadToken(t *testing.T) {
	r := newFeedRig(account("member", "active"))
	for name, authorization := range map[string]string{
		"no header":     "",
		"garbage":       "Bearer not-a-token",
		"wrong scheme":  "Basic " + r.token(t, time.Now()),
		"expired token": "Bearer " + r.token(t, time.Now().Add(-time.Hour)),
	} {
		response := r.get("", authorization)
		if response.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", name, response.Code)
		}
		if got := response.Header().Get("WWW-Authenticate"); got != "" {
			t.Errorf("%s: WWW-Authenticate = %q, want none", name, got)
		}
	}
	for i, call := range r.stub.calls {
		if call.viewer != nil {
			t.Errorf("call %d carried viewer %+v, want none", i, call.viewer)
		}
	}
	if len(r.stub.calls) != 4 {
		t.Fatalf("calls = %d, want 4", len(r.stub.calls))
	}
}

// An unexpected failure is a generic 500, logged once for operators with the
// error and without display names, content, tokens or the cursor.
func TestListPostsLogsAnInternalFailureOnce(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(previous)

	r := newFeedRig(account("member", "active"))
	r.stub.page = publishing.FeedPage{Items: []publishing.Post{readPost()}}
	r.stub.err = errors.New("list visible posts: read failed (SQLSTATE 53300)")
	authorization := "Bearer " + r.token(t, time.Now())
	response := r.get("cursor=secret-cursor-value", authorization)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:internal-error" {
		t.Fatalf("type = %q, want internal-error", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	got := logs.String()
	if strings.Count(got, "list posts failed") != 1 || !strings.Contains(got, "SQLSTATE 53300") {
		t.Fatalf("logs = %q, want one \"list posts failed\" record carrying the error", got)
	}
	for _, secret := range []string{"Bánh mì", "Lan", "secret-cursor-value", strings.TrimPrefix(authorization, "Bearer ")} {
		if strings.Contains(got, secret) {
			t.Fatalf("logs hold %q: %s", secret, got)
		}
	}
}
