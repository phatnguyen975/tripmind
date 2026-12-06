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

type previewerStub struct {
	calls  []previewCall
	result groups.InvitationGroupPreview
	err    error
}

type previewCall struct {
	actor groups.Actor
	token string
}

func (s *previewerStub) Preview(_ context.Context, actor groups.Actor, token string) (groups.InvitationGroupPreview, error) {
	s.calls = append(s.calls, previewCall{actor, token})
	return s.result, s.err
}

// previewToken is a token with the published shape, 43 base64url characters.
var previewToken = strings.Repeat("a", 43)

func previewRouter(previewer InvitationPreviewer, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization:     accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		PreviewInvitation: previewer,
	})
	return router, tokens
}

func postTo(t *testing.T, router http.Handler, tokens accounts.AccessTokens, authority accounts.Authority, target, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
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

func tokenBody(token string) string { return `{"token":"` + token + `"}` }

// TestPreviewInvitationReturnsOnlyTheNameAndCount covers T04.1-AC-01.
func TestPreviewInvitationReturnsOnlyTheNameAndCount(t *testing.T) {
	previewer := &previewerStub{result: groups.InvitationGroupPreview{GroupName: "Saigon Weekend", MemberCount: 3}}
	router, tokens := previewRouter(previewer, activeMember())

	response := postTo(t, router, tokens, activeMember(), invitationPreviewPath, "application/json; charset=utf-8", tokenBody(previewToken))
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status = %d, headers = %v, body %s", response.Code, response.Header(), response.Body.String())
	}
	if want := `{"groupName":"Saigon Weekend","memberCount":3}`; response.Body.String() != want {
		t.Fatalf("body = %s, want %s", response.Body.String(), want)
	}
	wantActor := groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}
	if len(previewer.calls) != 1 || previewer.calls[0].actor != wantActor || previewer.calls[0].token != previewToken {
		t.Fatalf("calls = %+v, want one call for the actor with the body's token", previewer.calls)
	}
}

// TestPreviewInvitationChecksRequestsInTheDocumentedOrder covers T04.1-AC-04.
func TestPreviewInvitationChecksRequestsInTheDocumentedOrder(t *testing.T) {
	for _, test := range []struct {
		name, contentType, body string
		status                  int
		pointer                 string
		code                    string
	}{
		{"malformed JSON", "application/json", `{"token":`, 400, "", ""},
		{"trailing data", "application/json", tokenBody(previewToken) + `{}`, 400, "", ""},
		{"wrong media type", "text/plain", tokenBody(previewToken), 415, "", ""},
		{"no media type", "", tokenBody(previewToken), 415, "", ""},
		{"missing token", "application/json", `{}`, 422, "/token", "required"},
		{"not an object", "application/json", `[1]`, 422, "", ""},
		{"unknown field", "application/json", `{"token":"` + previewToken + `","groupId":"x"}`, 422, "/groupId", "invalid"},
		{"null token", "application/json", `{"token":null}`, 422, "/token", "invalid"},
		{"number token", "application/json", `{"token":12345678901234567890}`, 422, "/token", "invalid"},
		{"15 characters", "application/json", tokenBody(strings.Repeat("a", 15)), 422, "/token", "invalid"},
		{"129 characters", "application/json", tokenBody(strings.Repeat("a", 129)), 422, "/token", "invalid"},
		{"empty token", "application/json", tokenBody(""), 422, "/token", "invalid"},
		{"outside the alphabet", "application/json", tokenBody(strings.Repeat("a", 42) + "!"), 422, "/token", "invalid"},
		{"padding", "application/json", tokenBody(strings.Repeat("a", 42) + "="), 422, "/token", "invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			previewer := &previewerStub{result: groups.InvitationGroupPreview{GroupName: "Saigon Weekend", MemberCount: 3}}
			router, tokens := previewRouter(previewer, activeMember())
			response := postTo(t, router, tokens, activeMember(), invitationPreviewPath, test.contentType, test.body)
			if response.Code != test.status || len(previewer.calls) != 0 || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d (want %d), calls = %d, body %s", response.Code, test.status, len(previewer.calls), response.Body.String())
			}
			if strings.Contains(response.Body.String(), "Saigon") {
				t.Fatalf("body reveals group details: %s", response.Body.String())
			}
			if test.pointer != "" && (!strings.Contains(response.Body.String(), `"pointer":"`+test.pointer+`"`) || !strings.Contains(response.Body.String(), `"code":"`+test.code+`"`)) {
				t.Fatalf("body = %s, want a %s issue on %s", response.Body.String(), test.code, test.pointer)
			}
		})
	}
}

// TestPreviewInvitationDeniesIneligibleAccountsBeforeReadingTheBody covers T04.1-AC-04.
func TestPreviewInvitationDeniesIneligibleAccountsBeforeReadingTheBody(t *testing.T) {
	previewer := &previewerStub{}
	for name, authority := range map[string]accounts.Authority{
		"administrator": {AccountID: "00000000-0000-0000-0000-0000000000e4", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1},
		"business":      {AccountID: "00000000-0000-0000-0000-0000000000e5", Role: accounts.RoleBusiness, Status: accounts.StatusActive, AuthVersion: 1},
	} {
		router, tokens := previewRouter(previewer, authority)
		// A body that would fail every later check still meets 403 first.
		if response := postTo(t, router, tokens, authority, invitationPreviewPath, "text/plain", "{"); response.Code != http.StatusForbidden {
			t.Fatalf("%s: status = %d, body %s", name, response.Code, response.Body.String())
		}
	}
	router, tokens := previewRouter(previewer, activeMember())
	if response := postTo(t, router, tokens, accounts.Authority{}, invitationPreviewPath, "text/plain", "{"); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: status = %d", response.Code)
	}
	if len(previewer.calls) != 0 {
		t.Fatalf("operation ran for an ineligible request: %+v", previewer.calls)
	}
}

// TestPreviewInvitationMapsOperationFailures covers T04.1-AC-02, AC-03 and AC-05.
func TestPreviewInvitationMapsOperationFailures(t *testing.T) {
	unusable := func() string {
		router, tokens := previewRouter(&previewerStub{err: groups.ErrInvitationUnusable}, activeMember())
		response := postTo(t, router, tokens, activeMember(), invitationPreviewPath, "application/json", tokenBody(previewToken))
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), "urn:tripmind:problem:invitation-unusable") || response.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/problem+json") {
			t.Fatalf("status = %d, headers = %v, body %s", response.Code, response.Header(), response.Body.String())
		}
		return response.Body.String()
	}
	if first, second := unusable(), unusable(); first != second {
		t.Fatalf("unusable responses differ: %s vs %s", first, second)
	}

	for _, test := range []struct {
		err    error
		status int
		kind   string
	}{
		{groups.ErrAccessDenied, 403, "access-denied"},
		{errors.New("database is down"), 500, "internal-error"},
	} {
		router, tokens := previewRouter(&previewerStub{err: test.err}, activeMember())
		response := postTo(t, router, tokens, activeMember(), invitationPreviewPath, "application/json", tokenBody(previewToken))
		if response.Code != test.status || !strings.Contains(response.Body.String(), test.kind) || strings.Contains(response.Body.String(), "database is down") || strings.Contains(response.Body.String(), previewToken) {
			t.Errorf("%v: status = %d, body %s; want %d %s", test.err, response.Code, response.Body.String(), test.status, test.kind)
		}
	}
}
