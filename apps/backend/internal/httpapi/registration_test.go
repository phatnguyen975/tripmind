package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func TestRegistrationHTTPAcceptsJSONAndReturnsPendingPayloadWithoutSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &registrationStarterStub{result: accounts.RegistrationResult{
		Outcome: "verificationRequired", RegistrationRef: "synthetic-reference", Delivery: "queued",
		ExpiresAt:         time.Date(2030, 1, 1, 0, 10, 0, 0, time.UTC),
		ResendAvailableAt: time.Date(2030, 1, 1, 0, 1, 0, 0, time.UTC),
	}}
	router := NewRouter("")
	RegisterRegistration(router, service)
	response := registrationRequest(router, `{"displayName":"Member","email":"Member@Example.Test","password":"Example1!"}`, "application/json; charset=utf-8")
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if response.Header().Get("Set-Cookie") != "" {
		t.Errorf("pending registration set a session cookie: %q", response.Header().Get("Set-Cookie"))
	}
	for _, expected := range []string{`"outcome":"verificationRequired"`, `"registrationRef":"synthetic-reference"`, `"delivery":"queued"`, `"expiresAt":`, `"resendAvailableAt":`} {
		if !strings.Contains(response.Body.String(), expected) {
			t.Errorf("response %q does not contain %q", response.Body.String(), expected)
		}
	}
	if strings.Contains(response.Body.String(), "Example1!") || service.calls != 1 || service.input.Password != "Example1!" {
		t.Errorf("password response/service handoff unexpected: body=%s calls=%d input=%#v", response.Body.String(), service.calls, service.input)
	}
}

func TestRegistrationHTTPRejectsTransportErrorsBeforeCallingService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name        string
		body        string
		contentType string
		status      int
		problem     string
	}{
		{"missing media type", `{"displayName":"Member"}`, "", http.StatusUnsupportedMediaType, "unsupported-media-type"},
		{"other media type", `{"displayName":"Member"}`, "text/plain", http.StatusUnsupportedMediaType, "unsupported-media-type"},
		{"malformed JSON", `{"displayName":`, "application/json", http.StatusBadRequest, "invalid-json"},
		{"trailing JSON", `{} {}`, "application/json", http.StatusBadRequest, "invalid-json"},
		{"oversized JSON", `{"displayName":"` + strings.Repeat("a", accountRequestBodyLimit) + `"}`, "application/json", http.StatusBadRequest, "invalid-json"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &registrationStarterStub{}
			router := NewRouter("")
			RegisterRegistration(router, service)
			response := registrationRequest(router, test.body, test.contentType)
			if response.Code != test.status || !strings.Contains(response.Body.String(), "urn:tripmind:problem:"+test.problem) {
				t.Fatalf("response = (%d, %s), want %d/%s", response.Code, response.Body.String(), test.status, test.problem)
			}
			if service.calls != 0 {
				t.Fatalf("service called %d times for invalid transport", service.calls)
			}
		})
	}
}

func TestRegistrationHTTPReportsAllIndependentFieldErrorsAndUnknownPrivilegeFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &registrationStarterStub{}
	router := NewRouter("")
	RegisterRegistration(router, service)
	name := strings.Repeat("n", accounts.RegistrationNameMaxLength+1)
	response := registrationRequest(router, `{"displayName":"`+name+`","email":"invalid","password":"weak","role":"admin","x/y~":"value"}`, "application/json")
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	for _, expected := range []string{`"pointer":"/displayName","code":"tooLong"`, `"pointer":"/email","code":"invalid"`, `"pointer":"/password","code":"weakPassword"`, `"pointer":"/role","code":"invalid"`, `"pointer":"/x~1y~0","code":"invalid"`} {
		if !strings.Contains(response.Body.String(), expected) {
			t.Errorf("field errors %s do not contain %s", response.Body.String(), expected)
		}
	}
	if service.calls != 0 || response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("invalid input reached service or set cookie: calls=%d cookie=%q", service.calls, response.Header().Get("Set-Cookie"))
	}
}

func TestRegistrationHTTPReportsMissingAndWrongTypedFieldsTogether(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &registrationStarterStub{}
	router := NewRouter("")
	RegisterRegistration(router, service)
	response := registrationRequest(router, `{"displayName":null,"email":42,"password":false}`, "application/json")
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	for _, expected := range []string{`"pointer":"/displayName","code":"invalid"`, `"pointer":"/email","code":"invalid"`, `"pointer":"/password","code":"invalid"`} {
		if !strings.Contains(response.Body.String(), expected) {
			t.Errorf("field errors %s do not contain %s", response.Body.String(), expected)
		}
	}
	if service.calls != 0 {
		t.Fatalf("service called %d times for wrong-typed fields", service.calls)
	}
}

func TestRegistrationHTTPEnforcesFieldLengthBoundariesAndNonObjectShape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name     string
		body     string
		expected []string
	}{
		{
			name:     "email and password exceed limits",
			body:     `{"displayName":"Member","email":"` + strings.Repeat("a", accounts.RegistrationEmailMaxLength+1) + `","password":"` + strings.Repeat("A", 128) + `a1!"}`,
			expected: []string{`"pointer":"/email","code":"tooLong"`, `"pointer":"/password","code":"tooLong"`},
		},
		{
			name:     "top level array",
			body:     `[]`,
			expected: []string{`"pointer":"","code":"invalid"`, `"pointer":"/displayName","code":"required"`, `"pointer":"/email","code":"required"`, `"pointer":"/password","code":"required"`},
		},
		{
			name:     "blank name is invalid",
			body:     `{"displayName":"   ","email":"bad","password":"Abcd1!x"}`,
			expected: []string{`"pointer":"/displayName","code":"invalid"`, `"pointer":"/email","code":"invalid"`, `"pointer":"/password","code":"weakPassword"`},
		},
		{
			name:     "missing fields",
			body:     `{}`,
			expected: []string{`"pointer":"/displayName","code":"required"`, `"pointer":"/email","code":"required"`, `"pointer":"/password","code":"required"`},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &registrationStarterStub{}
			router := NewRouter("")
			RegisterRegistration(router, service)
			response := registrationRequest(router, test.body, "application/json")
			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
			}
			for _, expected := range test.expected {
				if !strings.Contains(response.Body.String(), expected) {
					t.Errorf("field errors %s do not contain %s", response.Body.String(), expected)
				}
			}
			if service.calls != 0 {
				t.Fatalf("service called for invalid field set")
			}
		})
	}
}

func TestRegistrationHTTPCountsDisplayNameUnicodeCharacters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name       string
		length     int
		wantStatus int
	}{
		{name: "at limit", length: accounts.RegistrationNameMaxLength, wantStatus: http.StatusAccepted},
		{name: "over limit", length: accounts.RegistrationNameMaxLength + 1, wantStatus: http.StatusUnprocessableEntity},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &registrationStarterStub{result: accounts.RegistrationResult{Outcome: "verificationRequired"}}
			router := NewRouter("")
			RegisterRegistration(router, service)
			name := strings.Repeat("界", test.length)
			body := `{"displayName":"` + name + `","email":"member@example.test","password":"Example1!"}`
			response := registrationRequest(router, body, "application/json")
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.wantStatus, response.Body.String())
			}
			if test.wantStatus == http.StatusAccepted && (service.calls != 1 || service.input.DisplayName != name) {
				t.Fatalf("accepted Unicode name changed or was not sent to service: calls=%d name length=%d", service.calls, utf8.RuneCountInString(service.input.DisplayName))
			}
			if test.wantStatus != http.StatusAccepted && (service.calls != 0 || !strings.Contains(response.Body.String(), `"pointer":"/displayName","code":"tooLong"`)) {
				t.Fatalf("over-limit Unicode name reached service or lacked field error: calls=%d body=%s", service.calls, response.Body.String())
			}
		})
	}
}

func TestRegistrationHTTPReturnsFieldErrorsInDeterministicOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter("")
	RegisterRegistration(router, &registrationStarterStub{})
	response := registrationRequest(router,
		`{"z":true,"displayName":null,"x/y~":true,"email":42,"a":false,"password":false}`,
		"application/json")
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var problem struct {
		Errors []struct {
			Pointer string `json:"pointer"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem response: %v", err)
	}
	want := []string{"/displayName", "/email", "/password", "/a", "/x~1y~0", "/z"}
	if len(problem.Errors) != len(want) {
		t.Fatalf("field errors = %#v, want %v", problem.Errors, want)
	}
	for i, pointer := range want {
		if problem.Errors[i].Pointer != pointer {
			t.Errorf("field error %d pointer = %q, want %q", i, problem.Errors[i].Pointer, pointer)
		}
	}
}

func TestRegistrationHTTPMapsOwnershipConflictAndHidesInternalErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name       string
		err        error
		status     int
		problem    string
		mustHide   string
		retryAfter string
	}{
		{"generic ownership conflict", accounts.ErrRegistrationUnavailable, http.StatusConflict, "registration-unavailable", "member@example.test", ""},
		{"internal storage failure", errors.New("database secret details"), http.StatusInternalServerError, "internal-error", "database secret details", ""},
		{"registration throttle", &accounts.RegistrationRateLimitError{RetryAfter: 5 * time.Second}, http.StatusTooManyRequests, "rate-limited", "member@example.test", "5"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &registrationStarterStub{err: test.err}
			router := NewRouter("")
			RegisterRegistration(router, service)
			response := registrationRequest(router, `{"displayName":"Member","email":"member@example.test","password":"Example1!"}`, "application/json")
			if response.Code != test.status || !strings.Contains(response.Body.String(), "urn:tripmind:problem:"+test.problem) {
				t.Fatalf("response = (%d, %s), want %d/%s", response.Code, response.Body.String(), test.status, test.problem)
			}
			if strings.Contains(response.Body.String(), test.mustHide) || response.Header().Get("Set-Cookie") != "" || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("response disclosed private details or omitted no-store: %s headers=%v", response.Body.String(), response.Header())
			}
			if test.retryAfter != "" && response.Header().Get("Retry-After") != test.retryAfter {
				t.Errorf("Retry-After = %q, want %q", response.Header().Get("Retry-After"), test.retryAfter)
			}
		})
	}
}

func TestRegistrationResendHTTPReturnsPendingAcknowledgementAndThrottle(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		want  int
		retry string
	}{{"accepted", nil, http.StatusAccepted, ""}, {"throttled", &accounts.RegistrationRateLimitError{RetryAfter: 61 * time.Second}, http.StatusTooManyRequests, "61"}} {
		t.Run(tc.name, func(t *testing.T) {
			service := &registrationResenderStub{err: tc.err, result: accounts.RegistrationResult{Outcome: "verificationRequired", RegistrationRef: "reference", Delivery: "queued"}}
			router := NewRouter("")
			RegisterRegistrationResend(router, service)
			request := httptest.NewRequest(http.MethodPost, "/accounts/registrations/resend", strings.NewReader(`{"registrationRef":"reference"}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tc.want || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Retry-After") != tc.retry {
				t.Fatalf("response=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
			}
		})
	}
}

func registrationRequest(router http.Handler, body, contentType string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, registrationPath, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

type registrationStarterStub struct {
	result accounts.RegistrationResult
	err    error
	calls  int
	input  accounts.RegistrationInput
}

type registrationResenderStub struct {
	result accounts.RegistrationResult
	err    error
}

func (s *registrationResenderStub) Resend(context.Context, string, time.Time) (accounts.RegistrationResult, error) {
	return s.result, s.err
}

func (s *registrationStarterStub) Start(_ context.Context, input accounts.RegistrationInput, _ time.Time) (accounts.RegistrationResult, error) {
	s.calls++
	s.input = input
	return s.result, s.err
}
