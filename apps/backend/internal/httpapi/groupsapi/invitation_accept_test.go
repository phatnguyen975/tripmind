package groupsapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

type joinerStub struct {
	calls  []previewCall
	result groups.JoinedGroup
	err    error
}

func (s *joinerStub) Join(_ context.Context, actor groups.Actor, token string) (groups.JoinedGroup, error) {
	s.calls = append(s.calls, previewCall{actor, token})
	return s.result, s.err
}

func joinRouter(joiner InvitationJoiner, authority accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x47}, 32))
	router := httpapi.NewRouter("")
	RegisterRoutes(router, Services{
		Authorization:    accounts.Authorization{Tokens: tokens, Store: authorityStub{authority}},
		AcceptInvitation: joiner,
	})
	return router, tokens
}

func joinedGroup(created bool) groups.JoinedGroup {
	cap := int64(800000)
	return groups.JoinedGroup{Created: created, Group: groups.Group{
		ID: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", Name: "Saigon Weekend",
		Members: []groups.Member{
			{ID: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81", DisplayName: "Linh", IsOrganizer: true, AvailableForTrips: true},
			{ID: "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13", DisplayName: "Minh", AvailableForTrips: true},
		},
		Limits: groups.Limits{GroupBudgetVnd: ptr64(4000000), MyCapVnd: &cap, EffectiveCapVnd: &cap},
	}}
}

func ptr64(v int64) *int64 { return &v }

// TestAcceptInvitationAnswersCreatedAndExisting covers T04.2-AC-01 and AC-03.
func TestAcceptInvitationAnswersCreatedAndExisting(t *testing.T) {
	for _, test := range []struct {
		created bool
		status  int
	}{{true, http.StatusCreated}, {false, http.StatusOK}} {
		joiner := &joinerStub{result: joinedGroup(test.created)}
		router, tokens := joinRouter(joiner, activeMember())
		response := postTo(t, router, tokens, activeMember(), invitationAcceptancePath, "application/json", tokenBody(previewToken))
		if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("created=%v: status = %d, headers = %v, body %s", test.created, response.Code, response.Header(), response.Body.String())
		}
		if got := response.Header().Get("Location"); got != "/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51" {
			t.Fatalf("Location = %q", got)
		}
		for _, want := range []string{`"groupId":"0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"`, `"name":"Saigon Weekend"`, `"memberCount":2`, `"myCapVnd":800000`} {
			if !strings.Contains(response.Body.String(), want) {
				t.Fatalf("created=%v: body %s lacks %s", test.created, response.Body.String(), want)
			}
		}
		wantActor := groups.Actor{AccountID: activeMember().AccountID, Role: "member", Status: "active"}
		if len(joiner.calls) != 1 || joiner.calls[0].actor != wantActor || joiner.calls[0].token != previewToken {
			t.Fatalf("calls = %+v, want one call for the actor with the body's token", joiner.calls)
		}
	}
}

// TestAcceptInvitationChecksRequestsInTheDocumentedOrder covers T04.2-AC-06.
func TestAcceptInvitationChecksRequestsInTheDocumentedOrder(t *testing.T) {
	for _, test := range []struct {
		name, contentType, body string
		status                  int
	}{
		{"malformed JSON", "application/json", `{"token":`, 400},
		{"wrong media type", "text/plain", tokenBody(previewToken), 415},
		{"missing token", "application/json", `{}`, 422},
		{"unknown field", "application/json", `{"token":"` + previewToken + `","groupId":"x"}`, 422},
		{"null token", "application/json", `{"token":null}`, 422},
		{"15 characters", "application/json", tokenBody(strings.Repeat("a", 15)), 422},
		{"129 characters", "application/json", tokenBody(strings.Repeat("a", 129)), 422},
		{"outside the alphabet", "application/json", tokenBody(strings.Repeat("a", 42) + "!"), 422},
	} {
		t.Run(test.name, func(t *testing.T) {
			joiner := &joinerStub{result: joinedGroup(true)}
			router, tokens := joinRouter(joiner, activeMember())
			response := postTo(t, router, tokens, activeMember(), invitationAcceptancePath, test.contentType, test.body)
			if response.Code != test.status || len(joiner.calls) != 0 || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Location") != "" {
				t.Fatalf("status = %d (want %d), calls = %d, body %s", response.Code, test.status, len(joiner.calls), response.Body.String())
			}
		})
	}
}

// TestAcceptInvitationDeniesIneligibleAccountsFirst covers T04.2-AC-06.
func TestAcceptInvitationDeniesIneligibleAccountsFirst(t *testing.T) {
	joiner := &joinerStub{}
	admin := accounts.Authority{AccountID: "00000000-0000-0000-0000-0000000000e4", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}
	router, tokens := joinRouter(joiner, admin)
	if response := postTo(t, router, tokens, admin, invitationAcceptancePath, "text/plain", "{"); response.Code != http.StatusForbidden {
		t.Fatalf("administrator: status = %d", response.Code)
	}
	if response := postTo(t, router, tokens, accounts.Authority{}, invitationAcceptancePath, "text/plain", "{"); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: status = %d", response.Code)
	}
	if len(joiner.calls) != 0 {
		t.Fatalf("operation ran for an ineligible request: %+v", joiner.calls)
	}
}

// TestAcceptInvitationMapsOperationFailures covers T04.2-AC-04 and AC-08.
func TestAcceptInvitationMapsOperationFailures(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
		kind   string
	}{
		{groups.ErrInvitationUnusable, 404, "invitation-unusable"},
		{groups.ErrAccessDenied, 403, "access-denied"},
		{errors.New("database is down"), 500, "internal-error"},
	} {
		router, tokens := joinRouter(&joinerStub{err: test.err}, activeMember())
		response := postTo(t, router, tokens, activeMember(), invitationAcceptancePath, "application/json", tokenBody(previewToken))
		if response.Code != test.status || !strings.Contains(response.Body.String(), test.kind) || response.Header().Get("Cache-Control") != "no-store" ||
			response.Header().Get("Location") != "" || strings.Contains(response.Body.String(), "database is down") || strings.Contains(response.Body.String(), previewToken) {
			t.Errorf("%v: status = %d, headers = %v, body %s; want %d %s", test.err, response.Code, response.Header(), response.Body.String(), test.status, test.kind)
		}
	}
}

// TestAcceptInvitationAnswersAFullGroup covers T04.3-AC-01.
func TestAcceptInvitationAnswersAFullGroup(t *testing.T) {
	router, tokens := joinRouter(&joinerStub{err: groups.ErrGroupFull}, activeMember())
	response := postTo(t, router, tokens, activeMember(), invitationAcceptancePath, "application/json", tokenBody(previewToken))
	if response.Code != http.StatusConflict || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Location") != "" ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("status = %d, headers = %v, body %s", response.Code, response.Header(), response.Body.String())
	}
	for _, want := range []string{"urn:tripmind:problem:group-full", "This group is full", "A group can have at most 20 members."} {
		if !strings.Contains(response.Body.String(), want) {
			t.Fatalf("body %s lacks %q", response.Body.String(), want)
		}
	}
	if strings.Contains(response.Body.String(), "groupId") || strings.Contains(response.Body.String(), previewToken) {
		t.Fatalf("body reveals group details or the token: %s", response.Body.String())
	}
}

// limitedError is a rate-limit refusal like the one the module returns.
type limitedError struct{ seconds int }

func (e limitedError) Error() string          { return "too many invitation attempts" }
func (e limitedError) Unwrap() error          { return groups.ErrRateLimited }
func (e limitedError) RetryAfterSeconds() int { return e.seconds }

// TestInvitationRoutesAnswerARateLimitWithRetryAfter covers T04.4-AC-02 and AC-03.
func TestInvitationRoutesAnswerARateLimitWithRetryAfter(t *testing.T) {
	for _, test := range []struct {
		name, path string
		router     func() (*gin.Engine, accounts.AccessTokens)
	}{
		{"preview", invitationPreviewPath, func() (*gin.Engine, accounts.AccessTokens) {
			return previewRouter(&previewerStub{err: limitedError{450}}, activeMember())
		}},
		{"join", invitationAcceptancePath, func() (*gin.Engine, accounts.AccessTokens) {
			return joinRouter(&joinerStub{err: limitedError{450}}, activeMember())
		}},
	} {
		router, tokens := test.router()
		response := postTo(t, router, tokens, activeMember(), test.path, "application/json", tokenBody(previewToken))
		if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "450" || response.Header().Get("Cache-Control") != "no-store" ||
			!strings.HasPrefix(response.Header().Get("Content-Type"), "application/problem+json") || response.Header().Get("Location") != "" {
			t.Fatalf("%s: status = %d, headers = %v, body %s", test.name, response.Code, response.Header(), response.Body.String())
		}
		for _, want := range []string{"urn:tripmind:problem:rate-limited", "Try again later"} {
			if !strings.Contains(response.Body.String(), want) {
				t.Fatalf("%s: body %s lacks %q", test.name, response.Body.String(), want)
			}
		}
		if strings.Contains(response.Body.String(), "groupName") || strings.Contains(response.Body.String(), previewToken) {
			t.Fatalf("%s: body reveals group details or the token: %s", test.name, response.Body.String())
		}
	}
}
