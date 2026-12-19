package bootstrap

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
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
	if err != nil || len(groups) != 7 {
		t.Fatalf("prepareRouteGroups() with account settings = (%d registrations, %v), want accounts, groups, place activity, planning, publishing, stopfeedback, and matching", len(groups), err)
	}
	groups, err = prepareRouteGroups(settings(map[string]string{}), origin)
	if err != nil || len(groups) != 0 {
		t.Fatalf("prepareRouteGroups() without account settings = (%d registrations, %v), want none", len(groups), err)
	}
}

func TestRegisterGroupsExposesTheCreateRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	stop := registerGroups(context.Background(), router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))},
		config.GroupInvitationAttempts{Window: time.Minute, PreviewMax: 1, JoinMax: 1})
	defer stop()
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

// TestPrepareRouteGroupsValidatesInvitationLimits covers T04.4-AC-01.
func TestPrepareRouteGroupsValidatesInvitationLimits(t *testing.T) {
	const origin = "https://tripmind.example.test"
	window, preview, join := "GROUP_INVITATION_ATTEMPT_WINDOW_MINUTES", "GROUP_INVITATION_PREVIEW_MAX_ATTEMPTS", "GROUP_INVITATION_JOIN_MAX_ATTEMPTS"
	// An empty value is refused too, but only a settings source that reports
	// presence, as config.Environment does, can show it; the config package
	// tests cover it there.
	for name, invalid := range map[string][]string{
		window:  {"0", "-1", "1441", "1.5", "abc"},
		preview: {"0", "-1", "10001", "1.5", "abc"},
		join:    {"0", "-1", "10001", "1.5", "abc"},
	} {
		for _, value := range invalid {
			values := accountSettingsValues()
			values[name] = value
			if _, err := prepareRouteGroups(settings(values), origin); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("%s=%q: err = %v, want startup to stop with an error naming the setting", name, value, err)
			}
		}
	}
	values := accountSettingsValues()
	values[join] = "5"
	if registrations, err := prepareRouteGroups(settings(values), origin); err != nil || len(registrations) != 7 {
		t.Fatalf("valid limits: (%d registrations, %v), want accounts, groups, place activity, planning, publishing, stopfeedback, and matching", len(registrations), err)
	}
}

// TestGroupServicesAlwaysLimitInvitationAttempts covers T04.4-AC-02 and AC-03.
func TestGroupServicesAlwaysLimitInvitationAttempts(t *testing.T) {
	services := groupServices(nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))},
		config.GroupInvitationAttempts{Window: 15 * time.Minute, PreviewMax: 30, JoinMax: 10})
	preview, ok := services.PreviewInvitation.(groups.InvitationPreview)
	if !ok || preview.Attempts == nil {
		t.Fatalf("preview = %#v, want a preview wired with an attempt limiter", services.PreviewInvitation)
	}
	join, ok := services.AcceptInvitation.(groups.InvitationJoin)
	if !ok || join.Attempts == nil {
		t.Fatalf("join = %#v, want a join wired with an attempt limiter", services.AcceptInvitation)
	}
	limit, ok := join.Attempts.(groups.InvitationAttemptLimit)
	if !ok || limit.Policy != (groups.InvitationAttemptPolicy{Window: 15 * time.Minute, PreviewMax: 30, JoinMax: 10}) {
		t.Fatalf("limiter = %#v, want the configured policy", join.Attempts)
	}
}

// TestGroupRegistrationStartsTheAttemptCleanup covers T04.5-AC-03.
func TestGroupRegistrationStartsTheAttemptCleanup(t *testing.T) {
	const origin = "https://tripmind.example.test"
	registrations, err := prepareRouteGroups(settings(accountSettingsValues()), origin)
	if err != nil || len(registrations) != 7 {
		t.Fatalf("prepareRouteGroups() = (%d registrations, %v), want accounts, groups, place activity, planning, publishing, stopfeedback, and matching", len(registrations), err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The group registration is the second; a nil pool makes every cleanup
	// cycle fail, which the worker logs and survives.
	stop := registrations[1](ctx, httpapi.NewRouter(""), nil)
	if stop == nil {
		t.Fatal("the group registration returned no stop function, so no cleanup worker was started")
	}
	cancel()
	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("the stop function did not return after the context was cancelled")
	}

	if none, err := prepareRouteGroups(settings(map[string]string{}), origin); err != nil || len(none) != 0 {
		t.Fatalf("health-only configuration: (%d registrations, %v), want none, so no worker", len(none), err)
	}
}

func TestRegisterPlaceActivityExposesTheSaveRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPlaceActivity(router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, placeSettings{}, false)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/saved-places/p001", nil))
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("signed-out PUT /saved-places/p001 = %d, Cache-Control %q; want 401 from the registered route", response.Code, response.Header().Get("Cache-Control"))
	}
}

func TestNewHandlerWithoutDatabaseLeavesPlaceActivityAbsent(t *testing.T) {
	handler, closeHandler, err := NewHandler(context.Background(), settings(accountSettingsValues()), "https://tripmind.example.test")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/saved-places/p001", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("PUT /saved-places/p001 without a database = %d, want 404", response.Code)
	}
}
