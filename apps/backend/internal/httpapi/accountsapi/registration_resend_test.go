package accountsapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func TestRegistrationResendHTTPReturnsPendingAcknowledgementAndThrottle(t *testing.T) {
	for _, test := range []struct {
		name       string
		err        error
		status     int
		retryAfter string
	}{
		{name: "accepted", status: http.StatusAccepted},
		{name: "throttled", err: &accounts.RegistrationRateLimitError{RetryAfter: 61 * time.Second}, status: http.StatusTooManyRequests, retryAfter: "61"},
		{name: "internal failure is hidden", err: errors.New("database connection details"), status: http.StatusInternalServerError},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &registrationResenderStub{
				err: test.err,
				result: accounts.RegistrationResult{
					Outcome: "verificationRequired", RegistrationRef: "reference", Delivery: "queued",
				},
			}
			router := httpapi.NewRouter("")
			registerRegistrationResend(router, service)
			request := httptest.NewRequest(http.MethodPost, registrationResendPath, strings.NewReader(`{"registrationRef":"reference"}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Retry-After") != test.retryAfter {
				t.Fatalf("response=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
			}
			if service.calls != 1 || service.reference != "reference" {
				t.Fatalf("service handoff = (%d calls, %q reference), want one call with the parsed reference", service.calls, service.reference)
			}
			if strings.Contains(response.Body.String(), "database connection details") {
				t.Fatalf("internal failure details leaked: %s", response.Body.String())
			}
		})
	}
}

func TestRegistrationResendHTTPValidatesJSONObjectAndReferenceLength(t *testing.T) {
	validAtLimit := `{"registrationRef":"` + strings.Repeat("é", 512) + `"}`
	invalidAboveLimit := `{"registrationRef":"` + strings.Repeat("é", 513) + `"}`
	for _, test := range []struct {
		name        string
		body        string
		status      int
		wantCalls   int
		wantPointer string
	}{
		{name: "non-object JSON is a field error", body: `[]`, status: http.StatusUnprocessableEntity, wantPointer: `"pointer":""`},
		{name: "Unicode reference at schema limit", body: validAtLimit, status: http.StatusAccepted, wantCalls: 1},
		{name: "Unicode reference above schema limit", body: invalidAboveLimit, status: http.StatusUnprocessableEntity, wantPointer: `"pointer":"/registrationRef"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &registrationResenderStub{result: accounts.RegistrationResult{Outcome: "verificationRequired"}}
			router := httpapi.NewRouter("")
			registerRegistrationResend(router, service)
			request := httptest.NewRequest(http.MethodPost, registrationResendPath, strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
			if service.calls != test.wantCalls {
				t.Fatalf("service calls = %d, want %d", service.calls, test.wantCalls)
			}
			if test.wantPointer != "" && (!strings.Contains(response.Body.String(), test.wantPointer) || !strings.Contains(response.Body.String(), `"code":"invalid"`)) {
				t.Fatalf("response %s does not contain invalid field issue at %s", response.Body.String(), test.wantPointer)
			}
		})
	}
}

type registrationResenderStub struct {
	result    accounts.RegistrationResult
	err       error
	calls     int
	reference string
}

func (s *registrationResenderStub) Resend(_ context.Context, reference string, _ time.Time) (accounts.RegistrationResult, error) {
	s.calls++
	s.reference = reference
	return s.result, s.err
}
