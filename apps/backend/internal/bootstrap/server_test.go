package bootstrap

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewHandlerWithoutDatabaseKeepsHealthOnlyStartup(t *testing.T) {
	handler, closeHandler, err := NewHandler(context.Background(), func(string) string { return "" }, "")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health", nil))
	if health.Code != http.StatusNoContent || health.Body.Len() != 0 {
		t.Fatalf("health-only response = (%d, %q)", health.Code, health.Body.String())
	}
	registration := httptest.NewRecorder()
	handler.ServeHTTP(registration, httptest.NewRequest(http.MethodPost, "/accounts/registrations", nil))
	if registration.Code != http.StatusNotFound {
		t.Fatalf("registration route unexpectedly enabled without a database: %d", registration.Code)
	}
}

func TestNewHandlerWithoutDatabaseValidatesAgentPlanning(t *testing.T) {
	for _, tc := range []struct {
		name      string
		values    map[string]string
		wantKey   string
		canaryVal string
	}{
		{
			name: "invalid processing limit",
			values: map[string]string{
				"AGENT_MODE_ENABLED":          "true",
				"AGENT_MODEL_PROFILE_VERSION": "profile-v1",
				"AGENT_PENDING_LIMIT":         "10",
				"AGENT_PROCESSING_LIMIT":      "0",
			},
			wantKey:   "AGENT_PROCESSING_LIMIT",
			canaryVal: "0",
		},
		{
			name: "invalid pending limit",
			values: map[string]string{
				"AGENT_MODE_ENABLED":          "true",
				"AGENT_MODEL_PROFILE_VERSION": "profile-v1",
				"AGENT_PENDING_LIMIT":         "canary-abc",
			},
			wantKey:   "AGENT_PENDING_LIMIT",
			canaryVal: "canary-abc",
		},
		{
			name: "invalid agent mode flag",
			values: map[string]string{
				"AGENT_MODE_ENABLED": "canary-enabled-value",
			},
			wantKey:   "AGENT_MODE_ENABLED",
			canaryVal: "canary-enabled-value",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := NewHandler(context.Background(), func(key string) string { return tc.values[key] }, "")
			if err == nil {
				t.Fatalf("NewHandler() = nil, want error naming %s", tc.wantKey)
			}
			if !strings.Contains(err.Error(), tc.wantKey) {
				t.Errorf("error = %q, want setting name %q", err.Error(), tc.wantKey)
			}
			if tc.canaryVal != "0" && strings.Contains(err.Error(), tc.canaryVal) {
				t.Errorf("error = %q leaked rejected value %q", err.Error(), tc.canaryVal)
			}
		})
	}
}

func TestNewHandlerRejectsRegistrationConfigurationBeforeOpeningDatabase(t *testing.T) {
	key := func(value byte) string {
		return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(value), 32)))
	}
	base := map[string]string{
		"DATABASE_URL":             "postgres://invalid:invalid@127.0.0.1:1/tripmind?sslmode=disable",
		"ACCESS_TOKEN_SIGNING_KEY": key('a'),
		"WEB_ORIGIN":               "https://tripmind.example.test",
		"GOOGLE_CLIENT_ID":         "contract-client.apps.googleusercontent.com",
	}
	for _, test := range []struct {
		name    string
		values  map[string]string
		message string
	}{
		{name: "missing registration keys", values: map[string]string{}, message: "REGISTRATION_REF_SIGNING_KEY"},
		{name: "missing Google client", values: map[string]string{
			"REGISTRATION_REF_SIGNING_KEY": key('b'),
			"ACTIVATION_CODE_DIGEST_KEY":   key('c'),
			"GOOGLE_CLIENT_ID":             "",
		}, message: "GOOGLE_CLIENT_ID"},
		{name: "disabled email delivery", values: map[string]string{
			"REGISTRATION_REF_SIGNING_KEY": key('b'),
			"ACTIVATION_CODE_DIGEST_KEY":   key('c'),
			"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		}, message: "email delivery must be configured"},
	} {
		t.Run(test.name, func(t *testing.T) {
			values := make(map[string]string, len(base)+len(test.values))
			for name, value := range base {
				values[name] = value
			}
			for name, value := range test.values {
				values[name] = value
			}
			_, _, err := NewHandler(context.Background(), func(name string) string { return values[name] }, values["WEB_ORIGIN"])
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("NewHandler error = %v, want configuration error containing %q before database connection", err, test.message)
			}
		})
	}
}
