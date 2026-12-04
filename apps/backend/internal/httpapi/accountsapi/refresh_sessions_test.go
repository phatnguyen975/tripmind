package accountsapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func TestRefreshSessionsHTTPReturnsSessionAndScopedCookie(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	store := &httpRefreshStoreStub{
		account:   accounts.SessionAccount{ID: "account-1", Role: "member", DisplayName: "Member", Email: "member@example.test"},
		version:   2,
		expiresAt: time.Now().Add(6 * 24 * time.Hour),
	}
	router := httpapi.NewRouter(origin)
	registerRefreshSessions(router, origin, accounts.RefreshSessions{
		Store: store, Tokens: accounts.NewAccessTokens([]byte(strings.Repeat("k", 32))),
	})
	request := httptest.NewRequest(http.MethodPost, sessionPath+"/renewal", nil)
	request.Header.Set("Origin", origin)
	request.AddCookie(&http.Cookie{Name: refreshCookie, Value: "old-refresh-token"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("renewal response status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("renewal returned %d cookies, want one", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != refreshCookie || cookie.Value == "old-refresh-token" || cookie.Path != sessionPath ||
		!cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge <= 0 {
		t.Fatalf("renewal cookie = %#v", cookie)
	}
	if store.rotations != 1 {
		t.Fatalf("refresh store rotations = %d, want one", store.rotations)
	}
	var payload struct {
		Outcome     string `json:"outcome"`
		AccessToken string `json:"accessToken"`
		ExpiresIn   int    `json:"expiresIn"`
		Account     struct {
			ID    string `json:"id"`
			Role  string `json:"role"`
			Email string `json:"email"`
		} `json:"account"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Outcome != "signedIn" || payload.AccessToken == "" || payload.ExpiresIn != 600 ||
		payload.Account.ID != "account-1" || payload.Account.Role != "member" || payload.Account.Email != "member@example.test" {
		t.Fatalf("renewal payload = %#v", payload)
	}
}

func TestRefreshSessionsHTTPRejectsRenewalAndClearsCookieOnSignOut(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	store := &httpRefreshStoreStub{rotateErr: accounts.ErrRenewalRejected}
	router := httpapi.NewRouter(origin)
	registerRefreshSessions(router, origin, accounts.RefreshSessions{Store: store})

	request := httptest.NewRequest(http.MethodPost, sessionPath+"/renewal", nil)
	request.Header.Set("Origin", origin)
	request.AddCookie(&http.Cookie{Name: refreshCookie, Value: "invalid-refresh-token"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || response.Header().Get("Set-Cookie") != "" ||
		response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), "urn:tripmind:problem:renewal-rejected") {
		t.Fatalf("rejected renewal status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}

	request = httptest.NewRequest(http.MethodDelete, sessionPath, nil)
	request.Header.Set("Origin", origin)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("sign-out response status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != refreshCookie || cookies[0].Path != sessionPath || cookies[0].MaxAge != -1 ||
		!cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("sign-out cookie = %#v", cookies)
	}
	if store.revocations != 0 {
		t.Fatal("sign-out without a cookie should not call the refresh store")
	}
}

func TestRefreshSessionsHTTPRejectsUntrustedOriginBeforeRenewal(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	store := &httpRefreshStoreStub{}
	router := httpapi.NewRouter(origin)
	registerRefreshSessions(router, origin, accounts.RefreshSessions{Store: store})
	request := httptest.NewRequest(http.MethodPost, sessionPath+"/renewal", nil)
	request.AddCookie(&http.Cookie{Name: refreshCookie, Value: "refresh-token"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden || store.rotations != 0 || response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("untrusted-origin response status=%d headers=%v body=%s rotations=%d", response.Code, response.Header(), response.Body.String(), store.rotations)
	}
}

func TestRefreshSessionsHTTPHidesStoreFailures(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	privateDetail := errors.New("private database connection detail")
	for _, test := range []struct {
		name   string
		method string
		path   string
	}{
		{name: "renewal", method: http.MethodPost, path: sessionPath + "/renewal"},
		{name: "sign-out", method: http.MethodDelete, path: sessionPath},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &httpRefreshStoreStub{rotateErr: privateDetail, revokeErr: privateDetail}
			router := httpapi.NewRouter(origin)
			registerRefreshSessions(router, origin, accounts.RefreshSessions{Store: store})
			request := httptest.NewRequest(test.method, test.path, nil)
			request.Header.Set("Origin", origin)
			request.AddCookie(&http.Cookie{Name: refreshCookie, Value: "refresh-token"})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != http.StatusInternalServerError || response.Header().Get("Set-Cookie") != "" ||
				strings.Contains(response.Body.String(), "private database connection detail") ||
				!strings.Contains(response.Body.String(), "urn:tripmind:problem:internal-error") {
				t.Fatalf("internal failure response status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
			}
		})
	}
}

func TestRefreshSessionsHTTPRateLimitsRenewalAttemptsFromOnePeer(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	store := &httpRefreshStoreStub{rotateErr: accounts.ErrRenewalRejected}
	router := httpapi.NewRouter(origin)
	registerRefreshSessions(router, origin, accounts.RefreshSessions{Store: store})

	send := func() *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, sessionPath+"/renewal", nil)
		request.Header.Set("Origin", origin)
		request.AddCookie(&http.Cookie{Name: refreshCookie, Value: "invalid-refresh-token"})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	for attempt := 0; attempt < 30; attempt++ {
		if response := send(); response.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", attempt+1, response.Code)
		}
	}
	response := send()
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "" ||
		!strings.Contains(response.Body.String(), "urn:tripmind:problem:rate-limited") || store.rotations != 30 {
		t.Fatalf("throttled response status=%d headers=%v body=%s store rotations=%d", response.Code, response.Header(), response.Body.String(), store.rotations)
	}
}

type httpRefreshStoreStub struct {
	account     accounts.SessionAccount
	version     int64
	expiresAt   time.Time
	rotateErr   error
	revokeErr   error
	rotations   int
	revocations int
}

func (s *httpRefreshStoreStub) RotateRefresh(context.Context, [32]byte, [32]byte, time.Time) (accounts.SessionAccount, int64, time.Time, error) {
	s.rotations++
	return s.account, s.version, s.expiresAt, s.rotateErr
}

func (s *httpRefreshStoreStub) RevokeRefresh(context.Context, [32]byte, time.Time) error {
	s.revocations++
	return s.revokeErr
}
