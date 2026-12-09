package publishingapi

import (
	"bytes"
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

// del is a DELETE /moments/{id} request. id may carry a query string. The body
// is sent as given.
func (r *rig) del(t *testing.T, id string, req request) *httptest.ResponseRecorder {
	t.Helper()
	httpRequest := httptest.NewRequest(http.MethodDelete, "/moments/"+id, strings.NewReader(req.body))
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

// memberDelete is a request an active member's token can withdraw with.
func (r *rig) memberDelete(t *testing.T) request {
	return request{authorization: "Bearer " + r.token(t, time.Now())}
}

// TestWithdrawMomentRespondsWithNoContent covers the success wire of
// FEAT-012-T01.7-AC-01.
func TestWithdrawMomentRespondsWithNoContent(t *testing.T) {
	r := newRig(account("member", "active"))
	response := r.del(t, postID, r.memberDelete(t))

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if response.Body.Len() != 0 {
		t.Errorf("body = %q, want none", response.Body.String())
	}
}

// TestWithdrawMomentPassesTheSessionAccountAndTheTargetOnly proves the
// operation receives the actor from the session and the target from the path.
// The route documents no body and no query, so neither can name another author:
// they are ignored, and none of them is read, rejected or answered with 4xx.
func TestWithdrawMomentPassesTheSessionAccountAndTheTargetOnly(t *testing.T) {
	for name, test := range map[string]struct {
		path string
		req  func(request) request
	}{
		"plain": {postID, func(r request) request { return r }},
		"body naming another author": {postID, func(r request) request {
			r.contentType, r.body = "application/json", `{"authorId":"`+lanID+`","postId":"00000000-0000-0000-0000-000000000001"}`
			return r
		}},
		"query naming another author": {postID + "?authorId=00000000-0000-0000-0000-000000000001&postId=x", func(r request) request { return r }},
		"body that is not JSON": {postID, func(r request) request {
			r.contentType, r.body = "text/plain", `{`
			return r
		}},
		"malformed JSON body": {postID, func(r request) request {
			r.contentType, r.body = "application/json", `{"authorId":`
			return r
		}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(account("member", "active"))
			response := r.del(t, test.path, test.req(r.memberDelete(t)))
			if response.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204: %s", response.Code, response.Body.String())
			}
			want := []withdrawCall{{actor: publishing.Actor{AccountID: lanID, Role: "member", Status: "active"}, postID: postID}}
			if !reflect.DeepEqual(r.withdrawer.calls, want) {
				t.Fatalf("calls = %+v, want %+v", r.withdrawer.calls, want)
			}
		})
	}
}

// TestWithdrawMomentAccessIsCheckedBeforeAnythingElse covers AC-03's 401 and
// 403: both come before the identifier is looked at.
func TestWithdrawMomentAccessIsCheckedBeforeAnythingElse(t *testing.T) {
	t.Run("401 for a request without a valid token", func(t *testing.T) {
		r := newRig(account("member", "active"))
		for name, authorization := range map[string]string{
			"signed out":    "",
			"garbage":       "Bearer not-a-token",
			"wrong scheme":  "Basic " + r.token(t, time.Now()),
			"expired token": "Bearer " + r.token(t, time.Now().Add(-time.Hour)),
		} {
			response := r.del(t, "not-a-uuid", request{authorization: authorization})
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
		if len(r.withdrawer.calls) != 0 {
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
			response := r.del(t, "not-a-uuid", r.memberDelete(t))
			if response.Code != http.StatusForbidden {
				t.Errorf("%s: status = %d, want 403", name, response.Code)
			}
			if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:access-denied" {
				t.Errorf("%s: type = %q", name, got)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s: Cache-Control = %q", name, got)
			}
			if len(r.withdrawer.calls) != 0 {
				t.Errorf("%s: the operation was called", name)
			}
		}
	})
}

// TestWithdrawMomentMapsOperationErrors covers the 403, 404 and 500 cases.
func TestWithdrawMomentMapsOperationErrors(t *testing.T) {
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
			r.withdrawer.err = test.err
			response := r.del(t, postID, r.memberDelete(t))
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

// TestWithdrawMomentPassesTheIdentifierUnchanged: the operation, not the route,
// decides that a malformed identifier names no moment.
func TestWithdrawMomentPassesTheIdentifierUnchanged(t *testing.T) {
	r := newRig(account("member", "active"))
	r.withdrawer.err = publishing.ErrPostNotFound
	response := r.del(t, "not-a-uuid", r.memberDelete(t))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.Code)
	}
	if got := decodeProblem(t, response).Type; got != "urn:tripmind:problem:post-not-found" {
		t.Fatalf("type = %q", got)
	}
	if len(r.withdrawer.calls) != 1 || r.withdrawer.calls[0].postID != "not-a-uuid" {
		t.Fatalf("calls = %+v, want the identifier passed unchanged", r.withdrawer.calls)
	}
}

// An unexpected failure is logged once for operators, with the error and
// without display names or tokens.
func TestWithdrawMomentLogsAnInternalFailureOnce(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(previous)

	r := newRig(account("member", "active"))
	r.withdrawer.err = errors.New("withdraw moment: update failed (SQLSTATE 53300)")
	req := r.memberDelete(t)
	if response := r.del(t, postID, req); response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	got := logs.String()
	if strings.Count(got, "withdraw moment failed") != 1 || !strings.Contains(got, "SQLSTATE 53300") {
		t.Fatalf("logs = %q, want one \"withdraw moment failed\" record carrying the error", got)
	}
	if token := strings.TrimPrefix(req.authorization, "Bearer "); strings.Contains(got, token) {
		t.Fatalf("logs hold the access token: %s", got)
	}
}
