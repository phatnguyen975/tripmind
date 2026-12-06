package groupsapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

type updaterStub struct {
	calls  []updateCall
	result groups.Group
	err    error
}

type updateCall struct {
	actor   groups.Actor
	groupID string
	updates groups.GroupUpdates
}

func (s *updaterStub) Update(_ context.Context, actor groups.Actor, groupID string, updates groups.GroupUpdates) (groups.Group, error) {
	s.calls = append(s.calls, updateCall{actor, groupID, updates})
	return s.result, s.err
}

func renameRouter(updater GroupUpdater, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization: accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		Update:        updater,
	})
	return router, tokens
}

const patchTarget = "/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"

func patch(t *testing.T, router http.Handler, tokens accounts.AccessTokens, authority accounts.Authority, target, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPatch, target, strings.NewReader(body))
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

func TestUpdateGroupRenamesAndReturnsTheGroup(t *testing.T) {
	updater := &updaterStub{result: groups.Group{
		ID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Q", IsOrganizer: true,
		Members: []groups.Member{{ID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh", IsOrganizer: true, AvailableForTrips: true}},
	}}
	router, tokens := renameRouter(updater, activeMember())

	response := patch(t, router, tokens, activeMember(), patchTarget, "application/json", `{"name":"  Q "}`)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
	want := `{"groupId":"0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51","name":"Q","isOrganizer":true,"memberCount":1,` +
		`"members":[{"memberId":"4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81","displayName":"Linh","isOrganizer":true,"availableForTrips":true}],` +
		`"limits":{"groupBudgetVnd":null,"myCapVnd":null,"effectiveCapVnd":null}}`
	if response.Body.String() != want {
		t.Fatalf("body = %s\nwant   %s", response.Body.String(), want)
	}
	wantActor := groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}
	if len(updater.calls) != 1 || updater.calls[0].actor != wantActor || updater.calls[0].groupID != "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51" ||
		updater.calls[0].updates.Name == nil || *updater.calls[0].updates.Name != "  Q " || updater.calls[0].updates.BudgetVnd != nil {
		t.Fatalf("operation calls = %+v, want only the name as sent for the operation to trim", updater.calls)
	}
}

func TestUpdateGroupRejectsInvalidRequests(t *testing.T) {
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
		{"empty body object", "application/json", `{}`, http.StatusUnprocessableEntity, "invalid-input", []string{""}},
		{"not an object", "application/json", `["Trip"]`, http.StatusUnprocessableEntity, "invalid-input", []string{""}},
		{"null body", "application/json", `null`, http.StatusUnprocessableEntity, "invalid-input", []string{""}},
		{"null name", "application/json", `{"name":null}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name"}},
		{"numeric name", "application/json", `{"name":12}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name"}},
		{"name over 200 characters", "application/json", `{"name":"` + strings.Repeat("a", 201) + `"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name"}},
		{"unknown field", "application/json", `{"name":"Trip","organizer":"someone"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/organizer"}},
		{"only an unknown field", "application/json", `{"organizer":"someone"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/organizer"}},
		{"members claim", "application/json", `{"name":"Trip","members":["x"]}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/members"}},
		{"null budget", "application/json", `{"groupBudgetVnd":null}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"budget below the minimum", "application/json", `{"groupBudgetVnd":999}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"zero budget", "application/json", `{"groupBudgetVnd":0}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"negative budget", "application/json", `{"groupBudgetVnd":-5000}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"budget above the maximum", "application/json", `{"groupBudgetVnd":1000000001}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"fractional budget", "application/json", `{"groupBudgetVnd":1500.5}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"budget in exponent form", "application/json", `{"groupBudgetVnd":4e6}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"string budget", "application/json", `{"groupBudgetVnd":"4000000"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"boolean budget", "application/json", `{"groupBudgetVnd":true}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"budget beyond 64 bits", "application/json", `{"groupBudgetVnd":99999999999999999999}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"valid name, invalid budget", "application/json", `{"name":"Trip","groupBudgetVnd":999}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/groupBudgetVnd"}},
		{"invalid name, valid budget", "application/json", `{"name":"   ","groupBudgetVnd":4000000}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name"}},
		{"both invalid", "application/json", `{"name":5,"groupBudgetVnd":"x"}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name", "/groupBudgetVnd"}},
		{"blank name and a null budget", "application/json", `{"name":" ","groupBudgetVnd":null}`, http.StatusUnprocessableEntity, "invalid-input", []string{"/name", "/groupBudgetVnd"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			updater := &updaterStub{}
			router, tokens := renameRouter(updater, activeMember())
			response := patch(t, router, tokens, activeMember(), patchTarget, test.contentType, test.body)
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
			if len(updater.calls) != 0 {
				t.Fatal("a rejected request reached the operation")
			}
		})
	}
}

func TestUpdateGroupMapsInvalidNameToFieldIssue(t *testing.T) {
	router, tokens := renameRouter(&updaterStub{err: groups.ErrInvalidName}, activeMember())
	response := patch(t, router, tokens, activeMember(), patchTarget, "application/json", `{"name":"   "}`)
	if response.Code != http.StatusUnprocessableEntity || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	kind, issues := problemOf(t, response)
	if kind != "invalid-input" || len(issues) != 1 || issues[0].Pointer != "/name" || issues[0].Code != "invalid" ||
		issues[0].Message != "Enter a group name of 1 to 60 characters." {
		t.Fatalf("problem = %q, issues = %+v", kind, issues)
	}
}

func TestUpdateGroupRequiresAnEligibleMember(t *testing.T) {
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
			updater := &updaterStub{}
			router, tokens := renameRouter(updater, test.authority)
			caller := test.authority
			if !test.signedIn {
				caller = accounts.Authority{}
			}
			// An invalid body must not change which denial the caller sees.
			response := patch(t, router, tokens, caller, "/groups/not-a-uuid", "application/json", `{"groupBudgetVnd":1}`)
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
			if kind, _ := problemOf(t, response); kind != test.problem {
				t.Fatalf("problem = %q, want %q", kind, test.problem)
			}
			if len(updater.calls) != 0 {
				t.Fatal("an ineligible request reached the operation")
			}
		})
	}
}

func TestUpdateGroupMapsOperationFailures(t *testing.T) {
	for _, test := range []struct {
		name    string
		err     error
		status  int
		problem string
	}{
		{"account no longer eligible", groups.ErrAccessDenied, http.StatusForbidden, "access-denied"},
		{"not the organizer", groups.ErrOrganizerRequired, http.StatusForbidden, "organizer-required"},
		{"not found", groups.ErrGroupNotFound, http.StatusNotFound, "group-not-found"},
		{"storage failure", errors.New("connection refused: secret-host"), http.StatusInternalServerError, "internal-error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			router, tokens := renameRouter(&updaterStub{err: test.err}, activeMember())
			response := patch(t, router, tokens, activeMember(), patchTarget, "application/json", `{"name":"Trip"}`)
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

func TestUpdateGroupOrganizerRequiredWording(t *testing.T) {
	router, tokens := renameRouter(&updaterStub{err: groups.ErrOrganizerRequired}, activeMember())
	response := patch(t, router, tokens, activeMember(), patchTarget, "application/json", `{"name":"Trip"}`)
	want := `{"detail":"Ask the group organizer to make this change.","status":403,"title":"Only the group organizer can do this","type":"urn:tripmind:problem:organizer-required"}`
	if response.Body.String() != want {
		t.Fatalf("body = %s\nwant   %s", response.Body.String(), want)
	}
}

func TestUpdateGroupPassesAValidBudgetToTheOperation(t *testing.T) {
	for _, test := range []struct {
		name, body string
		wantName   string
		hasName    bool
		wantBudget int64
	}{
		{"budget alone", `{"groupBudgetVnd":4000000}`, "", false, 4_000_000},
		{"minimum", `{"groupBudgetVnd":1000}`, "", false, 1_000},
		{"maximum", `{"groupBudgetVnd":1000000000}`, "", false, 1_000_000_000},
		{"name and budget", `{"name":" Q ","groupBudgetVnd":3500000}`, " Q ", true, 3_500_000},
	} {
		t.Run(test.name, func(t *testing.T) {
			vnd := test.wantBudget
			updater := &updaterStub{result: groups.Group{ID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Q", IsOrganizer: true,
				Limits: groups.Limits{GroupBudgetVnd: &vnd}}}
			router, tokens := renameRouter(updater, activeMember())
			response := patch(t, router, tokens, activeMember(), patchTarget, "application/json", test.body)
			if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q, body %s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
			if !strings.Contains(response.Body.String(), `"groupBudgetVnd":`+strconv.FormatInt(vnd, 10)) {
				t.Fatalf("body = %s, want the updated budget", response.Body.String())
			}
			if len(updater.calls) != 1 {
				t.Fatalf("operation calls = %+v", updater.calls)
			}
			got := updater.calls[0].updates
			if got.BudgetVnd == nil || *got.BudgetVnd != test.wantBudget || (got.Name != nil) != test.hasName || (test.hasName && *got.Name != test.wantName) {
				t.Fatalf("updates = %+v, want name %q (sent %t) and budget %d", got, test.wantName, test.hasName, test.wantBudget)
			}
		})
	}
}

func TestUpdateGroupExplainsWhyABudgetIsRejected(t *testing.T) {
	for _, test := range []struct{ body, message string }{
		{`{"groupBudgetVnd":null}`, "A group budget cannot be removed. Enter a new amount instead."},
		{`{"groupBudgetVnd":999}`, "Enter a whole amount from 1,000 to 1,000,000,000 VND."},
		{`{"groupBudgetVnd":"x"}`, "Enter a whole amount from 1,000 to 1,000,000,000 VND."},
	} {
		router, tokens := renameRouter(&updaterStub{}, activeMember())
		response := patch(t, router, tokens, activeMember(), patchTarget, "application/json", test.body)
		_, issues := problemOf(t, response)
		if len(issues) != 1 || issues[0].Pointer != "/groupBudgetVnd" || issues[0].Code != "invalid" || issues[0].Message != test.message {
			t.Errorf("%s: issues = %+v, want one /groupBudgetVnd issue %q", test.body, issues, test.message)
		}
	}
}
