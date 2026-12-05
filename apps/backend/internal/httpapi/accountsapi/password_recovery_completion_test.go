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

func TestPasswordRecoveryCompletionHTTPReturnsNoContentWithoutSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &passwordRecoveryCompleterStub{}
	router := httpapi.NewRouter("")
	registerPasswordRecoveryCompletion(router, service)
	response := passwordRecoveryCompletionHTTP(router, `{"resetToken":"synthetic-token","newPassword":"Replacement1!"}`)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("status=%d headers=%v body=%q", response.Code, response.Header(), response.Body.String())
	}
	if service.calls != 1 || service.token != "synthetic-token" || service.password != "Replacement1!" {
		t.Fatalf("service handoff = %#v", service)
	}
}

func TestPasswordRecoveryCompletionHTTPKeepsInvalidPasswordCorrectable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &passwordRecoveryCompleterStub{}
	router := httpapi.NewRouter("")
	registerPasswordRecoveryCompletion(router, service)
	response := passwordRecoveryCompletionHTTP(router, `{"resetToken":"synthetic-token","newPassword":"NoDigits!"}`)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"pointer":"/newPassword"`) || !strings.Contains(response.Body.String(), `"code":"weakPassword"`) || service.calls != 0 {
		t.Fatalf("status=%d body=%s calls=%d", response.Code, response.Body.String(), service.calls)
	}
}

func TestPasswordRecoveryCompletionHTTPMapsRejectionAndInternalErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name    string
		err     error
		status  int
		problem string
	}{
		{name: "unusable link", err: accounts.ErrPasswordRecoveryRejected, status: http.StatusUnprocessableEntity, problem: "recovery-rejected"},
		{name: "storage failure", err: errors.New("database unavailable"), status: http.StatusInternalServerError, problem: "internal-error"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &passwordRecoveryCompleterStub{err: test.err}
			router := httpapi.NewRouter("")
			registerPasswordRecoveryCompletion(router, service)
			response := passwordRecoveryCompletionHTTP(router, `{"resetToken":"synthetic-token","newPassword":"Replacement1!"}`)
			if response.Code != test.status || !strings.Contains(response.Body.String(), "urn:tripmind:problem:"+test.problem) || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
			}
		})
	}
}

func passwordRecoveryCompletionHTTP(router http.Handler, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, passwordRecoveryCompletionPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

type passwordRecoveryCompleterStub struct {
	calls    int
	token    string
	password string
	err      error
}

func (s *passwordRecoveryCompleterStub) Complete(_ context.Context, token, password string, _ time.Time) error {
	s.calls++
	s.token, s.password = token, password
	return s.err
}
