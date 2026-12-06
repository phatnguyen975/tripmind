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

type issuerStub struct {
	calls  []issueCall
	result groups.IssuedInvitation
	err    error
}

type issueCall struct {
	actor   groups.Actor
	groupID string
	days    *int
}

func (s *issuerStub) Issue(_ context.Context, actor groups.Actor, groupID string, days *int) (groups.IssuedInvitation, error) {
	s.calls = append(s.calls, issueCall{actor, groupID, days})
	return s.result, s.err
}

const invitationTarget = patchTarget + "/invitation"

func issuerRouter(issuer InvitationIssuer, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization:   accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		IssueInvitation: issuer,
	})
	return router, tokens
}

func postInvitation(t *testing.T, router http.Handler, tokens accounts.AccessTokens, authority accounts.Authority, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, invitationTarget, strings.NewReader(body))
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

func TestIssueInvitationReturnsTheTokenOnce(t *testing.T) {
	issuer := &issuerStub{result: groups.IssuedInvitation{Token: "T0ken", ExpiresAt: time.Date(2026, 12, 13, 9, 0, 0, 0, time.FixedZone("ICT", 7*3600))}}
	router, tokens := issuerRouter(issuer, activeMember())

	response := postInvitation(t, router, tokens, activeMember(), "", "")
	if response.Code != http.StatusCreated || response.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status = %d, headers = %v, body %s", response.Code, response.Header(), response.Body.String())
	}
	if want := `{"token":"T0ken","expiresAt":"2026-12-13T02:00:00Z"}`; response.Body.String() != want {
		t.Fatalf("body = %s, want %s", response.Body.String(), want)
	}
	wantActor := groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}
	if len(issuer.calls) != 1 || issuer.calls[0].actor != wantActor || issuer.calls[0].groupID != "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51" || issuer.calls[0].days != nil {
		t.Fatalf("calls = %+v, want one call with the default expiry", issuer.calls)
	}
}

func TestIssueInvitationPassesTheChosenExpiry(t *testing.T) {
	for _, test := range []struct {
		contentType, body string
		want              *int
	}{
		{"", "", nil},
		{"text/plain", "", nil},
		{"application/json", `{}`, nil},
		{"application/json", `{"expiresInDays":1}`, ptr(1)},
		{"application/json; charset=utf-8", `{"expiresInDays":7}`, ptr(7)},
		{"application/json", `{"expiresInDays":30}`, ptr(30)},
	} {
		issuer := &issuerStub{}
		router, tokens := issuerRouter(issuer, activeMember())
		response := postInvitation(t, router, tokens, activeMember(), test.contentType, test.body)
		if response.Code != http.StatusCreated || len(issuer.calls) != 1 {
			t.Fatalf("%q: status = %d, calls = %d, body %s", test.body, response.Code, len(issuer.calls), response.Body.String())
		}
		got := issuer.calls[0].days
		if (got == nil) != (test.want == nil) || (got != nil && *got != *test.want) {
			t.Fatalf("%q: days = %v, want %v", test.body, got, test.want)
		}
	}
}

func TestIssueInvitationRejectsBadRequestsBeforeTheOperation(t *testing.T) {
	for _, test := range []struct {
		name, contentType, body string
		status                  int
		pointer                 string
	}{
		{"two days", "application/json", `{"expiresInDays":2}`, 422, "/expiresInDays"},
		{"zero", "application/json", `{"expiresInDays":0}`, 422, "/expiresInDays"},
		{"negative", "application/json", `{"expiresInDays":-7}`, 422, "/expiresInDays"},
		{"fraction", "application/json", `{"expiresInDays":1.5}`, 422, "/expiresInDays"},
		{"seven point zero", "application/json", `{"expiresInDays":7.0}`, 422, "/expiresInDays"},
		{"exponent", "application/json", `{"expiresInDays":7e0}`, 422, "/expiresInDays"},
		{"string", "application/json", `{"expiresInDays":"7"}`, 422, "/expiresInDays"},
		{"null", "application/json", `{"expiresInDays":null}`, 422, "/expiresInDays"},
		{"huge", "application/json", `{"expiresInDays":99999999999999999999}`, 422, "/expiresInDays"},
		{"unknown field", "application/json", `{"label":"x"}`, 422, "/label"},
		{"not an object", "application/json", `7`, 422, ""},
		{"malformed", "application/json", `{"expiresInDays":`, 400, ""},
		{"wrong media type", "text/plain", `{"expiresInDays":7}`, 415, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			issuer := &issuerStub{}
			router, tokens := issuerRouter(issuer, activeMember())
			response := postInvitation(t, router, tokens, activeMember(), test.contentType, test.body)
			if response.Code != test.status || len(issuer.calls) != 0 || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d (want %d), calls = %d, body %s", response.Code, test.status, len(issuer.calls), response.Body.String())
			}
			if test.pointer != "" && !strings.Contains(response.Body.String(), `"pointer":"`+test.pointer+`"`) {
				t.Fatalf("body = %s, want an issue on %s", response.Body.String(), test.pointer)
			}
		})
	}
}

func TestIssueInvitationMapsOperationFailures(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
		kind   string
	}{
		{groups.ErrOrganizerRequired, 403, "organizer-required"},
		{groups.ErrGroupNotFound, 404, "group-not-found"},
		{groups.ErrAccessDenied, 403, "access-denied"},
		{groups.ErrInvalidExpiry, 422, "/expiresInDays"},
		{errors.New("database is down"), 500, ""},
	} {
		router, tokens := issuerRouter(&issuerStub{err: test.err}, activeMember())
		response := postInvitation(t, router, tokens, activeMember(), "", "")
		if response.Code != test.status || !strings.Contains(response.Body.String(), test.kind) {
			t.Errorf("%v: status = %d, body %s; want %d %s", test.err, response.Code, response.Body.String(), test.status, test.kind)
		}
		if response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), "database is down") {
			t.Errorf("%v: headers = %v, body %s", test.err, response.Header(), response.Body.String())
		}
	}
}

func TestIssueInvitationDeniesIneligibleAccountsBeforeTheOperation(t *testing.T) {
	issuer := &issuerStub{}
	admin := accounts.Authority{AccountID: "00000000-0000-0000-0000-0000000000e4", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}
	router, tokens := issuerRouter(issuer, admin)
	if response := postInvitation(t, router, tokens, admin, "", ""); response.Code != http.StatusForbidden {
		t.Fatalf("administrator: status = %d", response.Code)
	}
	if response := postInvitation(t, router, tokens, accounts.Authority{}, "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: status = %d", response.Code)
	}
	if len(issuer.calls) != 0 {
		t.Fatalf("operation ran for an ineligible request: %+v", issuer.calls)
	}
}
