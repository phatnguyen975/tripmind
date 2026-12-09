//go:build integration

package publishingintegration

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

func accountSettings() map[string]string {
	key := func(value byte) string {
		return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(value), 32)))
	}
	return map[string]string{
		"WEB_ORIGIN":                   "https://tripmind.example.test",
		"ACCESS_TOKEN_SIGNING_KEY":     key('a'),
		"REGISTRATION_REF_SIGNING_KEY": key('b'),
		"ACTIVATION_CODE_DIGEST_KEY":   key('c'),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <no-reply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1025",
	}
}

func publishStatus(t *testing.T, values map[string]string) int {
	t.Helper()
	handler, closeHandler, err := bootstrap.NewHandler(context.Background(), func(name string) string { return values[name] }, values["WEB_ORIGIN"])
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	request := httptest.NewRequest(http.MethodPost, "/moments", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response.Code
}

// TestPublishingRoutesFollowTheDatabaseAndAccountSettings covers the last part
// of FEAT-012-T01.3-AC-06 through the production composition root.
func TestPublishingRoutesFollowTheDatabaseAndAccountSettings(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}

	// The health-only configuration still starts and serves no publishing route.
	handler, closeHandler, err := bootstrap.NewHandler(context.Background(), func(string) string { return "" }, "")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health", nil))
	if health.Code != http.StatusNoContent {
		t.Fatalf("health-only /health = %d, want 204", health.Code)
	}

	if got := publishStatus(t, map[string]string{}); got != http.StatusNotFound {
		t.Fatalf("without a database POST /moments = %d, want it absent (404)", got)
	}
	withoutDatabase := accountSettings()
	if got := publishStatus(t, withoutDatabase); got != http.StatusNotFound {
		t.Fatalf("with account settings but no database POST /moments = %d, want it absent (404)", got)
	}
	withDatabaseOnly := map[string]string{"DATABASE_URL": dsn}
	if got := publishStatus(t, withDatabaseOnly); got != http.StatusNotFound {
		t.Fatalf("with a database but no account settings POST /moments = %d, want it absent (404)", got)
	}
	configured := accountSettings()
	configured["DATABASE_URL"] = dsn
	if got := publishStatus(t, configured); got != http.StatusUnauthorized {
		t.Fatalf("configured, signed-out POST /moments = %d, want 401 from the registered route", got)
	}
}
