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

func TestPasswordRecoveryRequestHTTPReturnsUniformNoStoreAcknowledgement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &passwordRecoveryRequesterStub{result: accounts.PasswordRecoveryRequestResult{DeliveryFailed: true}}
	router := httpapi.NewRouter("")
	registerPasswordRecoveryRequest(router, service)

	responses := []string{
		passwordRecoveryRequestHTTP(router, `{"email":"member@example.test"}`).Body.String(),
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, passwordRecoveryRequestPath, strings.NewReader(`{"email":"unknown@example.test"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	responses = append(responses, response.Body.String())
	if response.Code != http.StatusAccepted || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d cache-control=%q body=%s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}
	if strings.Contains(response.Body.String(), "Delivery") || strings.Contains(response.Body.String(), "member@example.test") || strings.Contains(response.Body.String(), "unknown@example.test") {
		t.Fatalf("response disclosed delivery or account details: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"outcome":"accepted"`) || responses[0] != response.Body.String() {
		t.Fatalf("acknowledgements differ: %q vs %q", responses[0], response.Body.String())
	}
	if service.calls != 2 || service.emails[0] != "member@example.test" || service.emails[1] != "unknown@example.test" {
		t.Fatalf("service calls=%d emails=%#v", service.calls, service.emails)
	}
}

func TestPasswordRecoveryRequestHTTPValidatesEmailAndTransport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name        string
		body        string
		contentType string
		status      int
		problem     string
	}{
		{name: "invalid email", body: `{"email":"not-an-email"}`, contentType: "application/json", status: http.StatusUnprocessableEntity, problem: "invalid-input"},
		{name: "missing media type", body: `{"email":"member@example.test"}`, status: http.StatusUnsupportedMediaType, problem: "unsupported-media-type"},
		{name: "malformed JSON", body: `{"email":`, contentType: "application/json", status: http.StatusBadRequest, problem: "invalid-json"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &passwordRecoveryRequesterStub{}
			router := httpapi.NewRouter("")
			registerPasswordRecoveryRequest(router, service)
			request := httptest.NewRequest(http.MethodPost, passwordRecoveryRequestPath, strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || !strings.Contains(response.Body.String(), "urn:tripmind:problem:"+test.problem) || service.calls != 0 {
				t.Fatalf("status=%d body=%s calls=%d", response.Code, response.Body.String(), service.calls)
			}
		})
	}
}

func TestPasswordRecoveryRequestHTTPMapsInternalFailureAndLimitsPeer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &passwordRecoveryRequesterStub{err: errors.New("database unavailable")}
	router := httpapi.NewRouter("")
	registerPasswordRecoveryRequest(router, service)
	failed := passwordRecoveryRequestHTTP(router, `{"email":"member@example.test"}`)
	if failed.Code != http.StatusInternalServerError || !strings.Contains(failed.Body.String(), "urn:tripmind:problem:internal-error") {
		t.Fatalf("internal failure status=%d body=%s", failed.Code, failed.Body.String())
	}

	service.err = nil
	limitedRouter := httpapi.NewRouter("")
	registerPasswordRecoveryRequest(limitedRouter, service)
	for range 10 {
		if response := passwordRecoveryRequestHTTP(limitedRouter, `{"email":"member@example.test"}`); response.Code != http.StatusAccepted {
			t.Fatalf("request before limit returned %d", response.Code)
		}
	}
	response := passwordRecoveryRequestHTTP(limitedRouter, `{"email":"member@example.test"}`)
	if response.Code != http.StatusTooManyRequests || !strings.Contains(response.Body.String(), "urn:tripmind:problem:rate-limited") || response.Header().Get("Retry-After") == "" {
		t.Fatalf("limited response status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
}

func passwordRecoveryRequestHTTP(router http.Handler, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, passwordRecoveryRequestPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

type passwordRecoveryRequesterStub struct {
	result accounts.PasswordRecoveryRequestResult
	err    error
	calls  int
	emails []string
}

func (s *passwordRecoveryRequesterStub) Request(_ context.Context, email string, _ time.Time) (accounts.PasswordRecoveryRequestResult, error) {
	s.calls++
	s.emails = append(s.emails, email)
	return s.result, s.err
}
