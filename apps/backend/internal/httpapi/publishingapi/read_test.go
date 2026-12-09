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

// readerStub records each call and returns what the test sets.
type readerStub struct {
	post publishing.Post
	err  error

	calls []readCall
}

type readCall struct {
	postID string
	viewer *publishing.Actor
}

func (s *readerStub) Read(_ context.Context, postID string, viewer *publishing.Actor) (publishing.Post, error) {
	var copied *publishing.Actor
	if viewer != nil {
		actor := *viewer
		copied = &actor
	}
	s.calls = append(s.calls, readCall{postID, copied})
	return s.post, s.err
}

// readRig is a router over GET /posts/{postId} with a real token verifier.
type readRig struct {
	router *gin.Engine
	tokens accounts.AccessTokens
	stub   *readerStub
}

func newReadRig(authority accounts.Authority) *readRig {
	gin.SetMode(gin.TestMode)
	r := &readRig{tokens: accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32)), stub: &readerStub{}}
	r.router = httpapi.NewRouter("")
	RegisterRoutes(r.router, Services{
		Authorization: accounts.Authorization{Tokens: r.tokens, Store: authorityStub{authority}},
		Read:          r.stub,
	})
	return r
}

func (r *readRig) token(t *testing.T, issuedAt time.Time) string {
	t.Helper()
	raw, err := r.tokens.Issue(lanID, 1, issuedAt)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (r *readRig) get(id, authorization string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/posts/"+id, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, request)
	return response
}

func decodeBody(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", response.Body.String(), err)
	}
	return body
}

// readPost is a visible post with the counts of FEAT-012-T01.4-AC-01 and no
// viewer, as a signed-out reader receives it.
func readPost() publishing.Post {
	post := lanPost()
	post.Viewer = nil
	post.LikeCount, post.CommentCount = 3, 2
	return post
}

// TestGetPostRespondsWithThePost covers the wire of FEAT-012-T01.4-AC-01 and
// AC-02: a signed-out reader has no viewer, an active session has its own.
func TestGetPostRespondsWithThePost(t *testing.T) {
	var content any
	if err := json.Unmarshal([]byte(breakfast), &content); err != nil {
		t.Fatal(err)
	}
	edited := time.Date(2026, 12, 9, 4, 30, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		post          publishing.Post
		authorization func(*readRig, *testing.T) string
		viewer        any
	}{
		"signed out": {readPost(), func(*readRig, *testing.T) string { return "" }, nil},
		"active session": {
			func() publishing.Post {
				p := readPost()
				p.Viewer = &publishing.Viewer{LikedByMe: true}
				return p
			}(),
			func(r *readRig, t *testing.T) string { return "Bearer " + r.token(t, time.Now()) },
			map[string]any{"likedByMe": true, "canEdit": false, "canWithdraw": false},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(account("member", "active"))
			r.stub.post = test.post
			r.stub.post.Revision, r.stub.post.EditedAt = 2, &edited
			response := r.get(postID, test.authorization(r, t))

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			want := map[string]any{
				"postId": postID, "kind": "moment", "revision": float64(2),
				"author":      map[string]any{"displayName": "Lan", "avatarUrl": nil},
				"content":     content,
				"publishedAt": "2026-12-09T02:00:00Z", "editedAt": "2026-12-09T04:30:00Z",
				"likeCount": float64(3), "commentCount": float64(2),
				"viewer": test.viewer,
			}
			if got := decodeBody(t, response); !reflect.DeepEqual(got, want) {
				t.Fatalf("body = %v\nwant   %v", got, want)
			}
		})
	}
}

// TestGetPostPassesTheViewerFromTheSession proves the operation receives the
// viewer from the session: any active role, never a pending or suspended one.
func TestGetPostPassesTheViewerFromTheSession(t *testing.T) {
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
			r := newReadRig(test.state)
			r.stub.post = readPost()
			response := r.get(postID, "Bearer "+r.token(t, time.Now()))
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
			}
			want := []readCall{{postID, test.want}}
			if !reflect.DeepEqual(r.stub.calls, want) {
				t.Fatalf("calls = %+v, want %+v", r.stub.calls, want)
			}
		})
	}
}

// TestGetPostNeverRejectsABadToken covers AC-02: a token that is not valid is a
// signed-out read, never a 401 or 403.
func TestGetPostNeverRejectsABadToken(t *testing.T) {
	r := newReadRig(account("member", "active"))
	r.stub.post = readPost()
	for name, authorization := range map[string]string{
		"no header":     "",
		"garbage":       "Bearer not-a-token",
		"wrong scheme":  "Basic " + r.token(t, time.Now()),
		"expired token": "Bearer " + r.token(t, time.Now().Add(-time.Hour)),
	} {
		response := r.get(postID, authorization)
		if response.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", name, response.Code)
		}
		if got := response.Header().Get("WWW-Authenticate"); got != "" {
			t.Errorf("%s: WWW-Authenticate = %q, want none", name, got)
		}
		if got := decodeBody(t, response)["viewer"]; got != nil {
			t.Errorf("%s: viewer = %v, want null", name, got)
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

// TestGetPostPassesTheIdentifierUnchanged leaves the identifier's shape to the
// operation, so a malformed one gets the same answer as an unknown one.
func TestGetPostPassesTheIdentifierUnchanged(t *testing.T) {
	r := newReadRig(account("member", "active"))
	r.stub.err = publishing.ErrPostNotFound
	for _, id := range []string{"not-a-uuid", postID} {
		if response := r.get(id, ""); response.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want 404", id, response.Code)
		}
	}
	want := []readCall{{"not-a-uuid", nil}, {postID, nil}}
	if !reflect.DeepEqual(r.stub.calls, want) {
		t.Fatalf("calls = %+v, want %+v", r.stub.calls, want)
	}
}

// TestGetPostMapsOperationErrors covers the 404 of AC-03 and the 500.
func TestGetPostMapsOperationErrors(t *testing.T) {
	for name, test := range map[string]struct {
		err     error
		status  int
		problem string
	}{
		"unknown, hidden or malformed": {publishing.ErrPostNotFound, 404, "post-not-found"},
		"unexpected failure":           {errors.New("pq: password authentication failed"), 500, "internal-error"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReadRig(account("member", "active"))
			r.stub.err = test.err
			response := r.get(postID, "")
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:"+test.problem {
				t.Fatalf("type = %q, want %s", got, test.problem)
			}
			if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
				t.Errorf("Content-Type = %q, want application/problem+json", got)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if strings.Contains(response.Body.String(), "password") {
				t.Fatalf("the response leaks the failure: %s", response.Body.String())
			}
		})
	}
}

// A hidden post answers the same to its author and to everyone else.
func TestGetPostAnswersAnAuthorAndAStrangerAlike(t *testing.T) {
	var bodies []string
	for _, authorization := range []func(*readRig, *testing.T) string{
		func(*readRig, *testing.T) string { return "" },
		func(r *readRig, t *testing.T) string { return "Bearer " + r.token(t, time.Now()) },
	} {
		r := newReadRig(account("member", "active"))
		r.stub.err = publishing.ErrPostNotFound
		response := r.get(postID, authorization(r, t))
		if response.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", response.Code)
		}
		bodies = append(bodies, response.Body.String())
	}
	if bodies[0] != bodies[1] {
		t.Fatalf("author and stranger differ:\n%s\n%s", bodies[0], bodies[1])
	}
}

// An unexpected failure is logged once for operators, with the error and
// without display names, content, tokens or the post's author.
func TestGetPostLogsAnInternalFailureOnce(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(previous)

	r := newReadRig(account("member", "active"))
	r.stub.post = readPost()
	r.stub.err = errors.New("find visible post: read failed (SQLSTATE 53300)")
	authorization := "Bearer " + r.token(t, time.Now())
	if response := r.get(postID, authorization); response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	got := logs.String()
	if strings.Count(got, "get post failed") != 1 || !strings.Contains(got, "SQLSTATE 53300") {
		t.Fatalf("logs = %q, want one \"get post failed\" record carrying the error", got)
	}
	for _, secret := range []string{"Bánh mì", "Lan", strings.TrimPrefix(authorization, "Bearer ")} {
		if strings.Contains(got, secret) {
			t.Fatalf("logs hold %q: %s", secret, got)
		}
	}
}

// A lookup failure while reading the session is an internal error: the reader
// is not signed out, so the operation is never called.
func TestGetPostFailsWhenTheSessionLookupFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	stub := &readerStub{post: readPost()}
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: failingAuthority{}},
		Read:          stub,
	})
	raw, err := tokens.Issue(lanID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/posts/"+postID, nil)
	request.Header.Set("Authorization", "Bearer "+raw)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || len(stub.calls) != 0 {
		t.Fatalf("status = %d, calls = %d; want 500 without calling the operation", response.Code, len(stub.calls))
	}
}

type failingAuthority struct{}

func (failingAuthority) FindCurrentAuthority(context.Context, string) (accounts.Authority, error) {
	return accounts.Authority{}, errors.New("connection refused")
}
