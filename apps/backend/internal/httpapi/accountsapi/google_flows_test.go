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

type googleSignInExchangerStub struct {
	result accounts.GoogleSignInResult
	err    error
	input  accounts.GoogleSignInInput
	calls  int
}

func (s *googleSignInExchangerStub) Exchange(_ context.Context, input accounts.GoogleSignInInput, _ time.Time) (accounts.GoogleSignInResult, error) {
	s.calls++
	s.input = input
	return s.result, s.err
}

type googleContactEmailSubmitterStub struct {
	result accounts.GoogleContactEmailResult
	err    error
	input  accounts.GoogleContactEmailInput
	calls  int
}

type googleIdentityLinkerStub struct {
	err   error
	actor accounts.Authority
	proof string
	calls int
}

func (s *googleIdentityLinkerStub) Link(_ context.Context, actor accounts.Authority, proof string, _ time.Time) error {
	s.calls++
	s.actor, s.proof = actor, proof
	return s.err
}

func (s *googleContactEmailSubmitterStub) Submit(_ context.Context, input accounts.GoogleContactEmailInput, _ time.Time) (accounts.GoogleContactEmailResult, error) {
	s.calls++
	s.input = input
	return s.result, s.err
}

func TestGoogleSignInHTTPWritesSessionOnlyForSignedInOutcome(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	service := &googleSignInExchangerStub{result: accounts.GoogleSignInResult{
		Outcome: accounts.GoogleOutcomeSignedIn,
		Session: &accounts.Session{
			Account:     accounts.SessionAccount{ID: "member-id", Role: accounts.RoleMember, Email: "member@example.test"},
			AccessToken: "access", RefreshToken: "refresh", RefreshExpiresAt: now.Add(time.Hour),
		},
	}}
	router := httpapi.NewRouter("https://app.example.test")
	registerGoogleSignIn(router, "https://app.example.test", service)
	request := httptest.NewRequest(http.MethodPost, googleSessionPath, strings.NewReader(`{"attemptRef":"attempt","idToken":"token"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), `"outcome":"signedIn"`) {
		t.Fatalf("response = (%d, %v, %s)", response.Code, response.Header(), response.Body.String())
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != refreshCookie || cookies[0].Value != "refresh" || !cookies[0].HttpOnly || !cookies[0].Secure {
		t.Fatalf("cookies = %#v", cookies)
	}
	if service.calls != 1 || service.input.AttemptRef != "attempt" || service.input.IDToken != "token" {
		t.Fatalf("calls/input = %d/%#v", service.calls, service.input)
	}
}

func TestGoogleSignInHTTPReturnsContinuationWithoutSessionCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &googleSignInExchangerStub{result: accounts.GoogleSignInResult{
		Outcome: accounts.GoogleOutcomeContactEmail, ContinuationToken: "proof",
		ContinuationExpiresAt: time.Date(2030, 1, 1, 0, 5, 0, 0, time.UTC),
	}}
	router := httpapi.NewRouter("https://app.example.test")
	registerGoogleSignIn(router, "https://app.example.test", service)
	request := httptest.NewRequest(http.MethodPost, googleSessionPath, strings.NewReader(`{"attemptRef":"attempt","idToken":"token"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"outcome":"contactEmailRequired"`) ||
		!strings.Contains(response.Body.String(), `"continuationToken":"proof"`) || response.Header().Get("Set-Cookie") != "" || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response = (%d, %v, %s)", response.Code, response.Header(), response.Body.String())
	}
}

func TestGoogleSignInHTTPReturnsPendingVerificationWithoutSessionCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &googleSignInExchangerStub{result: accounts.GoogleSignInResult{
		Outcome:         accounts.GoogleOutcomeVerificationRequired,
		RegistrationRef: "registration", Delivery: "queued",
		ExpiresAt:             time.Date(2030, 1, 1, 0, 10, 0, 0, time.UTC),
		ResendAvailableAt:     time.Date(2030, 1, 1, 0, 1, 0, 0, time.UTC),
		ContinuationToken:     "verification-proof",
		ContinuationExpiresAt: time.Date(2030, 1, 1, 0, 10, 0, 0, time.UTC),
	}}
	router := httpapi.NewRouter("https://app.example.test")
	registerGoogleSignIn(router, "https://app.example.test", service)
	request := httptest.NewRequest(http.MethodPost, googleSessionPath, strings.NewReader(`{"attemptRef":"attempt","idToken":"token"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("response = (%d, %v, %s)", response.Code, response.Header(), response.Body.String())
	}
	for _, want := range []string{
		`"outcome":"verificationRequired"`, `"registrationRef":"registration"`,
		`"delivery":"queued"`, `"continuationToken":"verification-proof"`,
	} {
		if !strings.Contains(response.Body.String(), want) {
			t.Errorf("body %s does not contain %s", response.Body.String(), want)
		}
	}
}

func TestGoogleSignInHTTPValidatesAndMapsProofRejection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		body        string
		wantStatus  int
		wantProblem string
	}{
		{`{"attemptRef":"attempt","idToken":"token","role":"admin"}`, http.StatusUnprocessableEntity, "invalid-input"},
		{`{"attemptRef":"attempt","idToken":"token"}`, http.StatusUnauthorized, "google-proof-rejected"},
	} {
		service := &googleSignInExchangerStub{err: accounts.ErrGoogleSignInRejected}
		router := httpapi.NewRouter("https://app.example.test")
		registerGoogleSignIn(router, "https://app.example.test", service)
		request := httptest.NewRequest(http.MethodPost, googleSessionPath, strings.NewReader(test.body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "https://app.example.test")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != test.wantStatus || !strings.Contains(response.Body.String(), "urn:tripmind:problem:"+test.wantProblem) || response.Header().Get("Set-Cookie") != "" {
			t.Fatalf("response = (%d, %s), want %d/%s", response.Code, response.Body.String(), test.wantStatus, test.wantProblem)
		}
		if test.wantStatus == http.StatusUnprocessableEntity && service.calls != 0 {
			t.Fatalf("invalid request reached service %d times", service.calls)
		}
	}
}

func TestGoogleContactEmailHTTPReturnsPendingVerification(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &googleContactEmailSubmitterStub{result: accounts.GoogleContactEmailResult{
		Outcome: accounts.GoogleOutcomeVerificationRequired, RegistrationRef: "registration", Delivery: "queued",
		ExpiresAt:         time.Date(2030, 1, 1, 0, 10, 0, 0, time.UTC),
		ResendAvailableAt: time.Date(2030, 1, 1, 0, 1, 0, 0, time.UTC),
		ContinuationToken: "verification-proof", ContinuationExpiresAt: time.Date(2030, 1, 1, 0, 10, 0, 0, time.UTC),
	}}
	router := httpapi.NewRouter("https://app.example.test")
	registerGoogleContactEmail(router, "https://app.example.test", service)
	request := httptest.NewRequest(http.MethodPost, googleContactEmailPath, strings.NewReader(`{"email":"member@example.test","continuationToken":"contact-proof"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("response = (%d, %v, %s)", response.Code, response.Header(), response.Body.String())
	}
	for _, want := range []string{`"outcome":"verificationRequired"`, `"registrationRef":"registration"`, `"continuationToken":"verification-proof"`, `"delivery":"queued"`} {
		if !strings.Contains(response.Body.String(), want) {
			t.Errorf("body %s does not contain %s", response.Body.String(), want)
		}
	}
	if service.calls != 1 || service.input.Email != "member@example.test" || service.input.ContinuationToken != "contact-proof" {
		t.Fatalf("calls/input = %d/%#v", service.calls, service.input)
	}
}

func TestGoogleContactEmailHTTPMapsInvalidContinuation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &googleContactEmailSubmitterStub{err: accounts.ErrInvalidGoogleContinuation}
	router := httpapi.NewRouter("https://app.example.test")
	registerGoogleContactEmail(router, "https://app.example.test", service)
	request := httptest.NewRequest(http.MethodPost, googleContactEmailPath, strings.NewReader(`{"email":"member@example.test","continuationToken":"bad"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "google-proof-rejected") || response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("response = (%d, %s)", response.Code, response.Body.String())
	}
}

func TestGoogleContactEmailHTTPRejectsUntrustedOriginBeforeSubmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &googleContactEmailSubmitterStub{}
	router := httpapi.NewRouter("https://app.example.test")
	registerGoogleContactEmail(router, "https://app.example.test", service)
	request := httptest.NewRequest(http.MethodPost, googleContactEmailPath, strings.NewReader(`{"email":"member@example.test","continuationToken":"proof"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://attacker.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || service.calls != 0 {
		t.Fatalf("response = (%d, %s), calls=%d", response.Code, response.Body.String(), service.calls)
	}
}

func TestGoogleContactEmailHTTPHidesInternalFailures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &googleContactEmailSubmitterStub{err: errors.New("private storage detail")}
	router := httpapi.NewRouter("https://app.example.test")
	registerGoogleContactEmail(router, "https://app.example.test", service)
	request := httptest.NewRequest(http.MethodPost, googleContactEmailPath, strings.NewReader(`{"email":"member@example.test","continuationToken":"proof"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "private storage detail") {
		t.Fatalf("response = (%d, %s)", response.Code, response.Body.String())
	}
}

func TestGoogleIdentityLinkHTTPRequiresMemberAndKeepsSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens([]byte(strings.Repeat("k", 32)))
	access, err := tokens.Issue("member-id", 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	actor := accounts.Authority{AccountID: "member-id", Role: accounts.RoleMember, Status: accounts.StatusActive, AuthVersion: 1}
	service := &googleIdentityLinkerStub{}
	validRequest := func(router http.Handler) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPut, googleIdentityPath, strings.NewReader(`{"continuationToken":"proof"}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+access)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	router := httpapi.NewRouter("")
	registerGoogleIdentityLink(router, accounts.Authorization{Tokens: tokens, Store: memberInterestsAuthorityStub{actor: actor}}, service)
	response := validRequest(router)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("link response = (%d, %v, %s)", response.Code, response.Header(), response.Body.String())
	}
	if service.calls != 1 || service.actor.AccountID != actor.AccountID || service.proof != "proof" {
		t.Fatalf("link calls/actor/proof = %d/%#v/%q", service.calls, service.actor, service.proof)
	}
	service.err = accounts.ErrGoogleLinkRejected
	response = validRequest(router)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "Google link proof is invalid") ||
		response.Header().Get("Set-Cookie") != "" || service.calls != 2 {
		t.Fatalf("rejected link proof response = (%d, %s), calls=%d", response.Code, response.Body.String(), service.calls)
	}
	service.err = accounts.ErrGoogleLinkConflict
	response = validRequest(router)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "identity-link-conflict") ||
		response.Header().Get("Set-Cookie") != "" || service.calls != 3 {
		t.Fatalf("conflicting link response = (%d, %v, %s), calls=%d", response.Code, response.Header(), response.Body.String(), service.calls)
	}
}

func TestGoogleIdentityLinkHTTPRejectsMissingAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := accounts.NewAccessTokens([]byte(strings.Repeat("k", 32)))
	service := &googleIdentityLinkerStub{}
	router := httpapi.NewRouter("")
	registerGoogleIdentityLink(router, accounts.Authorization{Tokens: tokens, Store: memberInterestsAuthorityStub{
		actor: accounts.Authority{AccountID: "member-id", Role: accounts.RoleMember, Status: accounts.StatusActive, AuthVersion: 1},
	}}, service)
	request := httptest.NewRequest(http.MethodPut, googleIdentityPath, strings.NewReader(`{"continuationToken":"proof"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "invalid-access-token") || service.calls != 0 {
		t.Fatalf("response = (%d, %s), calls=%d", response.Code, response.Body.String(), service.calls)
	}
}
