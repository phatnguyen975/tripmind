package accountsapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func TestMemberInterestsHTTPReadReplaceAndClear(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &memberInterestsHTTPStub{}
	router, tokens := memberInterestsTestRouter(service, accounts.Authority{
		AccountID: "member-id", Role: accounts.RoleMember, Status: accounts.StatusActive, AuthVersion: 1,
	})
	access := memberInterestsToken(t, tokens, "member-id", 1)

	response := memberInterestsRequest(router, http.MethodGet, "", access)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" ||
		response.Body.String() != "{\"interestTags\":[]}" {
		t.Fatalf("empty GET status=%d cache=%q body=%s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}

	response = memberInterestsRequest(router, http.MethodPut, `{"interestTags":["architecture","street food"]}`, access)
	if response.Code != http.StatusOK || response.Body.String() != "{\"interestTags\":[\"architecture\",\"street food\"]}" {
		t.Fatalf("replace status=%d body=%s", response.Code, response.Body.String())
	}
	response = memberInterestsRequest(router, http.MethodGet, "", access)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"architecture","street food"`) {
		t.Fatalf("subsequent GET status=%d body=%s", response.Code, response.Body.String())
	}
	response = memberInterestsRequest(router, http.MethodPut, `{"interestTags":[]}`, access)
	if response.Code != http.StatusOK || response.Body.String() != "{\"interestTags\":[]}" {
		t.Fatalf("clear status=%d body=%s", response.Code, response.Body.String())
	}
	boundaryTags := make([]string, accounts.MaxInterestTags)
	for i := range boundaryTags {
		boundaryTags[i] = "tag-" + string(rune('a'+i))
	}
	boundaryTags[0] = strings.Repeat("界", accounts.MaxInterestTagLength)
	body, err := json.Marshal(map[string][]string{"interestTags": boundaryTags})
	if err != nil {
		t.Fatal(err)
	}
	response = memberInterestsRequest(router, http.MethodPut, string(body), access)
	if response.Code != http.StatusOK || service.writes != 3 || len(service.tags) != accounts.MaxInterestTags ||
		service.tags[0] != boundaryTags[0] {
		t.Fatalf("contract boundary status=%d writes=%d body=%s", response.Code, service.writes, response.Body.String())
	}
}

func TestMemberInterestsHTTPRequiresEligibleMember(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name       string
		actor      accounts.Authority
		token      bool
		wantStatus int
		problem    string
	}{
		{name: "missing bearer", wantStatus: http.StatusUnauthorized, problem: "invalid-access-token"},
		{name: "business role", actor: accounts.Authority{AccountID: "business-id", Role: accounts.RoleBusiness, Status: accounts.StatusActive, AuthVersion: 1}, token: true, wantStatus: http.StatusForbidden, problem: "access-denied"},
		{name: "administrator role", actor: accounts.Authority{AccountID: "admin-id", Role: accounts.RoleAdmin, Status: accounts.StatusActive, AuthVersion: 1}, token: true, wantStatus: http.StatusForbidden, problem: "access-denied"},
		{name: "pending member", actor: accounts.Authority{AccountID: "pending-id", Role: accounts.RoleMember, Status: accounts.StatusPendingActivation, AuthVersion: 1}, token: true, wantStatus: http.StatusForbidden, problem: "access-denied"},
		{name: "suspended member", actor: accounts.Authority{AccountID: "suspended-id", Role: accounts.RoleMember, Status: accounts.StatusSuspended, AuthVersion: 1}, token: true, wantStatus: http.StatusForbidden, problem: "access-denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &memberInterestsHTTPStub{}
			router, tokens := memberInterestsTestRouter(service, test.actor)
			access := ""
			if test.token {
				access = memberInterestsToken(t, tokens, test.actor.AccountID, test.actor.AuthVersion)
			}
			response := memberInterestsRequest(router, http.MethodGet, "", access)
			if response.Code != test.wantStatus || !strings.Contains(response.Body.String(), "urn:tripmind:problem:"+test.problem) ||
				response.Header().Get("Cache-Control") != "no-store" || service.reads != 0 {
				t.Fatalf("status=%d body=%s reads=%d", response.Code, response.Body.String(), service.reads)
			}
		})
	}
}

func TestMemberInterestsHTTPRejectsInvalidInputWithoutWriting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &memberInterestsHTTPStub{tags: []string{"architecture"}}
	router, tokens := memberInterestsTestRouter(service, accounts.Authority{
		AccountID: "member-id", Role: accounts.RoleMember, Status: accounts.StatusActive, AuthVersion: 1,
	})
	access := memberInterestsToken(t, tokens, "member-id", 1)
	longTag := strings.Repeat("x", 65)
	tooMany := make([]string, accounts.MaxInterestTags+1)
	for i := range tooMany {
		tooMany[i] = "tag-" + string(rune('a'+i))
	}
	tooManyJSON, err := json.Marshal(map[string][]string{"interestTags": tooMany})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		body string
	}{
		{name: "missing", body: `{}`},
		{name: "null", body: `{"interestTags":null}`},
		{name: "wrong list type", body: `{"interestTags":"architecture"}`},
		{name: "wrong element type", body: `{"interestTags":[7]}`},
		{name: "blank tag", body: `{"interestTags":[" \t"]}`},
		{name: "overlong tag", body: `{"interestTags":["` + longTag + `"]}`},
		{name: "duplicate tags", body: `{"interestTags":["architecture","architecture"]}`},
		{name: "too many tags", body: string(tooManyJSON)},
		{name: "attempted account override", body: `{"accountId":"other-account","interestTags":["street food"]}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := memberInterestsRequest(router, http.MethodPut, test.body, access)
			if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "urn:tripmind:problem:invalid-input") ||
				service.writes != 0 || !reflectStrings(service.tags, []string{"architecture"}) {
				t.Fatalf("status=%d body=%s writes=%d tags=%#v", response.Code, response.Body.String(), service.writes, service.tags)
			}
		})
	}
}

func TestMemberInterestsHTTPRejectsMalformedAndUnsupportedRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &memberInterestsHTTPStub{}
	router, tokens := memberInterestsTestRouter(service, accounts.Authority{
		AccountID: "member-id", Role: accounts.RoleMember, Status: accounts.StatusActive, AuthVersion: 1,
	})
	access := memberInterestsToken(t, tokens, "member-id", 1)
	for _, test := range []struct {
		name        string
		contentType string
		body        string
		status      int
		problem     string
	}{
		{name: "unsupported media type", contentType: "text/plain", body: `{}`, status: http.StatusUnsupportedMediaType, problem: "unsupported-media-type"},
		{name: "malformed JSON", contentType: "application/json", body: `{"interestTags":`, status: http.StatusBadRequest, problem: "invalid-json"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPut, memberInterestsPath, strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			request.Header.Set("Authorization", "Bearer "+access)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || !strings.Contains(response.Body.String(), "urn:tripmind:problem:"+test.problem) ||
				service.writes != 0 || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d body=%s writes=%d", response.Code, response.Body.String(), service.writes)
			}
		})
	}
}

func memberInterestsTestRouter(service MemberInterestService, actor accounts.Authority) (*gin.Engine, accounts.AccessTokens) {
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x53}, 32))
	router := httpapi.NewRouter("")
	registerMemberInterests(router, accounts.Authorization{Tokens: tokens, Store: memberInterestsAuthorityStub{actor: actor}}, service)
	return router, tokens
}

func memberInterestsToken(t *testing.T, tokens accounts.AccessTokens, accountID string, version int64) string {
	t.Helper()
	raw, err := tokens.Issue(accountID, version, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func memberInterestsRequest(router http.Handler, method, body, access string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, memberInterestsPath, strings.NewReader(body))
	if method == http.MethodPut {
		request.Header.Set("Content-Type", "application/json")
	}
	if access != "" {
		request.Header.Set("Authorization", "Bearer "+access)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

type memberInterestsAuthorityStub struct{ actor accounts.Authority }

func (s memberInterestsAuthorityStub) FindCurrentAuthority(context.Context, string) (accounts.Authority, error) {
	return s.actor, nil
}

type memberInterestsHTTPStub struct {
	tags   []string
	reads  int
	writes int
}

func (s *memberInterestsHTTPStub) Get(_ context.Context, _ accounts.Authority) ([]string, error) {
	s.reads++
	return s.tags, nil
}

func (s *memberInterestsHTTPStub) Replace(_ context.Context, _ accounts.Authority, tags []string) ([]string, error) {
	s.writes++
	s.tags = append([]string(nil), tags...)
	return s.tags, nil
}

func reflectStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
