package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// FEAT-004-T04.5-AC-06: the planning routes are registered with the account
// routes, whose access tokens and account records they depend on.
func TestRegisterPlanningExposesTheStartRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPlanning(t.Context(), router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{})
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/planning-sessions", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("signed-out POST /planning-sessions = %d, Cache-Control %q; want 401 from the registered route", response.Code, response.Header().Get("Cache-Control"))
	}
}

func TestNewHandlerWithoutDatabaseLeavesPlanningAbsent(t *testing.T) {
	handler, closeHandler, err := NewHandler(context.Background(), settings(accountSettingsValues()), "https://tripmind.example.test")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/planning-sessions", strings.NewReader(`{}`)))
	if response.Code != http.StatusNotFound {
		t.Fatalf("POST /planning-sessions without a database = %d, want 404", response.Code)
	}
}

func TestPrepareRouteGroupsWithoutAccountSettingsLeavesPlanningAbsent(t *testing.T) {
	groups, err := prepareRouteGroups(settings(map[string]string{}), "https://tripmind.example.test")
	if err != nil || len(groups) != 0 {
		t.Fatalf("prepareRouteGroups() without account settings = (%d registrations, %v), want none", len(groups), err)
	}
}

// FEAT-004-T04.5: a forecast request that ignores its starter's cancellation
// must still end, so the client keeps its own timeout and calls Open-Meteo.
func TestForecastConfigCallsOpenMeteoWithABoundedRequest(t *testing.T) {
	config := forecastConfig()
	if config.BaseURL != "https://api.open-meteo.com" {
		t.Fatalf("BaseURL = %q, want the Open-Meteo forecast service", config.BaseURL)
	}
	if config.HTTP != nil && config.HTTP.Timeout <= 0 {
		t.Fatalf("HTTP client has no timeout")
	}
}

// FEAT-004-T04.6-AC-01: a group start needs the group reader, and every group
// source is bound to the group operations, so group data has no other path.
func TestPlanningServicesBindTheGroupOperations(t *testing.T) {
	services := planningServices(nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{}, nil)
	start, ok := services.Start.(planning.SessionStart)
	if !ok {
		t.Fatalf("start = %#v, want a planning.SessionStart", services.Start)
	}
	if start.Choices == nil || start.Store == nil || start.Evaluator.Groups == nil || start.Evaluator.Forecasts == nil || start.Evaluator.Now == nil {
		t.Fatalf("start = %+v, want the group reader, store, group inputs, forecasts and clock wired", start)
	}
	if _, ok := start.Choices.(planningGroupChoices); !ok {
		t.Fatalf("choices = %#v, want groups.GroupTripParticipants behind the port", start.Choices)
	}
}

// FEAT-004-T04.7, FEAT-004-T04.9: the session list, read, evaluation,
// cancellation and input change are
// bound to the planning store, the display read of the places operation and
// the group operations, and their routes are registered with the others.
func TestPlanningServicesBindTheSessionOperations(t *testing.T) {
	services := planningServices(nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{}, nil)
	sessions, ok := services.Sessions.(planning.Sessions)
	if !ok {
		t.Fatalf("sessions = %#v, want a planning.Sessions", services.Sessions)
	}
	if sessions.Store == nil || sessions.Choices == nil || sessions.Evaluator.Groups == nil || sessions.Evaluator.Forecasts == nil ||
		sessions.Evaluator.Now == nil || sessions.Evaluator.Evidence.Display == nil || sessions.Evaluator.Evidence.Releases == nil {
		t.Fatalf("sessions = %+v, want the store, group reader, group inputs, forecasts, clock and display source wired", sessions)
	}
	if _, ok := sessions.Choices.(planningGroupChoices); !ok {
		t.Fatalf("choices = %#v, want groups.GroupTripParticipants behind the port", sessions.Choices)
	}
}

func TestRegisterPlanningExposesTheSessionRoutes(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPlanning(t.Context(), router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{})
	for _, route := range [][2]string{
		{http.MethodGet, "/planning-sessions"},
		{http.MethodGet, "/planning-sessions/3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"},
		{http.MethodGet, "/planning-sessions/3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13/evaluation"},
		{http.MethodPost, "/planning-sessions/3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13/cancellation"},
		{http.MethodPatch, "/planning-sessions/3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(route[0], route[1], nil))
		if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("signed-out %s %s = %d, Cache-Control %q; want 401 from the registered route", route[0], route[1], response.Code, response.Header().Get("Cache-Control"))
		}
	}
}

// FEAT-004-T05.2: Save is bound to the planning stores, the group inputs, the
// forecast source and the places operation that reads the accepted release,
// and the Save hook that tests use is not set.
func TestPlanningServicesBindTheSaveOperation(t *testing.T) {
	services := planningServices(nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{}, nil)
	saves, ok := services.Schedules.(planning.Saves)
	if !ok {
		t.Fatalf("schedules = %#v, want a planning.Saves", services.Schedules)
	}
	if saves.Sessions == nil || saves.Store == nil || saves.Releases == nil || saves.Choices == nil || saves.Evaluator.Groups == nil ||
		saves.Evaluator.Forecasts == nil || saves.Evaluator.Now == nil || saves.Evaluator.Evidence.Releases == nil {
		t.Fatalf("saves = %+v, want the stores, release source, group inputs, forecasts and clock wired", saves)
	}
	store, ok := saves.Store.(postgres.PlanningSchedules)
	if !ok || store.Hook != nil {
		t.Fatalf("store = %#v, want the PostgreSQL schedule store without a test hook", saves.Store)
	}
}

func TestRegisterPlanningExposesTheSaveRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPlanning(t.Context(), router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{})
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/schedules", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("signed-out POST /schedules = %d, Cache-Control %q; want 401 from the registered route", response.Code, response.Header().Get("Cache-Control"))
	}
}

// FEAT-004-T06.2: the saved schedule read is bound to the same operation as the
// Save, so it reads the stores and the accepted release the Save wrote.
func TestPlanningServicesBindTheScheduleView(t *testing.T) {
	services := planningServices(nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{}, nil)
	views, ok := services.ScheduleViews.(planning.Saves)
	if !ok {
		t.Fatalf("schedule views = %#v, want a planning.Saves", services.ScheduleViews)
	}
	if views.Store == nil || views.Releases == nil || views.Choices == nil {
		t.Fatalf("views = %+v, want the schedule store and the accepted release source wired", views)
	}
}

func TestRegisterPlanningExposesTheScheduleViewRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPlanning(t.Context(), router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/schedules/3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13", nil))
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("signed-out GET /schedules/{id} = %d, Cache-Control %q; want 401 from the registered route", response.Code, response.Header().Get("Cache-Control"))
	}
}

// FEAT-004-T06.4: the saved schedule list is bound to the same operation as the
// Save, and its groups come only from the group operation.
func TestPlanningServicesBindTheScheduleList(t *testing.T) {
	services := planningServices(nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{}, nil)
	list, ok := services.ScheduleList.(planning.Saves)
	if !ok {
		t.Fatalf("schedule list = %#v, want a planning.Saves", services.ScheduleList)
	}
	if list.Store == nil || list.MemberGroups == nil || list.Choices == nil || list.Evaluator.Groups == nil {
		t.Fatalf("list = %+v, want the schedule store, the member groups and the group reads wired", list)
	}
	if _, ok := list.MemberGroups.(planningMemberGroups); !ok {
		t.Fatalf("member groups = %#v, want groups.GroupPlanning behind the port", list.MemberGroups)
	}
}

func TestRegisterPlanningExposesTheScheduleListRoute(t *testing.T) {
	router := httpapi.NewRouter("")
	registerPlanning(t.Context(), router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, config.AgentPlanningConfig{}, AgentStages{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/schedules", nil))
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("signed-out GET /schedules = %d, Cache-Control %q; want 401 from the registered route", response.Code, response.Header().Get("Cache-Control"))
	}
}

// FEAT-006-T07.5-AC-01: the progress stream is registered with Agent Mode and
// absent without it.
func TestRegisterPlanningExposesTheProgressStreamWithAgentModeOnly(t *testing.T) {
	const path = "/planning-sessions/3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13" +
		"/agent-runs/125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13/events"
	signedOut := func(agent config.AgentPlanningConfig) *httptest.ResponseRecorder {
		router := httpapi.NewRouter("")
		registerPlanning(t.Context(), router, nil, accountSettings{accessTokenKey: []byte(strings.Repeat("k", 32))}, agent, AgentStages{})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}

	enabled := signedOut(enabledAgent)
	if enabled.Code != http.StatusUnauthorized || enabled.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(enabled.Body.String(), "urn:tripmind:problem:invalid-access-token") {
		t.Errorf("signed-out stream with Agent Mode = %d %s, want 401 from the registered route", enabled.Code, enabled.Body)
	}
	if disabled := signedOut(config.AgentPlanningConfig{}); disabled.Code != http.StatusNotFound {
		t.Errorf("stream without Agent Mode = %d, want no route", disabled.Code)
	}
}
