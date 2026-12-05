package accountsapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

func TestRegistrationVerificationHTTPReturnsSessionAndScopedRefreshCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	session := accounts.Session{
		Account:          accounts.SessionAccount{ID: "member-id", Role: "member", DisplayName: "Member", Email: "member@example.test"},
		AccessToken:      "synthetic-access-token",
		RefreshToken:     "synthetic-refresh-token",
		RefreshExpiresAt: time.Date(2030, 1, 8, 12, 0, 0, 0, time.UTC),
	}
	service := &registrationVerifierStub{session: session}
	router := httpapi.NewRouter("https://app.example.test")
	registerRegistrationVerification(router, "https://app.example.test", service, nil)
	request := httptest.NewRequest(http.MethodPost, registrationVerificationPath,
		strings.NewReader(`{"method":"password","registrationRef":"ref","code":"012345","password":"Example1!"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"outcome":"signedIn"`) ||
		!strings.Contains(response.Body.String(), `"accessToken":"synthetic-access-token"`) ||
		!strings.Contains(response.Body.String(), `"email":"member@example.test"`) {
		t.Fatalf("response = (%d, %s)", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Access-Control-Allow-Origin") != "https://app.example.test" {
		t.Fatalf("response headers = %v", response.Header())
	}
	cookie := response.Result().Cookies()
	if len(cookie) != 1 || cookie[0].Name != refreshCookie || cookie[0].Value != "synthetic-refresh-token" ||
		cookie[0].Path != sessionPath || cookie[0].Domain != "" || !cookie[0].Secure || !cookie[0].HttpOnly || cookie[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("refresh cookie = %#v", cookie)
	}
	if service.calls != 1 || service.input.Password != "Example1!" {
		t.Fatalf("service calls/input = %d/%#v", service.calls, service.input)
	}
}

func TestGoogleRegistrationVerificationHTTPCallsGoogleOperation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	session := accounts.Session{
		Account:     accounts.SessionAccount{ID: "member-id", Role: "member", Email: "member@example.test"},
		AccessToken: "synthetic-access-token", RefreshToken: "synthetic-refresh-token",
		RefreshExpiresAt: time.Date(2030, 1, 8, 12, 0, 0, 0, time.UTC),
	}
	googleService := &googleRegistrationVerifierStub{session: session}
	router := httpapi.NewRouter("https://app.example.test")
	registerRegistrationVerification(router, "https://app.example.test", &registrationVerifierStub{}, googleService)
	request := httptest.NewRequest(http.MethodPost, registrationVerificationPath,
		strings.NewReader(`{"method":"google","registrationRef":"ref","code":"012345","continuationToken":"proof"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"outcome":"signedIn"`) || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response = (%d, %v, %s)", response.Code, response.Header(), response.Body.String())
	}
	if googleService.calls != 1 || googleService.input != (accounts.GoogleRegistrationVerificationInput{
		RegistrationRef: "ref", Code: "012345", ContinuationToken: "proof",
	}) {
		t.Fatalf("Google operation calls/input = %d/%#v", googleService.calls, googleService.input)
	}
	if len(response.Result().Cookies()) != 1 || response.Result().Cookies()[0].Value != "synthetic-refresh-token" {
		t.Fatalf("Google verification cookies = %#v", response.Result().Cookies())
	}
}

func TestRegistrationVerificationHTTPValidatesMethodShapeAndOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name        string
		body        string
		origin      string
		wantStatus  int
		wantProblem string
		wantField   string
	}{
		{"unsupported method only reports discriminator", `{"method":"other","code":false}`, "https://app.example.test", http.StatusUnprocessableEntity, "invalid-input", `"pointer":"/method"`},
		{"password variant rejects extra fields", `{"method":"password","registrationRef":"r","code":"012345","password":"Example1!","role":"admin"}`, "https://app.example.test", http.StatusUnprocessableEntity, "invalid-input", `"pointer":"/role"`},
		{"Google verification fails closed without a session", `{"method":"google","registrationRef":"r","code":"012345","continuationToken":"proof"}`, "https://app.example.test", http.StatusUnprocessableEntity, "verification-rejected", ""},
		{"missing trusted origin", `{"method":"password","registrationRef":"r","code":"012345","password":"Example1!"}`, "", http.StatusForbidden, "origin-not-allowed", ""},
		{"untrusted origin", `{"method":"password","registrationRef":"r","code":"012345","password":"Example1!"}`, "https://attacker.example.test", http.StatusForbidden, "origin-not-allowed", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &registrationVerifierStub{err: accounts.ErrRegistrationVerificationRejected}
			router := httpapi.NewRouter("https://app.example.test")
			registerRegistrationVerification(router, "https://app.example.test", service,
				&googleRegistrationVerifierStub{err: accounts.ErrRegistrationVerificationRejected})
			request := httptest.NewRequest(http.MethodPost, registrationVerificationPath, strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus || !strings.Contains(response.Body.String(), "urn:tripmind:problem:"+test.wantProblem) {
				t.Fatalf("response = (%d, %s), want %d/%s", response.Code, response.Body.String(), test.wantStatus, test.wantProblem)
			}
			if test.wantField != "" && !strings.Contains(response.Body.String(), test.wantField) {
				t.Errorf("response %q does not contain %q", response.Body.String(), test.wantField)
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q", response.Header().Get("Cache-Control"))
			}
			if test.wantProblem == "verification-rejected" && response.Header().Get("Set-Cookie") != "" {
				t.Errorf("rejected verification set a session cookie: %q", response.Header().Get("Set-Cookie"))
			}
			if service.calls != 0 {
				t.Errorf("invalid request reached service: calls=%d", service.calls)
			}
		})
	}
}

func TestRegistrationVerificationHTTPRejectsMalformedAndOutOfContractFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name       string
		body       string
		content    string
		wantStatus int
		wantType   string
		wantFields []string
	}{
		{"unsupported media type", `{}`, "text/plain", http.StatusUnsupportedMediaType, "unsupported-media-type", nil},
		{"malformed JSON", `{"method":`, "application/json", http.StatusBadRequest, "invalid-json", nil},
		{"trailing JSON", `{} {}`, "application/json", http.StatusBadRequest, "invalid-json", nil},
		{"non-object", `[]`, "application/json", http.StatusUnprocessableEntity, "invalid-input", []string{`"pointer":""`}},
		{"missing and malformed password fields", `{"method":"password","registrationRef":null,"code":42,"password":"weak","role":"admin"}`, "application/json", http.StatusUnprocessableEntity, "invalid-input", []string{`"pointer":"/registrationRef"`, `"pointer":"/code"`, `"pointer":"/password"`, `"pointer":"/role"`}},
		{"password branch rejects Google-only field", `{"method":"password","registrationRef":"r","code":"012345","password":"Example1!","continuationToken":"proof"}`, "application/json", http.StatusUnprocessableEntity, "invalid-input", []string{`"pointer":"/continuationToken"`}},
		{"Google branch requires continuation token", `{"method":"google","registrationRef":"r","code":"012345"}`, "application/json", http.StatusUnprocessableEntity, "invalid-input", []string{`"pointer":"/continuationToken"`}},
		{"Google token exceeds its bound", `{"method":"google","registrationRef":"r","code":"012345","continuationToken":"` + strings.Repeat("p", 8193) + `"}`, "application/json", http.StatusUnprocessableEntity, "invalid-input", []string{`"pointer":"/continuationToken"`}},
		{"bounded credentials", `{"method":"password","registrationRef":"` + strings.Repeat("r", 513) + `","code":"` + strings.Repeat("1", 33) + `","password":"Example1!"}`, "application/json", http.StatusUnprocessableEntity, "invalid-input", []string{`"pointer":"/registrationRef"`, `"pointer":"/code"`}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &registrationVerifierStub{}
			router := httpapi.NewRouter("https://app.example.test")
			registerRegistrationVerification(router, "https://app.example.test", service, nil)
			request := httptest.NewRequest(http.MethodPost, registrationVerificationPath, strings.NewReader(test.body))
			request.Header.Set("Content-Type", test.content)
			request.Header.Set("Origin", "https://app.example.test")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus || !strings.Contains(response.Body.String(), "urn:tripmind:problem:"+test.wantType) {
				t.Fatalf("response = (%d, %s), want %d/%s", response.Code, response.Body.String(), test.wantStatus, test.wantType)
			}
			if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != "application/problem+json" || service.calls != 0 {
				t.Errorf("failure response headers/service calls = %v/%d", response.Header(), service.calls)
			}
			for _, expected := range test.wantFields {
				if !strings.Contains(response.Body.String(), expected) {
					t.Errorf("response %q does not include field issue %q", response.Body.String(), expected)
				}
			}
		})
	}
}

func TestRegistrationVerificationHTTPReportsOnePasswordIssueWhenCredentialExceedsLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &registrationVerifierStub{}
	router := httpapi.NewRouter("https://app.example.test")
	registerRegistrationVerification(router, "https://app.example.test", service, nil)
	password := strings.Repeat("A", 126) + "a1!!"
	request := httptest.NewRequest(http.MethodPost, registrationVerificationPath,
		strings.NewReader(`{"method":"password","registrationRef":"r","code":"012345","password":"`+password+`"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity || strings.Count(response.Body.String(), `"pointer":"/password"`) != 1 {
		t.Fatalf("password boundary response = (%d, %s)", response.Code, response.Body.String())
	}
	if service.calls != 0 {
		t.Fatalf("invalid password reached service %d times", service.calls)
	}
}

type registrationVerifierStub struct {
	session accounts.Session
	err     error
	calls   int
	input   accounts.RegistrationVerificationInput
}

type googleRegistrationVerifierStub struct {
	session accounts.Session
	err     error
	calls   int
	input   accounts.GoogleRegistrationVerificationInput
}

func (s *googleRegistrationVerifierStub) Verify(_ context.Context, input accounts.GoogleRegistrationVerificationInput, _ time.Time) (accounts.Session, error) {
	s.calls++
	s.input = input
	return s.session, s.err
}

func (s *registrationVerifierStub) Verify(_ context.Context, input accounts.RegistrationVerificationInput, _ time.Time) (accounts.Session, error) {
	s.calls++
	s.input = input
	return s.session, s.err
}
