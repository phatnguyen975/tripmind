package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
)

// Publishing depends on account sessions, so it is registered exactly when the
// account settings are, and no setting of its own enables it.
func TestRegisterPublishingExposesTheMomentRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPublishing(router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))})
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/moments", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("signed-out POST /moments = %d, Cache-Control %q; want 401 from the registered route", response.Code, response.Header().Get("Cache-Control"))
	}
}

// The edit route authenticates before it reads anything, so a bare 404 from the
// router cannot pass.
func TestRegisterPublishingExposesTheEditRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPublishing(router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))})
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/moments/5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("signed-out PUT /moments/{postId} = %d, Cache-Control %q; want 401 from the registered route", response.Code, response.Header().Get("Cache-Control"))
	}
}

// The withdraw route authenticates before it reads anything, so a bare 404 from
// the router cannot pass.
func TestRegisterPublishingExposesTheWithdrawRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPublishing(router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/moments/5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24", nil))
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("signed-out DELETE /moments/{postId} = %d, Cache-Control %q; want 401 from the registered route", response.Code, response.Header().Get("Cache-Control"))
	}
}

// A malformed identifier is answered by the registered route as an unavailable
// post, before any store is read, so a bare 404 from the router cannot pass.
func TestRegisterPublishingExposesThePostRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPublishing(router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/posts/not-a-uuid", nil))
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), "urn:tripmind:problem:post-not-found") ||
		response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("GET /posts/not-a-uuid = %d, Cache-Control %q, body %q; want the post-not-found problem from the registered route",
			response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
}

// The feed rejects a page size outside its range before any store is read, so a
// bare 404 from the router cannot pass.
func TestRegisterPublishingExposesTheFeedRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPublishing(router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/posts?limit=0", nil))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "urn:tripmind:problem:invalid-post-list-query") ||
		response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("GET /posts?limit=0 = %d, Cache-Control %q, body %q; want the invalid-post-list-query problem from the registered route",
			response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
}

func TestNewHandlerWithoutDatabaseLeavesPublishingAbsent(t *testing.T) {
	handler, closeHandler, err := NewHandler(t.Context(), settings(accountSettingsValues()), "https://tripmind.example.test")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/moments", strings.NewReader(`{}`)))
	if response.Code != http.StatusNotFound {
		t.Fatalf("POST /moments without a database = %d, want 404", response.Code)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/moments/5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24", strings.NewReader(`{}`)))
	if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "invalid-access-token") {
		t.Fatalf("PUT /moments/{postId} without a database = %d %q, want the router's own 404", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/moments/5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24", nil))
	if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "invalid-access-token") {
		t.Fatalf("DELETE /moments/{postId} without a database = %d %q, want the router's own 404", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/posts?limit=0", nil))
	if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "invalid-post-list-query") {
		t.Fatalf("GET /posts without a database = %d %q, want the router's own 404", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/posts/5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24", nil))
	if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "post-not-found") {
		t.Fatalf("GET /posts/{postId} without a database = %d %q, want the router's own 404", response.Code, response.Body.String())
	}
}
