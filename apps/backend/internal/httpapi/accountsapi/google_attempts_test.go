package accountsapi

import (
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
)

type googleAttemptPreparerStub struct {
	result accounts.GoogleAttemptResult
	err    error
	calls  int
}

func (s *googleAttemptPreparerStub) Prepare(context.Context, time.Time) (accounts.GoogleAttemptResult, error) {
	s.calls++
	return s.result, s.err
}

func TestGoogleAttemptsHTTPIssuesNonceBoundAttempt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &googleAttemptPreparerStub{result: accounts.GoogleAttemptResult{
		AttemptRef: "synthetic-attempt", Nonce: "synthetic-nonce",
		ExpiresAt: time.Date(2030, 8, 9, 10, 11, 12, 0, time.UTC),
	}}
	router := httpapi.NewRouter("https://app.example.test")
	aux := Services{GoogleAttempts: service}
	registerGoogleAttempts(router, "https://app.example.test", aux.GoogleAttempts)
	request := httptest.NewRequest(http.MethodPost, googleAttemptsPath, nil)
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	for _, want := range []string{`"attemptRef":"synthetic-attempt"`, `"nonce":"synthetic-nonce"`, `"expiresAt":"2030-08-09T10:11:12Z"`} {
		if !strings.Contains(response.Body.String(), want) {
			t.Fatalf("body = %s, want %s", response.Body.String(), want)
		}
	}
	if response.Header().Get("Cache-Control") != "no-store" || len(response.Result().Cookies()) != 0 {
		t.Fatalf("response headers = %v, cookies = %v", response.Header(), response.Result().Cookies())
	}
	if service.calls != 1 {
		t.Fatalf("prepare calls = %d", service.calls)
	}
}

func TestGoogleAttemptsHTTPRejectsUntrustedOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, origin := range []string{"", "https://attacker.example.test"} {
		service := &googleAttemptPreparerStub{}
		router := httpapi.NewRouter("https://app.example.test")
		registerGoogleAttempts(router, "https://app.example.test", service)
		request := httptest.NewRequest(http.MethodPost, googleAttemptsPath, nil)
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "origin-not-allowed") {
			t.Fatalf("origin %q response = (%d, %s)", origin, response.Code, response.Body.String())
		}
		if service.calls != 0 {
			t.Fatalf("origin %q reached the operation", origin)
		}
	}
}

func TestGoogleAttemptsHTTPReturnsSafeInternalFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &googleAttemptPreparerStub{err: errors.New("storage unavailable")}
	router := httpapi.NewRouter("https://app.example.test")
	registerGoogleAttempts(router, "https://app.example.test", service)
	request := httptest.NewRequest(http.MethodPost, googleAttemptsPath, nil)
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), "internal-error") ||
		strings.Contains(response.Body.String(), "storage unavailable") {
		t.Fatalf("response = (%d, %s)", response.Code, response.Body.String())
	}
}
