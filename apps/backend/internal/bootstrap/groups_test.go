package bootstrap

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
)

func accountSettingsValues() map[string]string {
	key := func(value byte) string {
		return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(value), 32)))
	}
	return map[string]string{
		"ACCESS_TOKEN_SIGNING_KEY":     key('a'),
		"REGISTRATION_REF_SIGNING_KEY": key('b'),
		"ACTIVATION_CODE_DIGEST_KEY":   key('c'),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <no-reply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1025",
	}
}

// Groups depend on account sessions, so they are prepared exactly when the
// account settings are, and no setting of their own enables them.
func TestPrepareRouteGroupsRegistersGroupsWithAccounts(t *testing.T) {
	const origin = "https://tripmind.example.test"
	groups, err := prepareRouteGroups(settings(accountSettingsValues()), origin)
	if err != nil || len(groups) != 2 {
		t.Fatalf("prepareRouteGroups() with account settings = (%d registrations, %v), want accounts and groups", len(groups), err)
	}
	groups, err = prepareRouteGroups(settings(map[string]string{}), origin)
	if err != nil || len(groups) != 0 {
		t.Fatalf("prepareRouteGroups() without account settings = (%d registrations, %v), want none", len(groups), err)
	}
}

func TestRegisterGroupsExposesTheCreateRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerGroups(router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))})
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/groups", strings.NewReader(`{"name":"Trip"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("signed-out POST /groups = %d, Cache-Control %q; want 401 from the registered route", response.Code, response.Header().Get("Cache-Control"))
	}
}

func TestNewHandlerWithoutDatabaseLeavesGroupsAbsent(t *testing.T) {
	handler, closeHandler, err := NewHandler(context.Background(), settings(accountSettingsValues()), "https://tripmind.example.test")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/groups", strings.NewReader(`{"name":"Trip"}`)))
	if response.Code != http.StatusNotFound {
		t.Fatalf("POST /groups without a database = %d, want 404", response.Code)
	}
}
