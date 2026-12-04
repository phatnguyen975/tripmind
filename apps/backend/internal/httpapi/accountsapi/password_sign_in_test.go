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

type signInStub func(context.Context, string, string, time.Time) (accounts.Session, error)

func (f signInStub) SignIn(ctx context.Context, email, password string, now time.Time) (accounts.Session, error) {
	return f(ctx, email, password, now)
}

func TestPasswordSignInRejectsInvalidRequests(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	for _, tt := range []struct {
		name, origin, media, body, problem string
		status                             int
	}{
		{"opaque origin", "null", "application/json", "{}", "origin-not-allowed", 403},
		{"other origin", "http://localhost:5173", "application/json", "{}", "origin-not-allowed", 403},
		{"unsupported media", origin, "text/plain", "{}", "unsupported-media-type", 415},
		{"malformed JSON", origin, "application/json", "{", "invalid-json", 400},
		{"multiple JSON values", origin, "application/json", "{} {}", "invalid-json", 400},
		{"invalid fields", origin, "application/json", `{"email":17,"other/field":true}`, "invalid-input", 422},
	} {
		t.Run(tt.name, func(t *testing.T) {
			router := httpapi.NewRouter(origin)
			registerPasswordSignIn(router, origin, signInStub(func(context.Context, string, string, time.Time) (accounts.Session, error) {
				t.Fatal("request reached the sign-in service")
				return accounts.Session{}, nil
			}))
			request := httptest.NewRequest(http.MethodPost, sessionPath, strings.NewReader(tt.body))
			request.Header.Set("Origin", tt.origin)
			request.Header.Set("Content-Type", tt.media)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tt.status || response.Header().Get("Content-Type") != "application/problem+json" ||
				response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Set-Cookie") != "" ||
				!strings.Contains(response.Body.String(), "urn:tripmind:problem:"+tt.problem) {
				t.Fatalf("unexpected response status or contract: %d", response.Code)
			}
			if tt.status == 422 {
				for _, pointer := range []string{"/email", "/password", "/other~1field"} {
					if !strings.Contains(response.Body.String(), pointer) {
						t.Errorf("missing field error for %q", pointer)
					}
				}
			}
		})
	}
}

func TestPasswordSignInHTTPReturnsSessionWithEmail(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	router := httpapi.NewRouter(origin)
	registerPasswordSignIn(router, origin, signInStub(func(context.Context, string, string, time.Time) (accounts.Session, error) {
		return accounts.Session{
			Account:          accounts.SessionAccount{ID: "account-1", Role: "member", DisplayName: "Member", Email: "member@example.test"},
			AccessToken:      "synthetic-access-token",
			RefreshToken:     "synthetic-refresh-token",
			RefreshExpiresAt: time.Date(2030, 1, 8, 12, 0, 0, 0, time.UTC),
		}, nil
	}))
	request := httptest.NewRequest(http.MethodPost, sessionPath,
		strings.NewReader(`{"email":"member@example.test","password":"Example1!"}`))
	request.Header.Set("Origin", origin)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response status/headers = %d/%v", response.Code, response.Header())
	}
	if !strings.Contains(response.Body.String(), `"email":"member@example.test"`) {
		t.Fatalf("session response does not include the account email: %s", response.Body.String())
	}
}

func TestPasswordSignInDoesNotDiscloseInternalError(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	router := httpapi.NewRouter(origin)
	registerPasswordSignIn(router, origin, signInStub(func(context.Context, string, string, time.Time) (accounts.Session, error) {
		return accounts.Session{}, errors.New("private-database-detail")
	}))
	request := httptest.NewRequest(http.MethodPost, sessionPath,
		strings.NewReader(`{"email":"member@example.test","password":"private-input"}`))
	request.Header.Set("Origin", origin)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 500 || response.Header().Get("Set-Cookie") != "" || strings.Contains(response.Body.String(), "private-") {
		t.Fatal("expected a safe internal problem without credentials")
	}
}

func TestPasswordSignInRateLimitsAttemptsFromOnePeer(t *testing.T) {
	const origin = "http://127.0.0.1:5173"
	serviceCalls := 0
	router := httpapi.NewRouter(origin)
	registerPasswordSignIn(router, origin, signInStub(func(context.Context, string, string, time.Time) (accounts.Session, error) {
		serviceCalls++
		return accounts.Session{}, accounts.ErrSignInRejected
	}))

	send := func() *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, sessionPath,
			strings.NewReader(`{"email":"member@example.test","password":"wrong"}`))
		request.Header.Set("Origin", origin)
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	for attempt := 0; attempt < 10; attempt++ {
		if response := send(); response.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", attempt+1, response.Code)
		}
	}
	response := send()
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "" ||
		!strings.Contains(response.Body.String(), "urn:tripmind:problem:rate-limited") || serviceCalls != 10 {
		t.Fatalf("throttled response status=%d headers=%v body=%s service calls=%d", response.Code, response.Header(), response.Body.String(), serviceCalls)
	}
}
