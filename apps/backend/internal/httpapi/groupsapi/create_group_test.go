package groupsapi

import (
	"bytes"
	"context"
	"encoding/json"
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

type creatorStub struct {
	calls  []createCall
	result groups.Group
	err    error
}

type createCall struct {
	actor groups.Actor
	name  string
}

func (s *creatorStub) Create(_ context.Context, actor groups.Actor, name string) (groups.Group, error) {
	s.calls = append(s.calls, createCall{actor, name})
	return s.result, s.err
}

type authorityStub struct{ authority accounts.Authority }

func (s authorityStub) FindCurrentAuthority(context.Context, string) (accounts.Authority, error) {
	return s.authority, nil
}

var newGroup = groups.Group{
	ID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend", IsOrganizer: true,
	Members: []groups.Member{{ID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh", IsOrganizer: true, AvailableForTrips: true}},
}

func activeMember() accounts.Authority {
	return accounts.Authority{AccountID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", Role: accounts.RoleMember, Status: accounts.StatusActive, AuthVersion: 1}
}

func testRouter(creator GroupCreator, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		Create:        creator,
	})
	return router, tokens
}

func post(t *testing.T, router http.Handler, tokens accounts.AccessTokens, authority accounts.Authority, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/groups", strings.NewReader(body))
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

func problemOf(t *testing.T, response *httptest.ResponseRecorder) (string, []httpapi.RequestFieldIssue) {
	t.Helper()
	var problem struct {
		Type   string                      `json:"type"`
		Errors []httpapi.RequestFieldIssue `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem body %q: %v", response.Body.String(), err)
	}
	return strings.TrimPrefix(problem.Type, "urn:tripmind:problem:"), problem.Errors
}

func TestCreateGroupReturnsTheNewGroup(t *testing.T) {
	creator := &creatorStub{result: newGroup}
	router, tokens := testRouter(creator, activeMember())

	response := post(t, router, tokens, activeMember(), "application/json", `{"name":"  Saigon Weekend  "}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Location"); got != "/groups/"+newGroup.ID {
		t.Fatalf("Location = %q, want /groups/%s", got, newGroup.ID)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q", got)
	}
	want := `{"groupId":"0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51","name":"Saigon Weekend","isOrganizer":true,"memberCount":1,` +
		`"members":[{"memberId":"4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81","displayName":"Linh","isOrganizer":true,"availableForTrips":true}],` +
		`"limits":{"groupBudgetVnd":null,"myCapVnd":null,"effectiveCapVnd":null}}`
	if response.Body.String() != want {
		t.Fatalf("body = %s\nwant   %s", response.Body.String(), want)
	}
	if len(creator.calls) != 1 || creator.calls[0].name != "  Saigon Weekend  " ||
		creator.calls[0].actor != (groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}) {
		t.Fatalf("operation calls = %+v", creator.calls)
	}
}

func TestCreateGroupRejectsInvalidRequests(t *testing.T) {
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		status      int
		problem     string
		pointers    []string
	}{
		{"not JSON", "application/json", `{"name":`, http.StatusBadRequest, "invalid-json", nil},
		{"two JSON values", "application/json", `{"name":"a"}{"name":"b"}`, http.StatusBadRequest, "invalid-json", nil},
		{"wrong media type", "text/plain", `{"name":"Trip"}`, http.StatusUnsupportedMediaType, "unsupported-media-type", nil},
		{"no media type", "", `{"name":"Trip"}`, http.StatusUnsupportedMediaType, "unsupported-media-type", nil},
		{"missing name", "application/json", `{}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name"}},
		{"null name", "application/json", `{"name":null}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name"}},
		{"numeric name", "application/json", `{"name":12}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name"}},
		{"unknown field", "application/json", `{"name":"Trip","organizer":"someone"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/organizer"}},
		{"role claim", "application/json", `{"name":"Trip","role":"member"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/role"}},
		{"membership claim", "application/json", `{"name":"Trip","members":["x"]}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/members"}},
		{"not an object", "application/json", `["Trip"]`, http.StatusUnprocessableEntity, "invalid-input", []string{"", "/name"}},
		{"name over 200 characters", "application/json", `{"name":"` + strings.Repeat("a", 201) + `"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			creator := &creatorStub{result: newGroup}
			router, tokens := testRouter(creator, activeMember())
			response := post(t, router, tokens, activeMember(), test.contentType, test.body)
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
			}
			if strings.Join(pointers, ",") != strings.Join(test.pointers, ",") {
				t.Fatalf("pointers = %v, want %v", pointers, test.pointers)
			}
			if len(creator.calls) != 0 {
				t.Fatal("a rejected request reached the operation")
			}
		})
	}
}

func TestCreateGroupMapsInvalidNameToFieldIssue(t *testing.T) {
	creator := &creatorStub{err: groups.ErrInvalidName}
	router, tokens := testRouter(creator, activeMember())
	response := post(t, router, tokens, activeMember(), "application/json", `{"name":"   "}`)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	kind, issues := problemOf(t, response)
	if kind != "invalid-input" || len(issues) != 1 || issues[0].Pointer != "/name" || issues[0].Code != "invalid" ||
		issues[0].Message != "Enter a group name of 1 to 60 characters." {
		t.Fatalf("problem = %q, issues = %+v", kind, issues)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", response.Header().Get("Cache-Control"))
	}
}

func TestCreateGroupRequiresAnEligibleMember(t *testing.T) {
	for _, test := range []struct {
		name      string
		authority accounts.Authority
		signedIn  bool
		status    int
		problem   string
	}{
		{"signed out", accounts.Authority{}, false, http.StatusUnauthorized, "invalid-access-token"},
		{"business", accounts.Authority{AccountID: "b", Role: accounts.RoleBusiness, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"administrator", accounts.Authority{AccountID: "a", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"suspended", accounts.Authority{AccountID: "s", Role: accounts.RoleMember, Status: accounts.StatusSuspended, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
		{"pending", accounts.Authority{AccountID: "p", Role: accounts.RoleMember, Status: accounts.StatusPendingActivation, AuthVersion: 1}, true, http.StatusForbidden, "access-denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			creator := &creatorStub{result: newGroup}
			router, tokens := testRouter(creator, test.authority)
			caller := test.authority
			if !test.signedIn {
				caller = accounts.Authority{}
			}
			// An invalid body must not change which denial the caller sees.
			response := post(t, router, tokens, caller, "application/json", `{"name":"  ","role":"member"}`)
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
			if kind, _ := problemOf(t, response); kind != test.problem {
				t.Fatalf("problem = %q, want %q", kind, test.problem)
			}
			if test.status == http.StatusUnauthorized && response.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("WWW-Authenticate = %q", response.Header().Get("WWW-Authenticate"))
			}
			if len(creator.calls) != 0 {
				t.Fatal("an ineligible request reached the operation")
			}
		})
	}
}

func TestCreateGroupMapsOperationFailures(t *testing.T) {
	for _, test := range []struct {
		name    string
		err     error
		status  int
		problem string
	}{
		{"account no longer eligible", groups.ErrAccessDenied, http.StatusForbidden, "access-denied"},
		{"storage failure", errors.New("connection refused: secret-host"), http.StatusInternalServerError, "internal-error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			router, tokens := testRouter(&creatorStub{err: test.err}, activeMember())
			response := post(t, router, tokens, activeMember(), "application/json", `{"name":"Trip"}`)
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
