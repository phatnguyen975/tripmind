//go:build integration

package planningintegration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi/planningapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
)

const sessionsPathItem = "paths/planning/planning-sessions.yaml"

// Synthetic accounts that are not active members.
const (
	suspendedID = "00000000-0000-0000-0000-0000000000a3"
	businessID  = "00000000-0000-0000-0000-0000000000a4"
	adminID     = "00000000-0000-0000-0000-0000000000a5"
	pendingID   = "00000000-0000-0000-0000-0000000000a6"
)

// startServer is the planning routes over a real database, a controlled clock
// at 2026-12-07 10:00 and a controlled forecast.
type startServer struct {
	*store
	router    *gin.Engine
	tokens    accounts.AccessTokens
	contracts *contractschema.Contracts
	forecasts *forecasts
	// reported are the planning events the stores reported.
	reported *reportedEvents
}

// newStartServer migrates a database with the hcm-r1 release and the holiday
// calendars published, Linh and Minh in "Saigon Weekend", and one account of
// each kind that cannot plan.
func newStartServer(t *testing.T) *startServer { return newServerWith(t, true) }

// newServerWith is newStartServer with no published release when published is
// false.
func newServerWith(t *testing.T, published bool) *startServer {
	return newServerAtClock(t, published, at(2026, time.December, 7, 10, 0))
}

// newServerAtClock is newServerWith with the clock set to now.
func newServerAtClock(t *testing.T, published bool, now func() time.Time) *startServer {
	t.Helper()
	return newConfiguredServer(t, serverConfig{published: published, now: now})
}

// serverConfig varies what a startServer is built from. The zero value is the
// default server: the hcm-r1 release, a controlled forecast that has nothing to
// say and no Save hook.
type serverConfig struct {
	published bool
	now       func() time.Time
	agentMode bool
	agentWake func()
	// source replaces the controlled forecast when it is not nil.
	source planning.ForecastSource
	// release replaces release1 as the published release when it is not nil.
	release *release
	// hook is called at the points of a Save transaction.
	hook func(context.Context, postgres.SavePoint) error
	// cancelled receives the evidence of each Agent run that a write cancels.
	cancelled func(context.Context, planning.AgentRunEvidence)
}

func newConfiguredServer(t *testing.T, cfg serverConfig) *startServer {
	t.Helper()
	gin.SetMode(gin.TestMode)
	s := newStore(t)
	s.seedGroup(3_000_000)
	s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES
		($1, 'suspended@example.test', 'Suspended', 'member', 'suspended', 'hash', now()),
		($2, 'business@example.test', 'Business', 'business', 'active', 'hash', now()),
		($3, 'admin@example.test', 'Admin', 'admin', 'active', 'hash', now())`, suspendedID, businessID, adminID)
	s.exec(`INSERT INTO accounts (id, email, display_name, role, status, registration_started_at)
		VALUES ($1, 'pending@example.test', 'Pending', 'member', 'pending_activation', now())`, pendingID)
	if cfg.published {
		published := release1()
		if cfg.release != nil {
			published = *cfg.release
		}
		s.publishRelease(published)
		s.publishCalendars()
	}
	forecast := &forecasts{}
	var source planning.ForecastSource = forecast
	if cfg.source != nil {
		source = cfg.source
	}
	tokens := accounts.NewAccessTokens(bytes.Repeat([]byte{0x6b}, 32))
	router := httpapi.NewRouter("")
	evaluator := s.evaluator(cfg.now, source)
	choices := bootstrap.PlanningGroupChoices(groups.GroupTripParticipants{Store: postgres.TravelGroups{Pool: s.pool}})
	reported := &reportedEvents{}
	sessions := postgres.PlanningSessions{Pool: s.pool, AgentModeEnabled: cfg.agentMode, OnAgentRunCancelled: cfg.cancelled, OnEvent: reported.record}
	saves := planning.Saves{
		Evaluator: evaluator, Sessions: sessions,
		Store:    postgres.PlanningSchedules{Pool: s.pool, Hook: cfg.hook, OnAgentRunCancelled: cfg.cancelled, OnEvent: reported.record},
		Releases: places.PlanningFacts{Store: postgres.PlaceCatalog{Pool: s.pool}}, Choices: choices,
		MemberGroups: bootstrap.PlanningMemberGroups(groups.GroupPlanning{Store: postgres.TravelGroups{Pool: s.pool}}),
	}
	services := planningapi.Services{
		Authorization:             accounts.Authorization{Tokens: tokens, Store: postgres.AccountSessions{Pool: s.pool}},
		Start:                     planning.SessionStart{Evaluator: evaluator, Store: sessions, Choices: choices, AgentModeEnabled: cfg.agentMode},
		Sessions:                  planning.Sessions{Evaluator: evaluator, Store: sessions, Choices: choices},
		Schedules:                 saves,
		ScheduleViews:             saves,
		ScheduleList:              saves,
		SharedScheduleEvaluations: saves,
		SharedScheduleUpdates:     saves,
	}
	if cfg.agentMode {
		services.AgentStart = planning.AgentAdmissions{
			Store: postgres.PlanningAgentAdmissions{Pool: s.pool, OnAgentRunCancelled: cfg.cancelled}, Now: cfg.now,
			ProfileVersion: "http-admission-fixture", PendingLimit: 1, Wake: cfg.agentWake,
		}
		services.AgentSnapshots = &planning.AgentSnapshots{
			Sessions: sessions, Groups: evaluator.Groups, Runs: postgres.PlanningAgentSnapshots{Pool: s.pool},
		}
		facts := places.PlanningFacts{Store: postgres.PlaceCatalog{Pool: s.pool}}
		services.AgentProposals = &planning.AgentProposals{
			Runs: *services.AgentSnapshots, Proposals: postgres.PlanningAgentSnapshots{Pool: s.pool},
			Releases: facts, Display: facts,
		}
		services.AgentResults = &planning.AgentResults{
			Runs: *services.AgentSnapshots, Results: postgres.PlanningAgentSnapshots{Pool: s.pool},
			Releases: facts, Display: facts,
		}
		services.AgentAdoptions = &planning.AgentResultAdoptions{
			Sessions: planning.Sessions{Evaluator: evaluator, Store: sessions, Choices: choices}, Runs: *services.AgentSnapshots,
			Results: postgres.PlanningAgentSnapshots{Pool: s.pool},
			Store:   postgres.PlanningAgentAdoptions{Pool: s.pool, OnEvent: reported.record},
		}
		services.AgentSelections = &planning.AgentSelections{
			Runs: *services.AgentSnapshots, Store: postgres.PlanningAgentSelections{Pool: s.pool}, Now: cfg.now,
		}
		services.AgentConfirmations = &planning.AgentConfirmations{
			Runs: *services.AgentSnapshots, Store: postgres.PlanningAgentConfirmations{Pool: s.pool}, Now: cfg.now,
			PendingLimit: 1, Wake: cfg.agentWake,
		}
	}
	planningapi.RegisterRoutes(router, services)
	return &startServer{store: s, router: router, tokens: tokens, contracts: contractschema.New(t), forecasts: forecast, reported: reported}
}

// post sends POST /planning-sessions as the account, or signed out when it is
// empty.
func (s *startServer) post(t *testing.T, account, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/planning-sessions", strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if account != "" {
		raw, err := s.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	request.Header.Set("Accept-Language", "en")
	response := httptest.NewRecorder()
	s.router.ServeHTTP(response, request)
	return response
}

// documented checks the status, media type, Cache-Control header and schema
// the pinned contract gives POST /planning-sessions for the status.
func (s *startServer) documented(t *testing.T, status string, response *httptest.ResponseRecorder) {
	t.Helper()
	want := s.contracts.ResponseOf(t, sessionsPathItem, "post", status)
	if strconv.Itoa(response.Code) != status {
		t.Fatalf("status = %d, want %s; body %s", response.Code, status, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, want.MediaType) {
		t.Fatalf("media type = %q, want %q", got, want.MediaType)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" || got != want.CacheControl {
		t.Fatalf("Cache-Control = %q, want no-store (documented %q)", got, want.CacheControl)
	}
	if err := s.contracts.Validate(t, want, response.Body.Bytes()); err != nil {
		t.Fatalf("response does not match the contract: %v\n%s", err, response.Body.String())
	}
}

// problem returns the type of a problem response.
func problemType(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Type   string `json:"type"`
		Errors []struct {
			Pointer string `json:"pointer"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("problem body %q: %v", response.Body.String(), err)
	}
	return strings.TrimPrefix(body.Type, "urn:tripmind:problem:")
}

func pointers(t *testing.T, response *httptest.ResponseRecorder) []string {
	t.Helper()
	var body struct {
		Errors []struct {
			Pointer string `json:"pointer"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range body.Errors {
		out = append(out, e.Pointer)
	}
	return out
}

// nothingStored fails unless no session and no event exist.
func (s *startServer) nothingStored(t *testing.T) {
	t.Helper()
	if sessions, events := s.count("planning_sessions"), s.count("planning_events"); sessions != 0 || events != 0 {
		t.Fatalf("sessions = %d, events = %d; want nothing created", sessions, events)
	}
}

// week is n consecutive trip dates from the first, each open from 08:00 to 21:00.
func week(first string, n int) string {
	start, _ := time.Parse(time.DateOnly, first)
	var days []string
	for i := range n {
		days = append(days, `{"date":"`+start.AddDate(0, 0, i).Format(time.DateOnly)+`","opensAtMinute":480,"closesAtMinute":1260}`)
	}
	return `[` + strings.Join(days, ",") + `]`
}

func startBody(days, budget string) string {
	return `{"scope":"individual","days":` + days + `,"startingPlaceId":"p017"` + budget + `}`
}

const (
	twoDays = `[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260},{"date":"2026-12-13","opensAtMinute":480,"closesAtMinute":1260}]`
	budget  = `,"individualBudgetVnd":1000000`
)

// FEAT-004-T04.5-AC-01: Linh's start returns the open session, stores it with
// one event that holds no personal data, and validates against the contract.
func TestStartStoresTheSessionAndItsFirstEvent(t *testing.T) {
	s := newStartServer(t)
	response := s.post(t, linhID, "application/json", startBody(twoDays, budget))
	s.documented(t, "201", response)

	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	id, _ := body["sessionId"].(string)
	if got := response.Header().Get("Location"); got != "/planning-sessions/"+id || id == "" {
		t.Fatalf("Location = %q for session %q", got, id)
	}
	for key, want := range map[string]any{"mode": "manual", "state": "open", "scheduleId": nil, "inputRevision": float64(1), "participantChoices": nil, "evaluationStatus": "available"} {
		if body[key] != want {
			t.Errorf("%s = %#v, want %#v", key, body[key], want)
		}
	}
	draft, _ := body["draft"].(map[string]any)
	if draft["draftRevision"] != float64(1) || len(draft["itinerary"].([]any)) != 0 {
		t.Errorf("draft = %#v, want revision 1 and no itinerary", draft)
	}
	inputs, _ := body["inputs"].(map[string]any)
	participants, _ := inputs["participants"].([]any)
	if inputs["scope"] != "individual" || inputs["group"] != nil || inputs["individualBudgetVnd"] != float64(1_000_000) || len(participants) != 1 ||
		participants[0].(map[string]any)["participantId"] != linhID || participants[0].(map[string]any)["isCreator"] != true {
		t.Errorf("inputs = %#v", inputs)
	}
	place, _ := inputs["startingPlace"].(map[string]any)
	if place["placeId"] != "p017" || place["available"] != true || place["indoorOutdoor"] != "outdoor" {
		t.Errorf("startingPlace = %#v", place)
	}
	evaluation, _ := body["evaluation"].(map[string]any)
	if budget, _ := evaluation["budget"].(map[string]any); budget["kind"] != "individual" || budget["amountVnd"] != float64(1_000_000) {
		t.Errorf("budget = %#v, want the individual budget of 1000000", budget)
	}

	var storedID, creator, mode, state, request, storedDraft string
	var inputRevision, draftRevision int64
	var created, updated time.Time
	err := s.conn.QueryRow(s.ctx, `SELECT id::text, creator_id::text, mode, state, input_revision, draft_revision, request::text, draft::text, created_at, updated_at
		FROM planning_sessions`).Scan(&storedID, &creator, &mode, &state, &inputRevision, &draftRevision, &request, &storedDraft, &created, &updated)
	if err != nil {
		t.Fatal(err)
	}
	if storedID != id || creator != linhID || mode != "manual" || state != "open" || inputRevision != 1 || draftRevision != 1 {
		t.Fatalf("stored session = %s %s %s %s %d/%d", storedID, creator, mode, state, inputRevision, draftRevision)
	}
	if !created.Equal(updated) || !created.Equal(time.Date(2026, time.December, 7, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("created_at %v, updated_at %v; want both 2026-12-07 03:00 UTC", created, updated)
	}
	var document planning.RequestDocument
	if err := json.Unmarshal([]byte(request), &document); err != nil || document.V != 1 || document.StartingPlaceID != "p017" ||
		len(document.Days) != 2 || *document.IndividualBudgetVnd != 1_000_000 || len(document.ParticipantIDs) != 1 || document.ParticipantIDs[0] != linhID {
		t.Fatalf("stored request = %s, err %v", request, err)
	}
	if storedDraft != `{"v": 1, "itinerary": []}` {
		t.Fatalf("stored draft = %s, want an empty itinerary", storedDraft)
	}

	if events := s.count("planning_events"); events != 1 {
		t.Fatalf("events = %d, want exactly the start event", events)
	}
	var kind, detail string
	var sequence, eventInput, eventDraft int64
	var occurred time.Time
	if err := s.conn.QueryRow(s.ctx, `SELECT sequence_no, kind, input_revision, draft_revision, occurred_at, detail::text FROM planning_events WHERE session_id = $1`, id).
		Scan(&sequence, &kind, &eventInput, &eventDraft, &occurred, &detail); err != nil {
		t.Fatal(err)
	}
	if sequence != 1 || kind != "planning_started" || eventInput != 1 || eventDraft != 1 || !occurred.Equal(created) || detail != "{}" {
		t.Fatalf("event = %d %s %d/%d at %v detail %s", sequence, kind, eventInput, eventDraft, occurred, detail)
	}
	for _, personal := range []string{"Linh", "linh@example.test", "500000", linhID} {
		if strings.Contains(detail, personal) {
			t.Fatalf("event detail %s holds %q", detail, personal)
		}
	}
	if len(s.forecasts.requests) != 0 {
		t.Fatalf("forecast requests = %v; an empty draft needs none", s.forecasts.requests)
	}
}

// FEAT-004-T04.5-AC-02: a signed-out request, an invalid token and an account
// that is not an active member never create anything.
func TestStartIsDeniedBeforeAnyLookup(t *testing.T) {
	s := newStartServer(t)
	response := s.post(t, "", "application/json", startBody(twoDays, budget))
	s.documented(t, "401", response)
	if got := problemType(t, response); got != "invalid-access-token" {
		t.Fatalf("signed out: problem = %q", got)
	}
	request := httptest.NewRequest(http.MethodPost, "/planning-sessions", strings.NewReader(startBody(twoDays, budget)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer not-a-token")
	invalid := httptest.NewRecorder()
	s.router.ServeHTTP(invalid, request)
	s.documented(t, "401", invalid)

	for name, account := range map[string]string{"suspended": suspendedID, "pending": pendingID, "business": businessID, "administrator": adminID} {
		t.Run(name, func(t *testing.T) {
			response := s.post(t, account, "application/json", startBody(twoDays, budget))
			s.documented(t, "403", response)
			if got := problemType(t, response); got != "access-denied" {
				t.Fatalf("problem = %q, want access-denied", got)
			}
		})
	}
	s.nothingStored(t)
}

// FEAT-004-T04.5-AC-03: each invalid input of AC-005 is a 422 with its field
// pointer, and nothing is created.
func TestStartRejectsInvalidInputsAndCreatesNothing(t *testing.T) {
	s := newStartServer(t)
	cases := []struct {
		name, body, pointer string
	}{
		{"first date before today", startBody(`[{"date":"2026-12-06","opensAtMinute":480,"closesAtMinute":1260},{"date":"2026-12-07","opensAtMinute":480,"closesAtMinute":1260}]`, budget), "/days/0/date"},
		{"eight dates", startBody(week("2026-12-12", 8), budget), "/days"},
		{"first date more than 365 days ahead", startBody(`[{"date":"2027-12-08","opensAtMinute":480,"closesAtMinute":1260}]`, budget), "/days/0/date"},
		{"window closing before it opens", startBody(`[{"date":"2026-12-12","opensAtMinute":1260,"closesAtMinute":480}]`, budget), "/days/0/closesAtMinute"},
		{"window longer than 24 hours", startBody(`[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1921}]`, budget), "/days/0/closesAtMinute"},
		{"window overlapping the next date's", startBody(`[{"date":"2026-12-12","opensAtMinute":1080,"closesAtMinute":1620},{"date":"2026-12-13","opensAtMinute":120,"closesAtMinute":1260}]`, budget), "/days/0/closesAtMinute"},
		{"budget of 999", startBody(twoDays, `,"individualBudgetVnd":999`), "/individualBudgetVnd"},
		{"budget of 1,000,000,001", startBody(twoDays, `,"individualBudgetVnd":1000000001`), "/individualBudgetVnd"},
		{"starting place outside the release", strings.Replace(startBody(twoDays, budget), `"p017"`, `"p999"`, 1), "/startingPlaceId"},
		{"missing budget", startBody(twoDays, ``), "/individualBudgetVnd"},
		{"group ID with an individual trip", strings.Replace(startBody(twoDays, budget), `"scope":"individual"`, `"scope":"individual","groupId":"0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51"`, 1), "/groupId"},
		{"non-consecutive dates", startBody(`[{"date":"2026-12-12","opensAtMinute":480,"closesAtMinute":1260},{"date":"2026-12-14","opensAtMinute":480,"closesAtMinute":1260}]`, budget), "/days/1/date"},
		{"unknown field", strings.Replace(startBody(twoDays, budget), `"scope"`, `"currency":"VND","scope"`, 1), "/currency"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			response := s.post(t, linhID, "application/json", c.body)
			s.documented(t, "422", response)
			if got := problemType(t, response); got != "invalid-input" {
				t.Fatalf("problem = %q, want invalid-input", got)
			}
			if got := pointers(t, response); !containsPointer(got, c.pointer) {
				t.Fatalf("pointers = %v, want %s", got, c.pointer)
			}
			s.nothingStored(t)
		})
	}
}

func containsPointer(list []string, pointer string) bool {
	for _, item := range list {
		if item == pointer {
			return true
		}
	}
	return false
}

// FEAT-004-T04.5-AC-03: each bound of AC-006 is stored and returned as sent.
func TestStartAcceptsEveryBoundAndStoresIt(t *testing.T) {
	s := newStartServer(t)
	cases := []struct{ name, body string }{
		{"starting today", startBody(week("2026-12-07", 1), budget)},
		{"covering seven dates", startBody(week("2026-12-12", 7), budget)},
		{"365 days ahead", startBody(week("2027-12-07", 1), budget)},
		{"a window from 18:00 to 02:00 the next day", startBody(`[{"date":"2026-12-12","opensAtMinute":1080,"closesAtMinute":1560}]`, budget)},
		{"a budget of 1,000", startBody(twoDays, `,"individualBudgetVnd":1000`)},
		{"a budget of 1,000,000,000", startBody(twoDays, `,"individualBudgetVnd":1000000000`)},
	}
	for index, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			response := s.post(t, linhID, "application/json", c.body)
			s.documented(t, "201", response)
			var sent, returned struct {
				Days   []map[string]any `json:"days"`
				Budget *int64           `json:"individualBudgetVnd"`
				Inputs struct {
					Days   []map[string]any `json:"days"`
					Budget *int64           `json:"individualBudgetVnd"`
				} `json:"inputs"`
			}
			if err := json.Unmarshal([]byte(c.body), &sent); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(response.Body.Bytes(), &returned); err != nil {
				t.Fatal(err)
			}
			if len(returned.Inputs.Days) != len(sent.Days) || *returned.Inputs.Budget != *sent.Budget {
				t.Fatalf("returned inputs %+v, sent %+v", returned.Inputs, sent)
			}
			for i, day := range sent.Days {
				for key, want := range day {
					if returned.Inputs.Days[i][key] != want {
						t.Fatalf("day %d %s = %v, want %v", i, key, returned.Inputs.Days[i][key], want)
					}
				}
			}
			if got := s.count("planning_sessions"); got != index+1 {
				t.Fatalf("sessions = %d, want %d", got, index+1)
			}
		})
	}
}

// FEAT-004-T04.5-AC-04: with no active release a valid start and one with an
// invalid budget are both unavailable, and a bad media type or malformed JSON
// is answered before the release is checked.
func TestStartWithoutAnActiveReleaseCreatesNothing(t *testing.T) {
	s := newServerWith(t, false)
	for name, body := range map[string]string{
		"valid":          startBody(twoDays, budget),
		"invalid budget": startBody(twoDays, `,"individualBudgetVnd":999`),
	} {
		t.Run(name, func(t *testing.T) {
			response := s.post(t, linhID, "application/json", body)
			s.documented(t, "503", response)
			if got := problemType(t, response); got != "places-unavailable" {
				t.Fatalf("problem = %q, want places-unavailable", got)
			}
			s.nothingStored(t)
		})
	}
	s.documented(t, "415", s.post(t, linhID, "text/plain", startBody(twoDays, budget)))
	s.documented(t, "400", s.post(t, linhID, "application/json", `{"scope":`))
	s.nothingStored(t)
}

// openSessions stores n open sessions of Linh.
func (s *startServer) openSessions(n int) {
	s.t.Helper()
	s.exec(`INSERT INTO planning_sessions (id, creator_id, mode, state, input_revision, draft_revision, request, draft, created_at, updated_at)
		SELECT gen_random_uuid(), $1, 'manual', 'open', 1, 1, '{"v": 1}', '{"v": 1, "itinerary": []}', now(), now() FROM generate_series(1, $2)`, linhID, n)
}

func (s *startServer) openCount() int {
	s.t.Helper()
	var n int
	if err := s.conn.QueryRow(s.ctx, `SELECT count(*) FROM planning_sessions WHERE creator_id = $1 AND state = 'open'`, linhID).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

// FEAT-004-T04.5-AC-05: a creator with 20 open sessions cannot start another,
// and cancelling one lets the next start.
func TestStartIsRefusedAtTheOpenSessionLimit(t *testing.T) {
	s := newStartServer(t)
	s.openSessions(20)
	response := s.post(t, linhID, "application/json", startBody(twoDays, budget))
	s.documented(t, "409", response)
	if got := problemType(t, response); got != "open-session-limit" {
		t.Fatalf("problem = %q, want open-session-limit", got)
	}
	if sessions, events := s.count("planning_sessions"), s.count("planning_events"); sessions != 20 || events != 0 {
		t.Fatalf("sessions = %d, events = %d; want the 20 existing sessions and no event", sessions, events)
	}

	s.exec(`UPDATE planning_sessions SET state = 'cancelled' WHERE id = (SELECT id FROM planning_sessions LIMIT 1)`)
	s.documented(t, "201", s.post(t, linhID, "application/json", startBody(twoDays, budget)))
	if got := s.openCount(); got != 20 {
		t.Fatalf("open sessions = %d, want 20 after the new start", got)
	}
}

// FEAT-004-T04.5-AC-05: repeats probe P1 through the backend. With 19 open
// sessions, two concurrent starts leave exactly 20 open. The creator's
// advisory lock is held first, so both starts have to wait for it, which a
// start that skipped the lock would not.
func TestConcurrentStartsLeaveExactlyTheLimit(t *testing.T) {
	s := newStartServer(t)
	s.openSessions(19)

	tx, err := s.pool.Begin(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(s.ctx, `SELECT pg_advisory_xact_lock(hashtextextended('planning-open:' || $1::text, 0))`, linhID); err != nil {
		t.Fatal(err)
	}

	results := make(chan *httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { results <- s.post(t, linhID, "application/json", startBody(twoDays, budget)) })
	}
	select {
	case response := <-results:
		_ = tx.Rollback(s.ctx)
		t.Fatalf("a start finished while the creator's lock was held: %d %s", response.Code, response.Body.String())
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(s.ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	close(results)

	statuses := map[int]int{}
	for response := range results {
		statuses[response.Code]++
		if response.Code == http.StatusConflict && problemType(t, response) != "open-session-limit" {
			t.Fatalf("the refused start = %s", response.Body.String())
		}
	}
	if statuses[http.StatusCreated] != 1 || statuses[http.StatusConflict] != 1 {
		t.Fatalf("statuses = %v, want one 201 and one 409", statuses)
	}
	if got := s.openCount(); got != 20 {
		t.Fatalf("open sessions = %d, want exactly 20", got)
	}
	if got := s.count("planning_events"); got != 1 {
		t.Fatalf("events = %d, want one for the accepted start", got)
	}
}

// FEAT-004-T04.5-AC-02: a suspension that commits before the start takes its
// account lock is honored, because the start rechecks eligibility under the
// lock instead of trusting the earlier authentication.
func TestStartRechecksEligibilityUnderTheAccountLock(t *testing.T) {
	s := newStartServer(t)
	tx, err := s.pool.Begin(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(s.ctx, `UPDATE accounts SET status = 'suspended' WHERE id = $1`, linhID); err != nil {
		t.Fatal(err)
	}
	// The access token was issued while Linh was active, and the suspension has
	// not committed, so authentication still admits her and the start blocks on
	// her account row.
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- s.post(t, linhID, "application/json", startBody(twoDays, budget)) }()
	select {
	case response := <-done:
		_ = tx.Rollback(s.ctx)
		t.Fatalf("the start finished before the suspension ended: %d", response.Code)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(s.ctx); err != nil {
		t.Fatal(err)
	}
	response := <-done
	s.documented(t, "403", response)
	s.nothingStored(t)
}

// FEAT-004-T04.5-AC-06: a failure of the database is a generic 500 problem
// that reveals nothing, carries no-store, and leaves nothing stored.
func TestStartFailureIsGenericAndStoresNothing(t *testing.T) {
	s := newStartServer(t)
	s.exec(`ALTER TABLE planning_events RENAME TO planning_events_gone`)
	response := s.post(t, linhID, "application/json", startBody(twoDays, budget))
	s.documented(t, "500", response)
	if strings.Contains(response.Body.String(), "planning_events") {
		t.Fatalf("response reveals %s", response.Body.String())
	}
	if got := s.count("planning_sessions"); got != 0 {
		t.Fatalf("sessions = %d, want the failed start rolled back", got)
	}
}
