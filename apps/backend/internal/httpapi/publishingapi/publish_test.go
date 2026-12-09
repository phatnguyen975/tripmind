package publishingapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/publishing"
)

func lanPost() publishing.Post {
	published := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	return publishing.Post{
		ID: postID, Kind: publishing.KindMoment, Revision: 1,
		Author:      publishing.Author{DisplayName: "Lan"},
		Content:     []byte(breakfast),
		PublishedAt: published,
		Viewer:      &publishing.Viewer{CanEdit: true, CanWithdraw: true},
	}
}

// TestPublishMomentRespondsWithThePost covers the success wire of
// FEAT-012-T01.3-AC-01 and AC-04's replay.
func TestPublishMomentRespondsWithThePost(t *testing.T) {
	for name, test := range map[string]struct {
		replayed bool
		status   int
		location string
	}{
		"created":  {false, http.StatusCreated, "/posts/" + postID},
		"replayed": {true, http.StatusOK, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			r.stub.outcome = publishing.PublishOutcome{Post: lanPost(), Replayed: test.replayed}
			response := r.post(t, r.valid(t))

			if response.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if got := response.Header().Get("Location"); got != test.location {
				t.Errorf("Location = %q, want %q", got, test.location)
			}
			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			var content any
			if err := json.Unmarshal([]byte(breakfast), &content); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{
				"postId": postID, "kind": "moment", "revision": float64(1),
				"author":      map[string]any{"displayName": "Lan", "avatarUrl": nil},
				"content":     content,
				"publishedAt": "2026-12-09T02:00:00Z", "editedAt": nil, "likeCount": float64(0), "commentCount": float64(0),
				"viewer": map[string]any{"likedByMe": false, "canEdit": true, "canWithdraw": true},
			}
			if !reflect.DeepEqual(body, want) {
				t.Fatalf("body = %v\nwant   %v", body, want)
			}
		})
	}
}

// TestPublishMomentPassesTheSessionAccountKeyAndContent proves the operation
// receives the actor from the session, never from the body.
func TestPublishMomentPassesTheSessionAccountKeyAndContent(t *testing.T) {
	r := newRig(account("member", "active"))
	r.stub.outcome = publishing.PublishOutcome{Post: lanPost()}
	req := r.valid(t)
	req.body = `{ "content" : ` + breakfast + ` }`
	if response := r.post(t, req); response.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", response.Code, response.Body.String())
	}
	want := []publishCall{{
		actor:    publishing.Actor{AccountID: lanID, Role: "member", Status: "active"},
		key:      validKey,
		document: breakfast,
	}}
	if !reflect.DeepEqual(r.stub.calls, want) {
		t.Fatalf("calls = %+v, want %+v", r.stub.calls, want)
	}
}

// TestPublishMomentAccessIsCheckedBeforeBodyAndKey covers AC-03.
func TestPublishMomentAccessIsCheckedBeforeBodyAndKey(t *testing.T) {
	// Each request also has an unreadable body and no key, so any later check
	// reached first would give another status.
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
			response := r.post(t, req)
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
		if len(r.stub.calls) != 0 {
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
			response := r.post(t, req)
			if response.Code != http.StatusForbidden {
				t.Errorf("%s: status = %d, want 403", name, response.Code)
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:access-denied" {
				t.Errorf("%s: type = %q", name, got)
			}
			if len(r.stub.calls) != 0 {
				t.Errorf("%s: the operation was called", name)
			}
		}
	})
}

type accountState struct{ role, status string }

// TestPublishMomentRejectsUnreadableRequests covers AC-02's request errors.
func TestPublishMomentRejectsUnreadableRequests(t *testing.T) {
	for name, test := range map[string]struct {
		change  func(*request)
		status  int
		problem string
	}{
		"non-JSON media type":      {func(r *request) { r.contentType = "text/plain" }, 415, "unsupported-media-type"},
		"no media type":            {func(r *request) { r.contentType = "" }, 415, "unsupported-media-type"},
		"body that is not JSON":    {func(r *request) { r.body = `{"content":` }, 400, "invalid-json"},
		"two JSON values":          {func(r *request) { r.body = `{} {}` }, 400, "invalid-json"},
		"missing key":              {func(r *request) { r.key = "" }, 400, "invalid-idempotency-key"},
		"short key":                {func(r *request) { r.key = "short" }, 400, "invalid-idempotency-key"},
		"key with a bad character": {func(r *request) { r.key = "7f3c9a2e 5b1d 4e8f a6c4 2d9b" }, 400, "invalid-idempotency-key"},
		"key over 128 characters":  {func(r *request) { r.key = strings.Repeat("k", 129) }, 400, "invalid-idempotency-key"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			req := r.valid(t)
			test.change(&req)
			response := r.post(t, req)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:"+test.problem {
				t.Fatalf("type = %q, want %s", got, test.problem)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q", got)
			}
			if len(r.stub.calls) != 0 {
				t.Fatal("an unreadable request reached the operation")
			}
		})
	}
}

// TestPublishMomentRejectsInvalidBodies covers AC-02's 422 cases.
func TestPublishMomentRejectsInvalidBodies(t *testing.T) {
	type issue struct{ pointer, code string }
	for name, test := range map[string]struct {
		body string
		want []issue
	}{
		"unknown property naming an author": {`{"authorId":"` + lanID + `","content":` + breakfast + `}`, []issue{{"/authorId", "invalid"}}},
		"missing content":                   {`{}`, []issue{{"/content", "required"}}},
		"null content":                      {`{"content":null}`, []issue{{"/content", "required"}}},
		"body that is an array":             {`[]`, []issue{{"", "invalid"}}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			r.stub.err = publishing.ErrInvalidRequest // the key is not bound
			req := r.valid(t)
			req.body = test.body
			response := r.post(t, req)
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
			if len(r.stub.calls) != 1 || !r.stub.calls[0].bodyRejected || r.stub.calls[0].key != validKey {
				t.Fatalf("calls = %+v, want one call that carries the key and the rejection", r.stub.calls)
			}
		})
	}
}

// TestPublishMomentMapsContentErrors covers the content-rule errors of AC-02.
func TestPublishMomentMapsContentErrors(t *testing.T) {
	r := newRig(account("member", "active"))
	r.stub.err = &publishing.InvalidContentError{Fields: []publishing.FieldError{
		{Pointer: "/content", Code: publishing.CodeTooLong},
		{Pointer: "/content/content/0/content/0/marks/0/attrs/href", Code: publishing.CodeInvalid},
	}}
	response := r.post(t, r.valid(t))
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", response.Code)
	}
	p := decodeProblem(t, response)
	if len(p.Errors) != 2 || p.Errors[0].Pointer != "/content" || p.Errors[0].Code != "tooLong" ||
		p.Errors[1].Pointer != "/content/content/0/content/0/marks/0/attrs/href" || p.Errors[1].Code != "invalid" {
		t.Fatalf("errors = %+v", p.Errors)
	}
	if p.Errors[0].Message != "Use at most 5,000 characters." || p.Errors[1].Message != "Use a link that starts with http:// or https://." {
		t.Fatalf("messages = %q, %q", p.Errors[0].Message, p.Errors[1].Message)
	}
}

// TestPublishMomentMapsOperationErrors covers the 403, 404, 409 and 500 cases.
func TestPublishMomentMapsOperationErrors(t *testing.T) {
	for name, test := range map[string]struct {
		err     error
		status  int
		problem string
	}{
		"key reused":                      {publishing.ErrIdempotencyKeyReused, 409, "idempotency-key-reused"},
		"replay of an invisible moment":   {publishing.ErrPostNotFound, 404, "post-not-found"},
		"suspended while the request ran": {publishing.ErrAccessDenied, 403, "access-denied"},
		"key rejected by the operation":   {publishing.ErrInvalidIdempotencyKey, 400, "invalid-idempotency-key"},
		"unexpected failure":              {errors.New("pq: password authentication failed"), 500, "internal-error"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			r.stub.err = test.err
			response := r.post(t, r.valid(t))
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

// TestPublishMomentChecksTheKeyBeforeARejectedBody covers the contract order:
// the key's binding comes before every 422, so the operation decides.
func TestPublishMomentChecksTheKeyBeforeARejectedBody(t *testing.T) {
	for name, body := range map[string]string{
		"missing content":  `{}`,
		"unknown property": `{"authorId":"` + lanID + `","content":` + breakfast + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			r.stub.err = publishing.ErrIdempotencyKeyReused
			req := r.valid(t)
			req.body = body
			response := r.post(t, req)
			if response.Code != http.StatusConflict {
				t.Fatalf("status = %d, want 409: %s", response.Code, response.Body.String())
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:idempotency-key-reused" {
				t.Fatalf("type = %q", got)
			}
		})
	}
}

// A rejected body that the operation accepts would publish something the
// transport layer found malformed, so it is an internal fault, not a success.
func TestPublishMomentNeverPublishesARejectedBody(t *testing.T) {
	r := newRig(account("member", "active"))
	r.stub.outcome = publishing.PublishOutcome{Post: lanPost()}
	req := r.valid(t)
	req.body = `{}`
	if response := r.post(t, req); response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
}

// An unexpected failure is logged once for operators, with the error and
// without the request's content, display names or tokens.
func TestPublishMomentLogsAnInternalFailureOnce(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(previous)

	r := newRig(account("member", "active"))
	r.stub.err = errors.New("publish moment: insert failed (SQLSTATE 53300)")
	req := r.valid(t)
	if response := r.post(t, req); response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	got := logs.String()
	if strings.Count(got, "publish moment failed") != 1 || !strings.Contains(got, "SQLSTATE 53300") {
		t.Fatalf("logs = %q, want one \"publish moment failed\" record carrying the error", got)
	}
	for _, secret := range []string{"Bánh mì", strings.TrimPrefix(req.authorization, "Bearer "), validKey} {
		if strings.Contains(got, secret) {
			t.Fatalf("logs hold %q: %s", secret, got)
		}
	}
}
