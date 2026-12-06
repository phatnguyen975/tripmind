package groupsapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

type myCapStub struct {
	calls  []myCapCall
	result groups.Limits
	err    error
}

type myCapCall struct {
	actor   groups.Actor
	groupID string
	capVnd  *int64
}

func (s *myCapStub) Replace(_ context.Context, actor groups.Actor, groupID string, capVnd *int64) (groups.Limits, error) {
	s.calls = append(s.calls, myCapCall{actor, groupID, capVnd})
	return s.result, s.err
}

func myCapRouter(replacer MyCapReplacer, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		MyCap:         replacer,
	})
	return router, tokens
}

const myCapTarget = patchTarget + "/my-cap"

func put(t *testing.T, router http.Handler, tokens accounts.AccessTokens, authority accounts.Authority, target, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPut, target, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if authority.AccountID != "" {
		raw, err := tokens.Issue(authority.AccountID, authority.AuthVersion, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestReplaceMyCapReturnsOnlyTheLimits(t *testing.T) {
	budget, mine, effective := int64(4_000_000), int64(800_000), int64(600_000)
	replacer := &myCapStub{result: groups.Limits{GroupBudgetVnd: &budget, MyCapVnd: &mine, EffectiveCapVnd: &effective}}
	router, tokens := myCapRouter(replacer, activeMember())

	response := put(t, router, tokens, activeMember(), myCapTarget, "application/json", `{"personalCapVnd":800000}`)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status = %d, headers = %v, body %s", response.Code, response.Header(), response.Body.String())
	}
	want := `{"limits":{"groupBudgetVnd":4000000,"myCapVnd":800000,"effectiveCapVnd":600000}}`
	if response.Body.String() != want {
		t.Fatalf("body = %s\nwant   %s", response.Body.String(), want)
	}
	wantActor := groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}
	if len(replacer.calls) != 1 || replacer.calls[0].actor != wantActor || replacer.calls[0].groupID != "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51" ||
		replacer.calls[0].capVnd == nil || *replacer.calls[0].capVnd != 800_000 {
		t.Fatalf("operation calls = %+v", replacer.calls)
	}
}

func TestReplaceMyCapAcceptsNullBoundsAndACapAboveTheBudget(t *testing.T) {
	for _, test := range []struct {
		body string
		want *int64
	}{
		{`{"personalCapVnd":null}`, nil},
		{`{"personalCapVnd":1000}`, ptr(int64(1_000))},
		{`{"personalCapVnd":1000000000}`, ptr(int64(1_000_000_000))},
	} {
		replacer := &myCapStub{}
		router, tokens := myCapRouter(replacer, activeMember())
		response := put(t, router, tokens, activeMember(), myCapTarget, "application/json", test.body)
		if response.Code != http.StatusOK || len(replacer.calls) != 1 {
			t.Fatalf("%s: status = %d, calls = %d, body %s", test.body, response.Code, len(replacer.calls), response.Body.String())
		}
		got := replacer.calls[0].capVnd
		if (got == nil) != (test.want == nil) || (got != nil && *got != *test.want) {
			t.Fatalf("%s: cap = %v, want %v", test.body, got, test.want)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestReplaceMyCapRejectsInvalidRequests(t *testing.T) {
	const message = "Enter a whole amount from 1,000 to 1,000,000,000 VND."
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		status      int
		problem     string
		pointers    []string
	}{
		{"not JSON", "application/json", `{"personalCapVnd":`, http.StatusBadRequest, "invalid-json", nil},
		{"wrong media type", "text/plain", `{"personalCapVnd":800000}`, http.StatusUnsupportedMediaType, "unsupported-media-type", nil},
		{"no media type", "", `{"personalCapVnd":800000}`, http.StatusUnsupportedMediaType, "unsupported-media-type", nil},
		{"empty body object", "application/json", `{}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/personalCapVnd"}},
		{"not an object", "application/json", `800000`, http.StatusUnprocessableEntity, "invalid-input", []string{""}},
		{"negative", "application/json", `{"personalCapVnd":-5000}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/personalCapVnd"}},
		{"fractional", "application/json", `{"personalCapVnd":1500.5}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/personalCapVnd"}},
		{"below the minimum", "application/json", `{"personalCapVnd":999}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/personalCapVnd"}},
		{"zero", "application/json", `{"personalCapVnd":0}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/personalCapVnd"}},
		{"above the maximum", "application/json", `{"personalCapVnd":1000000001}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/personalCapVnd"}},
		{"exponent form", "application/json", `{"personalCapVnd":8e5}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/personalCapVnd"}},
		{"string", "application/json", `{"personalCapVnd":"800000"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/personalCapVnd"}},
		{"beyond 64 bits", "application/json", `{"personalCapVnd":99999999999999999999}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/personalCapVnd"}},
		{"names another member", "application/json", `{"personalCapVnd":2000000,"memberId":"a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/memberId"}},
		{"names an account", "application/json", `{"personalCapVnd":2000000,"accountId":"x"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/accountId"}},
		{"unknown field and a bad cap", "application/json", `{"personalCapVnd":1,"memberId":"x"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/memberId", "/personalCapVnd"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			replacer := &myCapStub{}
			router, tokens := myCapRouter(replacer, activeMember())
			response := put(t, router, tokens, activeMember(), myCapTarget, test.contentType, test.body)
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
			kind, issues := problemOf(t, response)
			if kind != test.problem {
				t.Fatalf("problem = %q, want %q", kind, test.problem)
			}
			var pointers []string
			for _, issue := range issues {
				pointers = append(pointers, issue.Pointer)
				if issue.Pointer == "/personalCapVnd" && issue.Message != message {
					t.Fatalf("message = %q", issue.Message)
				}
			}
			if strings.Join(pointers, ",") != strings.Join(test.pointers, ",") {
				t.Fatalf("pointers = %v, want %v", pointers, test.pointers)
			}
			if len(replacer.calls) != 0 {
				t.Fatal("a rejected request reached the operation")
			}
		})
	}
}

func TestReplaceMyCapRequiresAnEligibleMember(t *testing.T) {
	for _, test := range []struct {
		name      string
		authority accounts.Authority
		signedIn  bool
		status    int
		problem   string
	}{
		{"signed out", accounts.Authority{}, false, http.StatusUnauthorized, "invalid-access-token"},
		{"administrator", accounts.Authority{AccountID: "a", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"business", accounts.Authority{AccountID: "b", Role: accounts.RoleBusiness, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"suspended", accounts.Authority{AccountID: "s", Role: accounts.RoleMember, Status: accounts.StatusSuspended, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			replacer := &myCapStub{}
			router, tokens := myCapRouter(replacer, test.authority)
			caller := test.authority
			if !test.signedIn {
				caller = accounts.Authority{}
			}
			response := put(t, router, tokens, caller, "/groups/not-a-uuid/my-cap", "application/json", `{"personalCapVnd":1}`)
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
			if kind, _ := problemOf(t, response); kind != test.problem {
				t.Fatalf("problem = %q, want %q", kind, test.problem)
			}
			if len(replacer.calls) != 0 {
				t.Fatal("an ineligible request reached the operation")
			}
		})
	}
}

func TestReplaceMyCapMapsOperationFailures(t *testing.T) {
	for _, test := range []struct {
		name    string
		err     error
		status  int
		problem string
	}{
		{"account no longer eligible", groups.ErrAccessDenied, http.StatusForbidden, "access-denied"},
		{"not found", groups.ErrGroupNotFound, http.StatusNotFound, "group-not-found"},
		{"invalid cap", groups.ErrInvalidCap, http.StatusUnprocessableEntity, "invalid-input"},
		{"storage failure", errors.New("connection refused: secret-host"), http.StatusInternalServerError, "internal-error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			router, tokens := myCapRouter(&myCapStub{err: test.err}, activeMember())
			response := put(t, router, tokens, activeMember(), myCapTarget, "application/json", `{"personalCapVnd":900000}`)
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q", response.Code, response.Header().Get("Cache-Control"))
			}
			if kind, _ := problemOf(t, response); kind != test.problem {
				t.Fatalf("problem = %q, want %q", kind, test.problem)
			}
			if strings.Contains(response.Body.String(), "secret-host") {
				t.Fatalf("response exposes the internal error: %s", response.Body.String())
			}
		})
	}
}
