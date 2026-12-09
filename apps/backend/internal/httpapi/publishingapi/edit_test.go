package publishingapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

const lanDoc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Bánh mì at dawn in District 1, near Bến Thành"}]}]}`

// put is a PUT /moments/{id} request. The body is sent as given.
func (r *rig) put(t *testing.T, id string, req request) *httptest.ResponseRecorder {
	t.Helper()
	httpRequest := httptest.NewRequest(http.MethodPut, "/moments/"+id, strings.NewReader(req.body))
	if req.contentType != "" {
		httpRequest.Header.Set("Content-Type", req.contentType)
	}
	if req.authorization != "" {
		httpRequest.Header.Set("Authorization", req.authorization)
	}
	response := httptest.NewRecorder()
	r.router.ServeHTTP(response, httpRequest)
	return response
}

// validEdit is a request an active member's token can edit with.
func (r *rig) validEdit(t *testing.T) request {
	return request{
		authorization: "Bearer " + r.token(t, time.Now()), contentType: "application/json",
		body: `{"revision":1,"content":` + lanDoc + `}`,
	}
}

func editedPost() publishing.Post {
	post := lanPost()
	post.Revision = 2
	post.Content = []byte(lanDoc)
	edited := time.Date(2026, 12, 9, 4, 0, 0, 0, time.UTC)
	post.EditedAt = &edited
	post.LikeCount, post.CommentCount = 3, 2
	return post
}

// TestEditMomentRespondsWithTheEditedPost covers the success wire of
// FEAT-012-T01.6-AC-01.
func TestEditMomentRespondsWithTheEditedPost(t *testing.T) {
	r := newRig(account("member", "active"))
	r.editor.post = editedPost()
	response := r.put(t, postID, r.validEdit(t))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	var content any
	if err := json.Unmarshal([]byte(lanDoc), &content); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"postId": postID, "kind": "moment", "revision": float64(2),
		"author":      map[string]any{"displayName": "Lan", "avatarUrl": nil},
		"content":     content,
		"publishedAt": "2026-12-09T02:00:00Z", "editedAt": "2026-12-09T04:00:00Z", "likeCount": float64(3), "commentCount": float64(2),
		"viewer": map[string]any{"likedByMe": false, "canEdit": true, "canWithdraw": true},
	}
	if got := decodeBody(t, response); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v\nwant   %v", got, want)
	}
}

// TestEditMomentPassesTheSessionAccountTargetRevisionAndContent proves the
// operation receives the actor from the session and the target from the path,
// never from the body.
func TestEditMomentPassesTheSessionAccountTargetRevisionAndContent(t *testing.T) {
	r := newRig(account("member", "active"))
	r.editor.post = editedPost()
	req := r.validEdit(t)
	req.body = `{ "revision" : 7 , "content" : ` + lanDoc + ` }`
	if response := r.put(t, postID, req); response.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", response.Code, response.Body.String())
	}
	want := []editCall{{
		actor:   publishing.Actor{AccountID: lanID, Role: "member", Status: "active"},
		request: publishing.EditRequest{PostID: postID, Revision: 7, Document: []byte(lanDoc)},
	}}
	if !reflect.DeepEqual(r.editor.calls, want) {
		t.Fatalf("calls = %+v, want %+v", r.editor.calls, want)
	}
}

// TestEditMomentAccessIsCheckedBeforeAnythingElse covers AC-03's 401 and 403.
func TestEditMomentAccessIsCheckedBeforeAnythingElse(t *testing.T) {
	// Each request also has an unreadable body and a malformed identifier, so
	// any later check reached first would give another status.
	broken := request{contentType: "text/plain", body: `{`}

	t.Run("401 for a request without a valid token", func(t *testing.T) {
		r := newRig(account("member", "active"))
		for name, authorization := range map[string]string{
			"signed out":    "",
			"garbage":       "Bearer not-a-token",
			"wrong scheme":  "Basic " + r.token(t, time.Now()),
			"expired token": "Bearer " + r.token(t, time.Now().Add(-time.Hour)),
		} {
			req := broken
			req.authorization = authorization
			response := r.put(t, "not-a-uuid", req)
			if response.Code != http.StatusUnauthorized {
				t.Errorf("%s: status = %d, want 401", name, response.Code)
				continue
			}
			if got := response.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("%s: WWW-Authenticate = %q, want Bearer", name, got)
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:invalid-access-token" {
				t.Errorf("%s: type = %q", name, got)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s: Cache-Control = %q", name, got)
			}
		}
		if len(r.editor.calls) != 0 {
			t.Fatal("an unauthenticated request reached the operation")
		}
	})

	t.Run("403 for an account that is not an active member", func(t *testing.T) {
		for name, authority := range map[string]accountState{
			"pending":   {"member", "pending_activation"},
			"suspended": {"member", "suspended"},
			"business":  {"business", "active"},
			"admin":     {"admin", "active"},
		} {
			r := newRig(account(authority.role, authority.status))
			req := broken
			req.authorization = "Bearer " + r.token(t, time.Now())
			response := r.put(t, "not-a-uuid", req)
			if response.Code != http.StatusForbidden {
				t.Errorf("%s: status = %d, want 403", name, response.Code)
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:access-denied" {
				t.Errorf("%s: type = %q", name, got)
			}
			if len(r.editor.calls) != 0 {
				t.Errorf("%s: the operation was called", name)
			}
		}
	})
}

// TestEditMomentRejectsUnreadableRequestsBeforeTheTarget covers the request
// errors of the contract order, which come before the moment is looked up.
func TestEditMomentRejectsUnreadableRequestsBeforeTheTarget(t *testing.T) {
	for name, test := range map[string]struct {
		change  func(*request)
		status  int
		problem string
	}{
		"non-JSON media type":   {func(r *request) { r.contentType = "text/plain" }, 415, "unsupported-media-type"},
		"no media type":         {func(r *request) { r.contentType = "" }, 415, "unsupported-media-type"},
		"body that is not JSON": {func(r *request) { r.body = `{"revision":` }, 400, "invalid-json"},
		"two JSON values":       {func(r *request) { r.body = `{} {}` }, 400, "invalid-json"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			req := r.validEdit(t)
			test.change(&req)
			// A malformed identifier is not answered before the request is read.
			response := r.put(t, "not-a-uuid", req)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:"+test.problem {
				t.Fatalf("type = %q, want %s", got, test.problem)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q", got)
			}
			if len(r.editor.calls) != 0 {
				t.Fatal("an unreadable request reached the operation")
			}
		})
	}
}

// TestEditMomentRejectsInvalidBodies covers AC-03's unknown field and AC-04's
// missing revision.
func TestEditMomentRejectsInvalidBodies(t *testing.T) {
	type issue struct{ pointer, code string }
	for name, test := range map[string]struct {
		body         string
		want         []issue
		wantRevision int64
	}{
		"unknown property naming an author": {`{"authorId":"` + lanID + `","revision":1,"content":` + lanDoc + `}`, []issue{{"/authorId", "invalid"}}, 1},
		"missing revision":                  {`{"content":` + lanDoc + `}`, []issue{{"/revision", "required"}}, 0},
		"null revision":                     {`{"revision":null,"content":` + lanDoc + `}`, []issue{{"/revision", "required"}}, 0},
		"revision as a string":              {`{"revision":"1","content":` + lanDoc + `}`, []issue{{"/revision", "invalid"}}, 0},
		"revision zero":                     {`{"revision":0,"content":` + lanDoc + `}`, []issue{{"/revision", "invalid"}}, 0},
		"negative revision":                 {`{"revision":-1,"content":` + lanDoc + `}`, []issue{{"/revision", "invalid"}}, 0},
		"fractional revision":               {`{"revision":1.5,"content":` + lanDoc + `}`, []issue{{"/revision", "invalid"}}, 0},
		"exponent revision":                 {`{"revision":1e0,"content":` + lanDoc + `}`, []issue{{"/revision", "invalid"}}, 0},
		"revision beyond 64 bits":           {`{"revision":9223372036854775808,"content":` + lanDoc + `}`, []issue{{"/revision", "invalid"}}, 0},
		"missing content":                   {`{"revision":1}`, []issue{{"/content", "required"}}, 1},
		"null content":                      {`{"revision":1,"content":null}`, []issue{{"/content", "required"}}, 1},
		"empty object":                      {`{}`, []issue{{"/revision", "required"}, {"/content", "required"}}, 0},
		"body that is an array":             {`[]`, []issue{{"", "invalid"}}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			r.editor.err = publishing.ErrInvalidRequest // the moment checks passed
			req := r.validEdit(t)
			req.body = test.body
			response := r.put(t, postID, req)
			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", response.Code, response.Body.String())
			}
			p := decodeProblem(t, response)
			if p.Type != "urn:tripmind:problem:invalid-input" {
				t.Fatalf("type = %q", p.Type)
			}
			var got []issue
			for _, e := range p.Errors {
				got = append(got, issue{e.Pointer, e.Code})
				if e.Message == "" {
					t.Errorf("error %+v has no message", e)
				}
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("errors = %v, want %v", got, test.want)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q", got)
			}
			if len(r.editor.calls) != 1 || !r.editor.calls[0].request.BodyRejected || r.editor.calls[0].request.Revision != test.wantRevision {
				t.Fatalf("calls = %+v, want one rejected call naming revision %d", r.editor.calls, test.wantRevision)
			}
		})
	}
}

// TestEditMomentMapsContentErrors covers the content-rule errors of AC-04.
func TestEditMomentMapsContentErrors(t *testing.T) {
	r := newRig(account("member", "active"))
	r.editor.err = &publishing.InvalidContentError{Fields: []publishing.FieldError{
		{Pointer: "/content", Code: publishing.CodeTooLong},
		{Pointer: "/content/content/0/content/0/marks/0/attrs/href", Code: publishing.CodeInvalid},
	}}
	response := r.put(t, postID, r.validEdit(t))
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", response.Code)
	}
	p := decodeProblem(t, response)
	if len(p.Errors) != 2 || p.Errors[0].Pointer != "/content" || p.Errors[0].Code != "tooLong" ||
		p.Errors[1].Pointer != "/content/content/0/content/0/marks/0/attrs/href" || p.Errors[1].Code != "invalid" {
		t.Fatalf("errors = %+v", p.Errors)
	}
}

// TestEditMomentMapsOperationErrors covers the 403, 404 and 500 cases.
func TestEditMomentMapsOperationErrors(t *testing.T) {
	for name, test := range map[string]struct {
		err     error
		status  int
		problem string
	}{
		"not the author":                  {publishing.ErrNotAuthor, 403, "not-author"},
		"unknown, hidden or withdrawn":    {publishing.ErrPostNotFound, 404, "post-not-found"},
		"suspended while the request ran": {publishing.ErrAccessDenied, 403, "access-denied"},
		"unexpected failure":              {errors.New("pq: password authentication failed"), 500, "internal-error"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			r.editor.err = test.err
			response := r.put(t, postID, r.validEdit(t))
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:"+test.problem {
				t.Fatalf("type = %q, want %s", got, test.problem)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q", got)
			}
			if strings.Contains(response.Body.String(), "password") {
				t.Fatalf("the response leaks the failure: %s", response.Body.String())
			}
		})
	}
}

// TestEditMomentRespondsToAStaleRevisionWithTheCurrentPost covers AC-02's wire.
func TestEditMomentRespondsToAStaleRevisionWithTheCurrentPost(t *testing.T) {
	r := newRig(account("member", "active"))
	r.editor.err = &publishing.StaleRevisionError{Current: editedPost()}
	response := r.put(t, postID, r.validEdit(t))
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
		t.Errorf("Content-Type = %q", got)
	}
	body := decodeBody(t, response)
	if body["type"] != "urn:tripmind:problem:post-revision-stale" || body["status"] != float64(409) ||
		body["title"] == "" || body["detail"] == "" {
		t.Fatalf("problem = %v", body)
	}
	current, _ := body["currentPost"].(map[string]any)
	if current["postId"] != postID || current["revision"] != float64(2) || current["editedAt"] != "2026-12-09T04:00:00Z" {
		t.Fatalf("currentPost = %v, want the moment at revision 2", current)
	}
	var content any
	if err := json.Unmarshal([]byte(lanDoc), &content); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(current["content"], content) {
		t.Fatalf("currentPost content = %v", current["content"])
	}
}

// TestEditMomentChecksTheMomentBeforeARejectedBody covers the contract order:
// the moment, author and revision checks come before every 422.
func TestEditMomentChecksTheMomentBeforeARejectedBody(t *testing.T) {
	for name, test := range map[string]struct {
		err     error
		status  int
		problem string
	}{
		"stale revision": {&publishing.StaleRevisionError{Current: editedPost()}, 409, "post-revision-stale"},
		"not the author": {publishing.ErrNotAuthor, 403, "not-author"},
		"not found":      {publishing.ErrPostNotFound, 404, "post-not-found"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			r.editor.err = test.err
			req := r.validEdit(t)
			req.body = `{"authorId":"` + lanID + `","content":` + lanDoc + `}`
			response := r.put(t, postID, req)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:"+test.problem {
				t.Fatalf("type = %q, want %s", got, test.problem)
			}
		})
	}
}

// TestEditMomentPassesTheIdentifierUnchanged: the operation, not the route,
// decides that a malformed identifier names no moment.
func TestEditMomentPassesTheIdentifierUnchanged(t *testing.T) {
	r := newRig(account("member", "active"))
	r.editor.err = publishing.ErrPostNotFound
	response := r.put(t, "not-a-uuid", r.validEdit(t))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.Code)
	}
	if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:post-not-found" {
		t.Fatalf("type = %q", got)
	}
	if len(r.editor.calls) != 1 || r.editor.calls[0].request.PostID != "not-a-uuid" {
		t.Fatalf("calls = %+v, want the identifier passed unchanged", r.editor.calls)
	}
}

// A rejected body that the operation accepts would store something the
// transport layer found malformed, so it is an internal fault, not a success.
func TestEditMomentNeverAcceptsARejectedBody(t *testing.T) {
	r := newRig(account("member", "active"))
	r.editor.post = editedPost()
	req := r.validEdit(t)
	req.body = `{}`
	if response := r.put(t, postID, req); response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
}

// An unexpected failure is logged once for operators, with the error and
// without the request's content, display names or tokens.
func TestEditMomentLogsAnInternalFailureOnce(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(previous)

	r := newRig(account("member", "active"))
	r.editor.err = errors.New("edit moment: update failed (SQLSTATE 53300)")
	req := r.validEdit(t)
	if response := r.put(t, postID, req); response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	got := logs.String()
	if strings.Count(got, "edit moment failed") != 1 || !strings.Contains(got, "SQLSTATE 53300") {
		t.Fatalf("logs = %q, want one \"edit moment failed\" record carrying the error", got)
	}
	for _, secret := range []string{"Bánh mì", strings.TrimPrefix(req.authorization, "Bearer ")} {
		if strings.Contains(got, secret) {
			t.Fatalf("logs hold %q: %s", secret, got)
		}
	}
}
