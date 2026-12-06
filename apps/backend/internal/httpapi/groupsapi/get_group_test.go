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

type viewerStub struct {
	calls  []viewCall
	result groups.Group
	err    error
}

type viewCall struct {
	actor   groups.Actor
	groupID string
}

func (s *viewerStub) View(_ context.Context, actor groups.Actor, groupID string) (groups.Group, error) {
	s.calls = append(s.calls, viewCall{actor, groupID})
	return s.result, s.err
}

// storeStub is a group store for tests that exercise the real operation.
type storeStub struct {
	calls int
	err   error
}

func (s *storeStub) GroupForMember(context.Context, string, string) (groups.Group, error) {
	s.calls++
	return groups.Group{}, s.err
}

func viewRouter(viewer GroupViewer, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		View:          viewer,
	})
	return router, tokens
}

func get(t *testing.T, router http.Handler, tokens accounts.AccessTokens, authority accounts.Authority, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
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

func TestGetGroupReturnsTheGroupDetails(t *testing.T) {
	budget, myCap, effective := int64(3_500_000), int64(800_000), int64(600_000)
	viewer := &viewerStub{result: groups.Group{
		ID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend", IsOrganizer: false,
		Members: []groups.Member{
			{ID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh", IsOrganizer: true, AvailableForTrips: true},
			{ID: "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13", DisplayName: "Minh", AvailableForTrips: false},
		},
		Limits: groups.Limits{GroupBudgetVnd: &budget, MyCapVnd: &myCap, EffectiveCapVnd: &effective},
	}}
	router, tokens := viewRouter(viewer, activeMember())

	response := get(t, router, tokens, activeMember(), "/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51")
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q", got)
	}
	want := `{"groupId":"0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51","name":"Saigon Weekend","isOrganizer":false,"memberCount":2,` +
		`"members":[{"memberId":"4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81","displayName":"Linh","isOrganizer":true,"availableForTrips":true},` +
		`{"memberId":"a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13","displayName":"Minh","isOrganizer":false,"availableForTrips":false}],` +
		`"limits":{"groupBudgetVnd":3500000,"myCapVnd":800000,"effectiveCapVnd":600000}}`
	if response.Body.String() != want {
		t.Fatalf("body = %s\nwant   %s", response.Body.String(), want)
	}
	if len(viewer.calls) != 1 || viewer.calls[0].groupID != "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51" ||
		viewer.calls[0].actor != (groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}) {
		t.Fatalf("operation calls = %+v", viewer.calls)
	}
}

// A missing group, a malformed identifier and another member's group must be
// the same response to the byte, so nothing reveals whether a group exists.
func TestGetGroupNotFoundResponsesAreIdentical(t *testing.T) {
	store := &storeStub{err: groups.ErrGroupNotFound}
	router, tokens := viewRouter(groups.GroupView{Store: store}, activeMember())

	var first *httptest.ResponseRecorder
	for _, target := range []string{
		"/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", // unknown or not a member: the store says not found
		"/groups/a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13",
		"/groups/not-a-uuid",
		"/groups/0b9c3c1e6f2a4d5e9a872f1c7d3e4b51",
		"/groups/%7B0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51%7D",
	} {
		response := get(t, router, tokens, activeMember(), target)
		if response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status = %d, Cache-Control = %q", target, response.Code, response.Header().Get("Cache-Control"))
		}
		if kind, _ := problemOf(t, response); kind != "group-not-found" {
			t.Fatalf("%s: problem = %q", target, kind)
		}
		if first == nil {
			first = response
			continue
		}
		if response.Body.String() != first.Body.String() || response.Header().Get("Content-Type") != first.Header().Get("Content-Type") {
			t.Fatalf("%s: response differs\n%s\nfrom\n%s", target, response.Body.String(), first.Body.String())
		}
	}
	if strings.Contains(first.Body.String(), "0b9c3c1e") || strings.Contains(first.Body.String(), "not-a-uuid") {
		t.Fatalf("problem echoes the identifier: %s", first.Body.String())
	}
	if store.calls != 2 {
		t.Fatalf("store reads = %d, want 2: a malformed identifier must not reach the store", store.calls)
	}
}

func TestGetGroupRequiresAnEligibleMember(t *testing.T) {
	for _, test := range []struct {
		name      string
		authority accounts.Authority
		signedIn  bool
		status    int
		problem   string
	}{
		{"signed out", accounts.Authority{}, false, http.StatusUnauthorized, "invalid-access-token"},
		{"suspended after joining", accounts.Authority{AccountID: "s", Role: accounts.RoleMember, Status: accounts.StatusSuspended, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"business", accounts.Authority{AccountID: "b", Role: accounts.RoleBusiness, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"administrator", accounts.Authority{AccountID: "a", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			viewer := &viewerStub{}
			router, tokens := viewRouter(viewer, test.authority)
			caller := test.authority
			if !test.signedIn {
				caller = accounts.Authority{}
			}
			// A malformed identifier must not change which denial the caller sees.
			response := get(t, router, tokens, caller, "/groups/not-a-uuid")
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
			if kind, _ := problemOf(t, response); kind != test.problem {
				t.Fatalf("problem = %q, want %q", kind, test.problem)
			}
			if len(viewer.calls) != 0 {
				t.Fatal("an ineligible request reached the operation")
			}
		})
	}
}

func TestGetGroupMapsOperationFailures(t *testing.T) {
	for _, test := range []struct {
		name    string
		err     error
		status  int
		problem string
	}{
		{"account no longer eligible", groups.ErrAccessDenied, http.StatusForbidden, "access-denied"},
		{"not found", groups.ErrGroupNotFound, http.StatusNotFound, "group-not-found"},
		{"storage failure", errors.New("connection refused: secret-host"), http.StatusInternalServerError, "internal-error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			router, tokens := viewRouter(&viewerStub{err: test.err}, activeMember())
			response := get(t, router, tokens, activeMember(), "/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51")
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
