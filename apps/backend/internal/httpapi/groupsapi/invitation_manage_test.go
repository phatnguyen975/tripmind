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

type statusStub struct {
	calls  []issueCall
	result groups.InvitationStatus
	err    error
}

func (s *statusStub) Status(_ context.Context, actor groups.Actor, groupID string) (groups.InvitationStatus, error) {
	s.calls = append(s.calls, issueCall{actor: actor, groupID: groupID})
	return s.result, s.err
}

type revokerStub struct {
	calls []issueCall
	err   error
}

func (s *revokerStub) Revoke(_ context.Context, actor groups.Actor, groupID string) error {
	s.calls = append(s.calls, issueCall{actor: actor, groupID: groupID})
	return s.err
}

func manageRouter(status InvitationStatusReader, revoker InvitationRevoker, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization:    accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		InvitationStatus: status,
		RevokeInvitation: revoker,
	})
	return router, tokens
}

func sendInvitation(t *testing.T, router http.Handler, tokens accounts.AccessTokens, authority accounts.Authority, method string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, invitationTarget, nil)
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

func TestInvitationStatusWritesLivenessAndExpiry(t *testing.T) {
	for _, test := range []struct {
		name   string
		result groups.InvitationStatus
		want   string
	}{
		{"live", groups.InvitationStatus{Live: true, ExpiresAt: time.Date(2026, 12, 13, 9, 0, 0, 0, time.FixedZone("ICT", 7*3600))}, `{"live":true,"expiresAt":"2026-12-13T02:00:00Z"}`},
		{"not live", groups.InvitationStatus{}, `{"live":false,"expiresAt":null}`},
		{"a stale expiry is not shown", groups.InvitationStatus{ExpiresAt: time.Now()}, `{"live":false,"expiresAt":null}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := &statusStub{result: test.result}
			router, tokens := manageRouter(stub, nil, activeMember())
			response := sendInvitation(t, router, tokens, activeMember(), http.MethodGet)
			if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("status = %d, headers = %v, body %s", response.Code, response.Header(), response.Body.String())
			}
			if response.Body.String() != test.want {
				t.Fatalf("body = %s, want %s", response.Body.String(), test.want)
			}
			wantActor := groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}
			if len(stub.calls) != 1 || stub.calls[0].actor != wantActor || stub.calls[0].groupID != "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51" {
				t.Fatalf("calls = %+v", stub.calls)
			}
		})
	}
}

func TestRevokeInvitationAnswersNoContent(t *testing.T) {
	stub := &revokerStub{}
	router, tokens := manageRouter(nil, stub, activeMember())
	response := sendInvitation(t, router, tokens, activeMember(), http.MethodDelete)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d, headers = %v, body %q", response.Code, response.Header(), response.Body.String())
	}
	if len(stub.calls) != 1 || stub.calls[0].groupID != "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51" {
		t.Fatalf("calls = %+v", stub.calls)
	}
}

func TestInvitationStatusAndRevokeMapFailures(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
		kind   string
	}{
		{groups.ErrOrganizerRequired, 403, "organizer-required"},
		{groups.ErrGroupNotFound, 404, "group-not-found"},
		{groups.ErrAccessDenied, 403, "access-denied"},
		{errors.New("database is down"), 500, "internal-error"},
	} {
		router, tokens := manageRouter(&statusStub{err: test.err}, &revokerStub{err: test.err}, activeMember())
		for _, method := range []string{http.MethodGet, http.MethodDelete} {
			response := sendInvitation(t, router, tokens, activeMember(), method)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.kind) || response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), "database is down") {
				t.Errorf("%s %v: status = %d, headers = %v, body %s", method, test.err, response.Code, response.Header(), response.Body.String())
			}
		}
	}
}

func TestInvitationStatusAndRevokeDenyIneligibleAccountsBeforeTheOperation(t *testing.T) {
	status, revoker := &statusStub{}, &revokerStub{}
	admin := accounts.Authority{AccountID: "00000000-0000-0000-0000-0000000000e4", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}
	router, tokens := manageRouter(status, revoker, admin)
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		if response := sendInvitation(t, router, tokens, admin, method); response.Code != http.StatusForbidden {
			t.Fatalf("%s as administrator: status = %d", method, response.Code)
		}
		if response := sendInvitation(t, router, tokens, accounts.Authority{}, method); response.Code != http.StatusUnauthorized {
			t.Fatalf("%s signed out: status = %d", method, response.Code)
		}
	}
	if len(status.calls)+len(revoker.calls) != 0 {
		t.Fatal("an operation ran for an ineligible request")
	}
}
