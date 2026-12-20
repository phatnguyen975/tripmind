//go:build integration && livecontract

package planningintegration

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
)

var runPostman = flag.Bool("postman", false, "run the isolated Itinerary Planning Postman scenario")

const (
	liveWebOrigin = "http://127.0.0.1:5173"
	livePassword  = "contract-fixture"

	openMeteoHost        = "api.open-meteo.com"
	liveIndoorStopPlace  = "p001"
	liveOutdoorStopPlace = "p015"
)

// ict is Vietnam's fixed offset, the zone Itinerary Planning dates use.
var liveICT = time.FixedZone("ICT", 7*3600)

// tripDay is the civil date that many days after today in Vietnam. The server
// runs on the real clock, so trip dates derive from the run date and stay
// inside the seven-day forecast horizon.
func tripDay(daysFromToday int) string {
	return time.Now().In(liveICT).AddDate(0, 0, daysFromToday).Format(time.DateOnly)
}

// forecastStub is a controlled Open-Meteo. It stands in for the process
// default transport, which the product's Open-Meteo client uses because it sets
// none, answers the provider's host with a forecast of little rain and records
// each such request. Every other host goes through unchanged, so the suite
// makes no external network call.
type forecastStub struct {
	next http.RoundTripper

	mu       sync.Mutex
	requests []string
}

func installForecastStub(t *testing.T) *forecastStub {
	t.Helper()
	stub := &forecastStub{next: http.DefaultTransport}
	http.DefaultTransport = stub
	t.Cleanup(func() { http.DefaultTransport = stub.next })
	return stub
}

func (f *forecastStub) RoundTrip(req *http.Request) (*http.Response, error) {
	if !strings.EqualFold(req.URL.Hostname(), openMeteoHost) {
		return f.next.RoundTrip(req)
	}
	f.mu.Lock()
	f.requests = append(f.requests, req.URL.String())
	f.mu.Unlock()
	var times []string
	var rain []int
	start := time.Now().In(liveICT).Truncate(24 * time.Hour)
	for day := range 9 {
		for hour := range 24 {
			times = append(times, start.AddDate(0, 0, day).Add(time.Duration(hour)*time.Hour).Format("2006-01-02T15:04"))
			rain = append(rain, 10)
		}
	}
	body, _ := json.Marshal(map[string]any{
		"latitude": 10.78, "longitude": 106.7,
		"hourly": map[string]any{"time": times, "precipitation_probability": rain},
	})
	return &http.Response{
		StatusCode: http.StatusOK, Status: "200 OK", Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header:  http.Header{"Content-Type": {"application/json"}},
		Body:    io.NopCloser(bytes.NewReader(body)),
		Request: req,
	}, nil
}

func (f *forecastStub) requested() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

// liveServer is the production HTTP handler on loopback over a disposable
// PostgreSQL 18 database with the hcm-r1 release and the holiday calendars
// published, and a controlled forecast.
type liveServer struct {
	*store
	url       string
	tokens    accounts.AccessTokens
	forecast  *forecastStub
	contracts *contractschema.Contracts
}

func newLiveServer(t *testing.T, seed func(*store), agentMode bool) *liveServer {
	t.Helper()
	s := newStore(t)
	s.publishRelease(release1())
	s.publishCalendars()
	seed(s)
	forecast := installForecastStub(t)

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{
		"DATABASE_URL":                 s.database.DSN,
		"ACCESS_TOKEN_SIGNING_KEY":     base64.StdEncoding.EncodeToString(key),
		"REGISTRATION_REF_SIGNING_KEY": randomKey(t),
		"ACTIVATION_CODE_DIGEST_KEY":   randomKey(t),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1",
	}
	if agentMode {
		values["AGENT_MODE_ENABLED"] = "true"
		values["AGENT_MODEL_PROFILE_VERSION"] = "live-contract-profile-v1"
		values["AGENT_PENDING_LIMIT"] = "1"
	}
	handler, closeHandler, err := bootstrap.NewHandler(s.ctx, func(name string) string { return values[name] }, liveWebOrigin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeHandler)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &liveServer{
		store: s, url: server.URL, tokens: accounts.NewAccessTokens(key), forecast: forecast,
		contracts: contractschema.New(t),
	}
}

func randomKey(t *testing.T) string {
	t.Helper()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(key[:])
}

// liveResponse is a response read over HTTP.
type liveResponse struct {
	status int
	header http.Header
	body   []byte
}

func (r liveResponse) json(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(r.body, &out); err != nil {
		t.Fatalf("body %q: %v", r.body, err)
	}
	return out
}

// call sends a request over HTTP as the account, or signed out when it is
// empty. Headers are given as "Name: value".
func (l *liveServer) call(t *testing.T, account, method, target, body string, headers ...string) liveResponse {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, l.url+target, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept-Language", "en")
	if account != "" {
		raw, err := l.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	for _, header := range headers {
		name, value, _ := strings.Cut(header, ": ")
		request.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return liveResponse{status: response.StatusCode, header: response.Header, body: raw}
}

// conforms checks a response against the pinned contract of the operation:
// the documented status, media type, Cache-Control and schema. Every success
// and every RFC 9457 problem of the suite goes through it.
func (l *liveServer) conforms(t *testing.T, r liveResponse, item, method string, status int) {
	t.Helper()
	want := l.contracts.ResponseOf(t, item, method, strconv.Itoa(status))
	if r.status != status {
		t.Fatalf("%s %s = %d, want %d; body %s", method, item, r.status, status, r.body)
	}
	if got := r.header.Get("Content-Type"); !strings.HasPrefix(got, want.MediaType) {
		t.Fatalf("%s %s %d: media type = %q, want %q", method, item, status, got, want.MediaType)
	}
	if got := r.header.Get("Cache-Control"); got != "no-store" || got != want.CacheControl {
		t.Fatalf("%s %s %d: Cache-Control = %q, want no-store (documented %q)", method, item, status, got, want.CacheControl)
	}
	if err := l.contracts.Validate(t, want, r.body); err != nil {
		t.Fatalf("%s %s %d does not match the contract: %v\n%s", method, item, status, err, r.body)
	}
}

// conformsStream checks a progress stream against the pinned contract: the
// documented status, media type and Cache-Control, and every event.
func (l *liveServer) conformsStream(t *testing.T, r liveResponse) {
	t.Helper()
	want := l.contracts.ResponseOf(t, agentEventsItem, "get", "200")
	if r.status != http.StatusOK {
		t.Fatalf("stream = %d, want 200; body %s", r.status, r.body)
	}
	if got := r.header.Get("Content-Type"); got != want.MediaType || got != contractschema.EventStream {
		t.Fatalf("stream media type = %q, documented %q", got, want.MediaType)
	}
	if got := r.header.Get("Cache-Control"); got != "no-store" || got != want.CacheControl {
		t.Fatalf("stream Cache-Control = %q, want no-store (documented %q)", got, want.CacheControl)
	}
	if err := l.contracts.ValidateEvents(t, want, progressEvents, r.body); err != nil {
		t.Fatalf("stream does not match the contract: %v\n%s", err, r.body)
	}
}

// TestLiveContracts checks Itinerary Planning over HTTP against the OpenAPI
// contract, and, with -args -postman, runs the Postman scenario against a second
// isolated backend.
func TestLiveContracts(t *testing.T) {
	t.Run("conformance", testPlanningConformance)
	t.Run("agent workspace", testLiveAgentWorkspace)
	t.Run("agent start", testLiveAgentStart)
	t.Run("agent result", testLiveAgentResult)
	t.Run("agent save", testLiveAgentSave)
	t.Run("shared schedule editing", testLiveSharedScheduleEditing)
	t.Run("postman", testPlanningPostman)
}

const agentStartsItem = "paths/planning/agent-runs.yaml"

func testLiveAgentStart(t *testing.T) {
	l := newLiveServer(t, func(s *store) { s.seedGroup(3_000_000) }, true)
	work := l.call(t, linhID, http.MethodPost, "/planning-sessions", startBody(week(tripDay(2), 1), budget+`,"mode":"agent"`))
	l.conforms(t, work, sessionsPathItem, "post", http.StatusCreated)
	path := work.header.Get("Location") + "/agent-runs"
	key := "Idempotency-Key: " + strings.Repeat("a", 16)
	first := l.call(t, linhID, http.MethodPost, path, `{"inputRevision":1}`, key)
	l.conforms(t, first, agentStartsItem, "post", http.StatusAccepted)
	location := first.header.Get("Location")
	if location != path+"/"+first.json(t)["runId"].(string) {
		t.Fatalf("unexpected Start Location %q", location)
	}
	replay := l.call(t, linhID, http.MethodPost, path, `{"inputRevision":1,"language":"vi"}`, key)
	l.conforms(t, replay, agentStartsItem, "post", http.StatusOK)
	if replay.header.Get("Location") != location || l.store.count("agent_runs") != 1 {
		t.Fatal("matching replay did not return the original run")
	}
	loaded := l.call(t, linhID, http.MethodGet, location, "")
	l.conforms(t, loaded, agentRunItem, "get", http.StatusOK)
	if !bytes.Equal(replay.body, loaded.body) || !bytes.Equal(first.body, replay.body) {
		t.Fatal("Start and GET projected different queued snapshots")
	}
	freshKey := "Idempotency-Key: " + strings.Repeat("b", 16)
	for _, tc := range []struct {
		name, actor, path, body, key, problem string
		status                                int
	}{
		{"signed out", "", path, `{"inputRevision":1}`, key, "", 401},
		{"unreadable workspace", minhID, path, `{"inputRevision":1}`, key, "planning-session-not-found", 404},
		{"unknown workspace", linhID, "/planning-sessions/" + unknownID + "/agent-runs", `{"inputRevision":1}`, key, "planning-session-not-found", 404},
		{"malformed JSON", linhID, path, `{"inputRevision":`, key, "invalid-json", 400},
		{"missing key", linhID, path, `{"inputRevision":1}`, "", "invalid-idempotency-key", 400},
		{"bad key", linhID, path, `{"inputRevision":1}`, "Idempotency-Key: short", "invalid-idempotency-key", 400},
		{"invalid fields", linhID, path, `{"inputRevision":0,"language":"fr","actor":"other"}`, key, "invalid-input", 422},
		{"missing revision", linhID, path, `{}`, key, "invalid-input", 422},
		{"bound key", linhID, path, `{"inputRevision":1,"language":"en"}`, key, "idempotency-key-reused", 409},
		{"stale revision", linhID, path, `{"inputRevision":2}`, freshKey, "planning-revision-stale", 409},
		{"queue full", linhID, path, `{"inputRevision":1}`, freshKey, "agent-queue-unavailable", 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var headers []string
			if tc.key != "" {
				headers = append(headers, tc.key)
			}
			response := l.call(t, tc.actor, http.MethodPost, tc.path, tc.body, headers...)
			l.conforms(t, response, agentStartsItem, "post", tc.status)
			if tc.problem != "" && response.json(t)["type"] != "urn:tripmind:problem:"+tc.problem {
				t.Fatalf("unexpected problem: %s", response.body)
			}
		})
	}
	wrongMedia := l.call(t, linhID, http.MethodPost, path, `{"inputRevision":1}`, key, "Content-Type: text/plain")
	l.conforms(t, wrongMedia, agentStartsItem, "post", http.StatusUnsupportedMediaType)
	checkRefusal := func(target string, status int, problem string) {
		t.Helper()
		response := l.call(t, linhID, http.MethodPost, target, `{"inputRevision":1}`, freshKey)
		l.conforms(t, response, agentStartsItem, "post", status)
		if response.json(t)["type"] != "urn:tripmind:problem:"+problem {
			t.Fatalf("unexpected problem: %s", response.body)
		}
	}
	manual := l.call(t, linhID, http.MethodPost, "/planning-sessions", startBody(week(tripDay(2), 1), budget))
	l.conforms(t, manual, sessionsPathItem, "post", http.StatusCreated)
	checkRefusal(manual.header.Get("Location")+"/agent-runs", 409, "planning-mode-conflict")
	group := l.call(t, linhID, http.MethodPost, "/planning-sessions",
		`{"scope":"group","groupId":"`+groupID+`","days":`+week(tripDay(2), 1)+`,"startingPlaceId":"p017","mode":"agent"}`)
	l.conforms(t, group, sessionsPathItem, "post", http.StatusCreated)
	groupPath := group.header.Get("Location") + "/agent-runs"
	l.store.exec(`UPDATE travel_groups SET budget_vnd = NULL WHERE id = $1`, groupID)
	checkRefusal(groupPath, 409, "group-budget-required")
	l.store.exec(`UPDATE travel_groups SET budget_vnd = 3000000 WHERE id = $1`, groupID)
	l.store.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, minhID)
	checkRefusal(groupPath, 409, "agent-trip-inputs-invalid")
	l.store.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, minhID)
	l.store.exec(`UPDATE checked_releases SET is_active = false WHERE is_active`)
	checkRefusal(groupPath, 503, "places-unavailable")
	l.store.exec(`UPDATE planning_sessions SET state = 'cancelled' WHERE id = $1`, group.json(t)["sessionId"])
	checkRefusal(groupPath, 409, "planning-session-closed")
	if l.store.count("agent_runs") != 1 || l.store.count("agent_run_events") != 1 {
		t.Fatal("rejected Start changed persisted run state")
	}
	workspacePath := work.header.Get("Location")
	cancel := l.call(t, linhID, http.MethodPost, workspacePath+"/cancellation", "")
	l.conforms(t, cancel, cancelItem, "post", http.StatusOK)
	if body := cancel.json(t); body["state"] != "cancelled" || body["evaluationStatus"] != "closed" {
		t.Fatalf("Agent cancellation response: %s", cancel.body)
	}
	history := l.call(t, linhID, http.MethodGet, location, "")
	l.conforms(t, history, agentRunItem, "get", http.StatusOK)
	if body := history.json(t); body["state"] != "cancelled" || body["outcome"].(map[string]any)["code"] != "cancelled" {
		t.Fatalf("cancelled run snapshot: %s", history.body)
	}
	// The run has ended, so its stream sends the snapshot and closes.
	events := location + "/events"
	streamed := l.call(t, linhID, http.MethodGet, events, "")
	l.conformsStream(t, streamed)
	if !bytes.Contains(streamed.body, append([]byte("data: "), history.body...)) {
		t.Fatalf("stream %s does not carry the snapshot %s", streamed.body, history.body)
	}
	signedOut := l.call(t, "", http.MethodGet, events, "")
	l.conforms(t, signedOut, agentEventsItem, "get", http.StatusUnauthorized)
	if got := signedOut.header.Get("WWW-Authenticate"); got != "Bearer" {
		t.Fatalf("WWW-Authenticate = %q, want Bearer", got)
	}
	for _, tc := range []struct{ actor, path, problem string }{
		{minhID, events, "planning-session-not-found"},
		{linhID, groupPath + strings.TrimPrefix(location, path) + "/events", "agent-run-not-found"},
	} {
		response := l.call(t, tc.actor, http.MethodGet, tc.path, "")
		l.conforms(t, response, agentEventsItem, "get", http.StatusNotFound)
		if response.json(t)["type"] != "urn:tripmind:problem:"+tc.problem {
			t.Fatalf("unexpected problem: %s", response.body)
		}
	}
	repeated := l.call(t, linhID, http.MethodPost, workspacePath+"/cancellation", "")
	l.conforms(t, repeated, cancelItem, "post", http.StatusConflict)
}

// testLiveAgentResult reads a run's result over HTTP. No server composes
// generation yet, so the store stands in for the proposal and generation work.
func testLiveAgentResult(t *testing.T) {
	l := newLiveServer(t, func(s *store) { s.seedGroup(3_000_000) }, true)
	work := l.call(t, linhID, http.MethodPost, "/planning-sessions",
		`{"scope":"group","groupId":"`+groupID+`","days":`+week(tripDay(2), 1)+`,"startingPlaceId":"p017","mode":"agent"}`)
	l.conforms(t, work, sessionsPathItem, "post", http.StatusCreated)
	started := l.call(t, linhID, http.MethodPost, work.header.Get("Location")+"/agent-runs", `{"inputRevision":1}`,
		"Idempotency-Key: "+strings.Repeat("c", 16))
	l.conforms(t, started, agentStartsItem, "post", http.StatusAccepted)
	runPath := started.header.Get("Location")
	resultPath := runPath + "/result"
	read := func(account, target string, status int) liveResponse {
		t.Helper()
		response := l.call(t, account, http.MethodGet, target, "")
		l.conforms(t, response, resultItem, "get", status)
		return response
	}
	if got := read(linhID, resultPath, http.StatusConflict).json(t)["type"]; got != "urn:tripmind:problem:agent-result-unavailable" {
		t.Fatalf("queued run result = %v", got)
	}
	read("", resultPath, http.StatusUnauthorized)
	read(minhID, resultPath, http.StatusNotFound)
	read(linhID, work.header.Get("Location")+"/agent-runs/"+unknownID+"/result", http.StatusNotFound)

	run := proposalRead{startServer: &startServer{store: l.store}, runID: started.json(t)["runId"].(string),
		work: postgres.PlanningAgentWork{Pool: l.store.pool, Now: time.Now}}
	commitProposal(t, l.store, run.work, groupProposal(planning.AgentProposalComplete, 10))
	// With a pending limit of one, one queued run of another workspace fills the
	// queue.
	other := l.call(t, linhID, http.MethodPost, "/planning-sessions", startBody(week(tripDay(2), 1), budget+`,"mode":"agent"`))
	l.conforms(t, other, sessionsPathItem, "post", http.StatusCreated)
	l.conforms(t, l.call(t, linhID, http.MethodPost, other.header.Get("Location")+"/agent-runs", `{"inputRevision":1}`,
		"Idempotency-Key: "+strings.Repeat("d", 16)), agentStartsItem, "post", http.StatusAccepted)
	for _, tc := range []struct {
		actor, body, problem string
		status               int
	}{
		{"", revisionJSON(1), "invalid-access-token", http.StatusUnauthorized},
		{linhID, `{}`, "invalid-input", http.StatusUnprocessableEntity},
		{linhID, revisionJSON(2), "agent-selection-stale", http.StatusConflict},
		{linhID, revisionJSON(1), "agent-queue-unavailable", http.StatusServiceUnavailable},
	} {
		refused := l.call(t, tc.actor, http.MethodPost, runPath+"/confirmation", tc.body)
		l.conforms(t, refused, confirmationItem, "post", tc.status)
		if got := refused.json(t)["type"]; got != "urn:tripmind:problem:"+tc.problem {
			t.Fatalf("confirmation problem = %v, want %s", got, tc.problem)
		}
	}
	l.conforms(t, l.call(t, linhID, http.MethodPost, other.header.Get("Location")+"/cancellation", ""),
		cancelItem, "post", http.StatusOK)
	confirmed := l.call(t, linhID, http.MethodPost, runPath+"/confirmation", revisionJSON(1))
	l.conforms(t, confirmed, confirmationItem, "post", http.StatusAccepted)
	// The result lies on the trip's date, which the adoption checks.
	claim, data := claimedRun(t, run)
	projection, day := readProjection(run, "invalid"), tripDay(2)
	for i := range projection.Stops {
		projection.Stops[i].Date = day
	}
	projection.Warnings[0].Date, projection.Violations[0].Date = day, day
	saveResult(t, run, claim, &data, "invalid", projection)
	if _, err := run.work.CommitAgentStage(run.ctx, claim, &data, planning.AgentRepairLimitReached.Progress()); err != nil {
		t.Fatal(err)
	}

	result := read(linhID, resultPath, http.StatusOK).json(t)
	if validationOf(result)["state"] != "invalid" || len(resultStops(result)) != 2 {
		t.Fatalf("live result = %v", result)
	}
	snapshot := l.call(t, linhID, http.MethodGet, runPath, "")
	l.conforms(t, snapshot, agentRunItem, "get", http.StatusOK)
	if body := snapshot.json(t); body["resultAvailable"] != true || body["actions"].(map[string]any)["adoptResult"] != true {
		t.Fatalf("live snapshot = %v", body)
	}

	// The creator opens the result as the draft, once.
	adoption := adoptionJSON(1, 1, int64(result["resultRevision"].(float64)))
	for _, status := range []int{http.StatusOK, http.StatusConflict} {
		response := l.call(t, linhID, http.MethodPost, resultPath+"/adoption", adoption)
		l.conforms(t, response, adoptionItem, "post", status)
	}
}

func testLiveAgentWorkspace(t *testing.T) {
	l := newLiveServer(t, func(s *store) { s.seedGroup(3_000_000) }, true)
	start := l.call(t, linhID, http.MethodPost, "/planning-sessions",
		`{"scope":"group","groupId":"`+groupID+`","days":`+week(tripDay(2), 1)+`,"startingPlaceId":"p017","mode":"agent"}`)
	l.conforms(t, start, sessionsPathItem, "post", http.StatusCreated)
	path := start.header.Get("Location")
	detail := l.call(t, linhID, http.MethodGet, path, "")
	l.conforms(t, detail, sessionItem, "get", http.StatusOK)
	if got := detail.json(t)["mode"]; got != "agent" {
		t.Fatalf("stored mode = %v, want agent", got)
	}
	missing := l.call(t, minhID, http.MethodGet, path, "")
	l.conforms(t, missing, sessionItem, "get", http.StatusNotFound)
	if got := l.store.count("agent_runs"); got != 0 {
		t.Fatalf("workspace creation added %d runs", got)
	}
	const runID = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"
	sessionID := start.json(t)["sessionId"].(string)
	l.store.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest,
		input_revision, input_snapshot, checked_release_id, model_profile_version, stage, state,
		stage_revision, progress_revision, progress_code, queued_at, admitted_at)
		VALUES ($1, $2, $3, 'snapshot-fixture', sha256('snapshot'::bytea), 1,
		'{"v":1,"language":"vi","private":"snapshot-fixture"}', $4, 'snapshot-fixture',
		'proposal', 'queued', 1, 1, 'queued', now(), now())`, runID, sessionID, linhID, l.store.releaseID("hcm-r1"))
	l.store.exec(`UPDATE planning_sessions SET current_run_id = $1 WHERE id = $2`, runID, sessionID)
	runPath := path + "/agent-runs/" + runID
	proposalPath := runPath + "/proposal"
	refused := func(account, target string, status int) {
		t.Helper()
		l.conforms(t, l.call(t, account, http.MethodGet, target, ""), proposalItem, "get", status)
	}
	refused(linhID, proposalPath, http.StatusConflict)
	refused(linhID, path+"/agent-runs/"+unknownID+"/proposal", http.StatusNotFound)
	refused("", proposalPath, http.StatusUnauthorized)
	refused(minhID, proposalPath, http.StatusNotFound)
	snapshot := l.call(t, linhID, http.MethodGet, runPath, "")
	l.conforms(t, snapshot, agentRunItem, "get", http.StatusOK)
	body := snapshot.json(t)
	if body["runId"] != runID || body["state"] != "queued" || body["progressRevision"] != float64(1) ||
		body["proposalAvailable"] != false || body["resultAvailable"] != false || body["outcome"] != nil ||
		body["selectionRevision"] != nil {
		t.Fatalf("queued snapshot = %#v", body)
	}
	for _, missing := range []string{path + "/agent-runs/bad-id", path + "/agent-runs/" + unknownID} {
		response := l.call(t, linhID, http.MethodGet, missing, "")
		l.conforms(t, response, agentRunItem, "get", http.StatusNotFound)
		if response.json(t)["type"] != "urn:tripmind:problem:agent-run-not-found" {
			t.Fatalf("invalid or missing run disclosed a different response: %s", response.body)
		}
	}
	l.conforms(t, l.call(t, "", http.MethodGet, runPath, ""), agentRunItem, "get", http.StatusUnauthorized)
	l.conforms(t, l.call(t, minhID, http.MethodGet, runPath, ""), agentRunItem, "get", http.StatusNotFound)
	another := l.call(t, linhID, http.MethodPost, "/planning-sessions", startBody(week(tripDay(2), 1), budget+`,"mode":"agent"`))
	l.conforms(t, another, sessionsPathItem, "post", http.StatusCreated)
	wrongSession := l.call(t, linhID, http.MethodGet, another.header.Get("Location")+"/agent-runs/"+runID, "")
	l.conforms(t, wrongSession, agentRunItem, "get", http.StatusNotFound)
	l.store.exec(`INSERT INTO agent_candidate_selections (run_id, selection_revision, proposal, pinned_place_ids, removed_place_ids)
		VALUES ($1, 1, '{}', '{}', '{}')`, runID)
	l.store.exec(`UPDATE agent_runs SET selection_revision = 1, progress_revision = 2, state = 'awaiting_confirmation' WHERE id = $1`, runID)
	current := l.call(t, linhID, http.MethodGet, runPath, "")
	l.conforms(t, current, agentRunItem, "get", http.StatusOK)
	if current.json(t)["actions"].(map[string]any)["confirmSelection"] != true {
		t.Fatalf("current selection is unavailable: %s", current.body)
	}
	// An unreadable selection is never presented or edited; a stored one is.
	selectionPath := runPath + "/selection"
	replaced := func(account, body string, status int) liveResponse {
		t.Helper()
		response := l.call(t, account, http.MethodPut, selectionPath, body)
		l.conforms(t, response, selectionItem, "put", status)
		return response
	}
	pin := selectionJSON(1, []string{"p001"}, nil)
	refused(linhID, proposalPath, http.StatusConflict)
	replaced(linhID, pin, http.StatusConflict)
	checked := groupProposal(planning.AgentProposalComplete, 8).StageOutput()
	stored, err := json.Marshal(checked.Data.Proposal)
	if err != nil {
		t.Fatal(err)
	}
	l.store.exec(`UPDATE agent_candidate_selections SET proposal = $2 WHERE run_id = $1`, runID, stored)
	l.store.exec(`UPDATE agent_runs SET input_snapshot = input_snapshot || jsonb_build_object('participants',
		jsonb_build_array(jsonb_build_object('ref', 'traveler-1', 'accountId', $2::text))) WHERE id = $1`, runID, linhID)
	proposal := l.call(t, linhID, http.MethodGet, proposalPath, "")
	l.conforms(t, proposal, proposalItem, "get", http.StatusOK)
	if body := proposal.json(t); body["kind"] != "complete" || len(body["candidates"].([]any)) != 8 ||
		strings.Contains(string(proposal.body), "snapshot-fixture") {
		t.Fatalf("proposal = %s", proposal.body)
	}
	replaced("", pin, http.StatusUnauthorized)
	replaced(minhID, pin, http.StatusNotFound)
	replaced(linhID, `{`, http.StatusBadRequest)
	replaced(linhID, selectionJSON(1, []string{"p999"}, nil), http.StatusUnprocessableEntity)
	if body := replaced(linhID, pin, http.StatusOK).json(t); body["selectionRevision"] != float64(2) {
		t.Fatalf("saved selection = %#v", body)
	}
	replaced(linhID, pin, http.StatusConflict)
	confirmed := func(account string, revision, status int) liveResponse {
		t.Helper()
		response := l.call(t, account, http.MethodPost, runPath+"/confirmation", revisionJSON(revision))
		l.conforms(t, response, confirmationItem, "post", status)
		return response
	}
	confirmed(minhID, 2, http.StatusNotFound)
	confirmed(linhID, 1, http.StatusConflict)
	accepted := confirmed(linhID, 2, http.StatusAccepted)
	if body := accepted.json(t); accepted.header.Get("Location") != runPath || body["phase"] != "generation" {
		t.Fatalf("confirmation = %#v at %q", body, accepted.header.Get("Location"))
	}
	confirmed(linhID, 2, http.StatusOK)
	written := l.store.count("agent_run_events")
	if written != 2 {
		t.Fatalf("selection writes recorded %d events, want 2", written)
	}
	l.store.exec(`UPDATE agent_runs SET state = 'cancelled', progress_revision = 3, outcome_code = 'superseded',
		progress_code = 'finished', finished_at = now() WHERE id = $1`, runID)
	const newerRun = "225c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13"
	l.store.exec(`INSERT INTO agent_runs (id, session_id, actor_id, start_key, start_digest, input_revision,
		input_snapshot, checked_release_id, model_profile_version, stage, state, stage_revision,
		progress_revision, progress_code, queued_at, admitted_at)
		SELECT $2, session_id, actor_id, 'newer-fixture', sha256('newer'::bytea), input_revision, input_snapshot,
			checked_release_id, model_profile_version, 'proposal', 'queued', 1, 1, 'queued', now(), now()
		FROM agent_runs WHERE id = $1`, runID, newerRun)
	l.store.exec(`UPDATE planning_sessions SET current_run_id = $3, draft_run_id = $1 WHERE id = $2`, runID, sessionID, newerRun)
	workspace := l.call(t, linhID, http.MethodGet, path, "")
	l.conforms(t, workspace, sessionItem, "get", http.StatusOK)
	if body := workspace.json(t); body["currentRunId"] != newerRun || body["draftRunId"] != runID {
		t.Fatalf("current run and draft provenance were conflated: %s", workspace.body)
	}
	for _, language := range []string{"en", "vi"} {
		history := l.call(t, linhID, http.MethodGet, runPath, "", "Accept-Language: "+language)
		l.conforms(t, history, agentRunItem, "get", http.StatusOK)
		old := history.json(t)
		for _, action := range old["actions"].(map[string]any) {
			if action != false {
				t.Fatalf("historical action enabled: %s", history.body)
			}
		}
		outcome := old["outcome"].(map[string]any)
		english := outcome["message"] == "A newer planning run replaced this run."
		if old["proposalAvailable"] != true || old["progressRevision"] != float64(3) ||
			outcome["code"] != "superseded" || english != (language == "en") {
			t.Fatalf("historical snapshot: %s", history.body)
		}
	}
	if l.store.count("agent_runs") != 2 || l.store.count("agent_run_events") != written {
		t.Fatal("reading run snapshots changed persisted work")
	}
	patched := l.call(t, linhID, http.MethodPatch, path, change(1, `"days":`+week(tripDay(3), 1)))
	l.conforms(t, patched, sessionItem, "patch", http.StatusOK)
	if body := patched.json(t); body["draftRunId"] != runID || body["inputRevision"] != float64(2) {
		t.Fatalf("input edit did not retain draft provenance: %s", patched.body)
	}
	fenced := l.call(t, linhID, http.MethodGet, path+"/agent-runs/"+newerRun, "")
	l.conforms(t, fenced, agentRunItem, "get", http.StatusOK)
	if body := fenced.json(t); body["state"] != "cancelled" || body["outcome"].(map[string]any)["code"] != "inputsChanged" {
		t.Fatalf("input edit did not invalidate pending work: %s", fenced.body)
	}
	l.store.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, linhID)
	l.conforms(t, l.call(t, linhID, http.MethodGet, runPath, ""), agentRunItem, "get", http.StatusForbidden)
	refused(linhID, proposalPath, http.StatusForbidden)
	replaced(linhID, pin, http.StatusForbidden)
	l.store.exec(`UPDATE accounts SET status = 'active' WHERE id = $1`, linhID)
	l.store.exec(`UPDATE travel_groups SET organizer_account_id = $1 WHERE id = $2`, minhID, groupID)
	l.store.exec(`DELETE FROM group_memberships WHERE account_id = $1 AND group_id = $2`, linhID, groupID)
	l.conforms(t, l.call(t, linhID, http.MethodGet, runPath, ""), agentRunItem, "get", http.StatusNotFound)
}

// testLiveAgentSave saves the draft of a confirmed Agent run over HTTP. No
// server composes generation here, so the store stands in for the proposal and
// the published draft.
func testLiveAgentSave(t *testing.T) {
	l := newLiveServer(t, func(s *store) { s.seedGroup(3_000_000) }, true)
	day := tripDay(2)
	work := l.call(t, linhID, http.MethodPost, "/planning-sessions",
		`{"scope":"group","groupId":"`+groupID+`","days":`+week(day, 1)+`,"startingPlaceId":"p017","mode":"agent"}`)
	l.conforms(t, work, sessionsPathItem, "post", http.StatusCreated)
	sessionPath := work.header.Get("Location")
	sessionID := work.json(t)["sessionId"].(string)
	empty := l.call(t, linhID, http.MethodPatch, sessionPath, change(1, `"participantIds":[]`))
	l.conforms(t, empty, sessionItem, "patch", http.StatusUnprocessableEntity)

	started := l.call(t, linhID, http.MethodPost, sessionPath+"/agent-runs", `{"inputRevision":1}`,
		"Idempotency-Key: "+strings.Repeat("e", 16))
	l.conforms(t, started, agentStartsItem, "post", http.StatusAccepted)
	runID := started.json(t)["runId"].(string)
	run := proposalRead{startServer: &startServer{store: l.store}, runID: runID,
		work: postgres.PlanningAgentWork{Pool: l.pool, Now: time.Now}}
	commitProposal(t, l.store, run.work, groupProposal(planning.AgentProposalComplete, 10))
	l.conforms(t, l.call(t, linhID, http.MethodPost, sessionPath+"/agent-runs/"+runID+"/confirmation", revisionJSON(1)),
		confirmationItem, "post", http.StatusAccepted)
	// The selling release has the checked options that an Agent stop must select.
	l.publishRelease(sellingRelease("hcm-r2", nil))
	draft := strings.Replace(twoStopDraft(runID, 2, 3), "2026-12-12", day, 1)
	l.exec(`UPDATE planning_sessions SET draft = $2::jsonb, draft_run_id = $3 WHERE id = $1`, sessionID, draft, runID)

	review := l.reviewLive(t, linhID, sessionID)
	if !review.saveable {
		t.Fatalf("the Agent draft is not saveable: %v", review.violations)
	}
	const key = "live-agent-save-key-0001"
	save := func(account string, status int) liveResponse {
		t.Helper()
		response := l.call(t, account, http.MethodPost, "/schedules", review.body(sessionID), "Idempotency-Key: "+key)
		l.conforms(t, response, schedulesItem, "post", status)
		return response
	}
	save(minhID, http.StatusNotFound)
	saved := save(linhID, http.StatusCreated)
	if replay := save(linhID, http.StatusOK); replay.json(t)["scheduleId"] != saved.json(t)["scheduleId"] {
		t.Fatalf("replay = %s, saved = %s", replay.body, saved.body)
	}

	// A cancelled Agent session is never saved.
	closed := l.call(t, linhID, http.MethodPost, "/planning-sessions", startBody(week(day, 1), budget+`,"mode":"agent"`))
	l.conforms(t, closed, sessionsPathItem, "post", http.StatusCreated)
	l.conforms(t, l.call(t, linhID, http.MethodPost, closed.header.Get("Location")+"/cancellation", ""),
		cancelItem, "post", http.StatusOK)
	review.input, review.draft = 1, 1
	refused := l.call(t, linhID, http.MethodPost, "/schedules", review.body(closed.json(t)["sessionId"].(string)),
		"Idempotency-Key: live-agent-save-key-0002")
	l.conforms(t, refused, schedulesItem, "post", http.StatusConflict)
	if got := refused.json(t)["type"]; got != "urn:tripmind:problem:planning-session-closed" {
		t.Fatalf("Save of a cancelled session = %s", refused.body)
	}
	if got := l.count("schedules"); got != 1 {
		t.Fatalf("schedules = %d, want 1", got)
	}
}

const agentRunItem = "paths/planning/agent-run.yaml"

func testPlanningConformance(t *testing.T) {
	l := newLiveServer(t, func(s *store) {
		s.seedGroup(3_000_000)
		s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'bao-live@planning.test', 'Bao', 'member', 'active', 'h', now())`, baoID)
	}, false)
	first := tripDay(2)
	days := week(first, 2)

	// An individual start and a group start.
	start := l.call(t, linhID, http.MethodPost, "/planning-sessions", startBody(days, budget))
	l.conforms(t, start, sessionsPathItem, "post", http.StatusCreated)
	linhSession := start.json(t)["sessionId"].(string)
	disabledStart := l.call(t, linhID, http.MethodPost, "/planning-sessions/"+linhSession+"/agent-runs",
		`{"inputRevision":1}`, "Idempotency-Key: "+strings.Repeat("x", 16))
	if disabledStart.status != http.StatusNotFound {
		t.Fatalf("Agent Start is exposed with the capability disabled: %s", disabledStart.body)
	}
	// A registered route would answer with a problem of its own; an absent one
	// does not.
	disabledProposal := l.call(t, linhID, http.MethodGet,
		"/planning-sessions/"+linhSession+"/agent-runs/"+unknownID+"/proposal", "")
	if disabledProposal.status != http.StatusNotFound || strings.Contains(string(disabledProposal.body), "urn:tripmind:problem:") {
		t.Fatalf("Agent proposals are exposed with the capability disabled: %s", disabledProposal.body)
	}
	disabledSelection := l.call(t, linhID, http.MethodPut,
		"/planning-sessions/"+linhSession+"/agent-runs/"+unknownID+"/selection", selectionJSON(1, nil, nil))
	if disabledSelection.status != http.StatusNotFound || strings.Contains(string(disabledSelection.body), "urn:tripmind:problem:") {
		t.Fatalf("Agent selections are exposed with the capability disabled: %s", disabledSelection.body)
	}
	disabledConfirmation := l.call(t, linhID, http.MethodPost,
		"/planning-sessions/"+linhSession+"/agent-runs/"+unknownID+"/confirmation", revisionJSON(1))
	if disabledConfirmation.status != http.StatusNotFound || strings.Contains(string(disabledConfirmation.body), "urn:tripmind:problem:") {
		t.Fatalf("Agent confirmation is exposed with the capability disabled: %s", disabledConfirmation.body)
	}
	if got := start.header.Get("Location"); got != "/planning-sessions/"+linhSession {
		t.Errorf("start Location = %q, want /planning-sessions/%s", got, linhSession)
	}
	groupStart := l.call(t, minhID, http.MethodPost, "/planning-sessions",
		`{"scope":"group","groupId":"`+groupID+`","days":`+days+`,"startingPlaceId":"p017"}`)
	l.conforms(t, groupStart, sessionsPathItem, "post", http.StatusCreated)
	minhSession := groupStart.json(t)["sessionId"].(string)

	// A draft, and its replacement with an outdoor stop that needs a forecast.
	draft := l.call(t, linhID, http.MethodPut, "/planning-sessions/"+linhSession+"/draft",
		edit(1, first, stopJSON("", liveIndoorStopPlace, 540, 600, "")))
	l.conforms(t, draft, draftItem, "put", http.StatusOK)
	replaced := l.call(t, linhID, http.MethodPut, "/planning-sessions/"+linhSession+"/draft",
		edit(2, first, stopJSON("", liveIndoorStopPlace, 540, 600, ""), stopJSON("", liveOutdoorStopPlace, 610, 660, "")))
	l.conforms(t, replaced, draftItem, "put", http.StatusOK)
	if got := replaced.json(t)["draft"].(map[string]any)["draftRevision"]; got != float64(3) {
		t.Errorf("replaced draftRevision = %v, want 3", got)
	}
	if l.forecast.requested() == 0 {
		t.Fatal("the outdoor stop asked for no forecast, so the controlled forecast was not exercised")
	}

	// An evaluation, a 201 Save and its 200 replay.
	review := l.reviewLive(t, linhID, linhSession)
	if !review.saveable {
		t.Fatalf("Linh's draft is not saveable: %v", review.violations)
	}
	const key1 = "live-save-key-linh-0001"
	saved := l.call(t, linhID, http.MethodPost, "/schedules", review.body(linhSession), "Idempotency-Key: "+key1)
	l.conforms(t, saved, schedulesItem, "post", http.StatusCreated)
	scheduleID := saved.json(t)["scheduleId"].(string)
	closedCancel := l.call(t, linhID, http.MethodPost, "/planning-sessions/"+linhSession+"/cancellation", "")
	l.conforms(t, closedCancel, cancelItem, "post", http.StatusConflict)
	if body := closedCancel.json(t); body["state"] != "saved" || body["scheduleId"] != scheduleID {
		t.Fatalf("saved workspace cancellation: %s", closedCancel.body)
	}
	if got := saved.header.Get("Location"); got != "/schedules/"+scheduleID {
		t.Errorf("Save Location = %q, want /schedules/%s", got, scheduleID)
	}
	replay := l.call(t, linhID, http.MethodPost, "/schedules", review.body(linhSession), "Idempotency-Key: "+key1)
	l.conforms(t, replay, schedulesItem, "post", http.StatusOK)
	if got := replay.json(t)["scheduleId"]; got != scheduleID {
		t.Errorf("replay scheduleId = %v, want %s", got, scheduleID)
	}

	// A saved schedule and the schedule list.
	read := l.call(t, linhID, http.MethodGet, "/schedules/"+scheduleID, "")
	l.conforms(t, read, scheduleItem, "get", http.StatusOK)
	list := l.call(t, linhID, http.MethodGet, "/schedules", "")
	l.conforms(t, list, schedulesItem, "get", http.StatusOK)
	if !strings.Contains(string(list.body), scheduleID) {
		t.Errorf("schedule list does not hold %s: %s", scheduleID, list.body)
	}

	// A group session is saved and shown to the other member.
	l.call(t, minhID, http.MethodPut, "/planning-sessions/"+minhSession+"/draft",
		edit(1, first, stopJSON("", liveIndoorStopPlace, 540, 600, "")))
	groupReview := l.reviewLive(t, minhID, minhSession)
	groupSaved := l.call(t, minhID, http.MethodPost, "/schedules", groupReview.body(minhSession), "Idempotency-Key: live-save-key-minh-0001")
	l.conforms(t, groupSaved, schedulesItem, "post", http.StatusCreated)
	groupScheduleID := groupSaved.json(t)["scheduleId"].(string)
	l.conforms(t, l.call(t, linhID, http.MethodGet, "/schedules/"+groupScheduleID, ""), scheduleItem, "get", http.StatusOK)
	l.conforms(t, l.call(t, linhID, http.MethodGet, "/schedules?groupId="+groupID, ""), schedulesItem, "get", http.StatusOK)

	// RFC 9457 problems carry no-store and validate too.
	l.conforms(t, l.call(t, "", http.MethodPost, "/schedules", review.body(linhSession), "Idempotency-Key: live-save-key-none-0001"),
		schedulesItem, "post", http.StatusUnauthorized)
	l.conforms(t, l.call(t, linhID, http.MethodGet, "/planning-sessions/"+minhSession, ""),
		sessionItem, "get", http.StatusNotFound)
	l.conforms(t, l.call(t, linhID, http.MethodGet, "/schedules/00000000-0000-4000-8000-000000000001", ""),
		scheduleItem, "get", http.StatusNotFound)

	second2 := l.call(t, linhID, http.MethodPost, "/planning-sessions", startBody(days, budget))
	l.conforms(t, second2, sessionsPathItem, "post", http.StatusCreated)
	secondSession := second2.json(t)["sessionId"].(string)
	l.call(t, linhID, http.MethodPut, "/planning-sessions/"+secondSession+"/draft",
		edit(1, first, stopJSON("", liveIndoorStopPlace, 540, 600, "")))
	secondReview := l.reviewLive(t, linhID, secondSession)
	l.conforms(t, l.call(t, linhID, http.MethodPost, "/schedules", secondReview.body(secondSession), "Idempotency-Key: "+key1),
		schedulesItem, "post", http.StatusConflict)

	invalid := l.call(t, linhID, http.MethodPut, "/planning-sessions/"+secondSession+"/draft",
		edit(2, first, stopJSON("", liveIndoorStopPlace, 360, 420, "")))
	l.conforms(t, invalid, draftItem, "put", http.StatusOK)
	invalidReview := l.reviewLive(t, linhID, secondSession)
	l.conforms(t, l.call(t, linhID, http.MethodPost, "/schedules", invalidReview.body(secondSession), "Idempotency-Key: live-save-key-linh-0002"),
		schedulesItem, "post", http.StatusUnprocessableEntity)
}

// liveReview is what a member saw before pressing Save.
type liveReview struct {
	input, draft float64
	digest       string
	saveable     bool
	violations   []any
}

func (l *liveServer) reviewLive(t *testing.T, account, session string) liveReview {
	t.Helper()
	response := l.call(t, account, http.MethodGet, "/planning-sessions/"+session+"/evaluation", "")
	l.conforms(t, response, evaluationItem, "get", http.StatusOK)
	body := response.json(t)
	violations, _ := body["violations"].([]any)
	return liveReview{
		input: body["inputRevision"].(float64), draft: body["draftRevision"].(float64),
		digest: body["estimateDigest"].(string), saveable: body["saveable"].(bool), violations: violations,
	}
}

func (r liveReview) body(session string) string {
	return fmt.Sprintf(`{"sessionId":%q,"inputRevision":%d,"draftRevision":%d,"estimateDigest":%q}`, session, int(r.input), int(r.draft), r.digest)
}

func testPlanningPostman(t *testing.T) {
	if !*runPostman {
		t.Skip("pass -args -postman to run the Itinerary Planning Postman scenario")
	}
	l := newLiveServer(t, seedPostmanAccounts, false)
	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	collection := exec.CommandContext(l.ctx, npm, "exec", "--no", "--", "postman", "collection", "run",
		"tests/api/planning/manual-itineraries.postman_collection.json",
		"--env-var", "baseUrl="+l.url,
		"--env-var", "webOrigin="+liveWebOrigin,
		"--env-var", "password="+livePassword)
	collection.Dir = "../../../../../docs/contracts"
	output, err := collection.CombinedOutput()
	if err != nil {
		t.Fatalf("manual itineraries collection: %v\n%s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))

	sharedCollection := exec.CommandContext(l.ctx, npm, "exec", "--no", "--", "postman", "collection", "run",
		"tests/api/planning/shared-schedule-editing.postman_collection.json",
		"--env-var", "baseUrl="+l.url,
		"--env-var", "webOrigin="+liveWebOrigin,
		"--env-var", "password="+livePassword)
	sharedCollection.Dir = "../../../../../docs/contracts"
	sharedOutput, err := sharedCollection.CombinedOutput()
	if err != nil {
		t.Fatalf("shared schedule editing collection: %v\n%s", err, sharedOutput)
	}
	t.Log(strings.TrimSpace(string(sharedOutput)))
}

// postmanAccounts are the synthetic accounts the collection signs in as. Bao
// never joins the group.
var postmanAccounts = []struct{ email, name string }{
	{"linh@planning.example.test", "Linh"},
	{"minh@planning.example.test", "Minh"},
	{"an@planning.example.test", "An"},
	{"bao@planning.example.test", "Bao"},
}

func seedPostmanAccounts(s *store) {
	s.t.Helper()
	salt := []byte("synthetic-salt12")
	encoding := base64.RawStdEncoding
	hash := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" +
		encoding.EncodeToString(argon2.IDKey([]byte(livePassword), salt, 2, 19456, 1, 32))
	for _, account := range postmanAccounts {
		s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at)
			VALUES (gen_random_uuid(), $1, $2, 'member', 'active', $3, now())`, account.email, account.name, hash)
	}
}

func testLiveSharedScheduleEditing(t *testing.T) {
	l := newLiveServer(t, func(s *store) {
		s.seedGroup(3_000_000)
		s.exec(`INSERT INTO accounts (id, email, display_name, role, status, password_hash, activated_at) VALUES ($1, 'bao-live@planning.test', 'Bao', 'member', 'active', 'h', now())`, baoID)
	}, false)
	day := tripDay(2)
	start := l.call(t, linhID, http.MethodPost, "/planning-sessions", fmt.Sprintf(`{"scope":"group","groupId":%q,"mode":"manual","startingPlaceId":%q,"days":%s}`, groupID, liveIndoorStopPlace, week(day, 1)))
	l.conforms(t, start, sessionsPathItem, "post", http.StatusCreated)
	sessionID := start.json(t)["sessionId"].(string)
	sessionPath := start.header.Get("Location")
	draft := l.call(t, linhID, http.MethodPut, sessionPath+"/draft",
		edit(1, day, stopJSON("", liveIndoorStopPlace, 540, 600, "")))
	l.conforms(t, draft, draftItem, "put", http.StatusOK)
	digest := l.reviewLive(t, linhID, sessionID)
	saved := l.call(t, linhID, http.MethodPost, "/schedules",
		fmt.Sprintf(`{"sessionId":%q,"inputRevision":1,"draftRevision":2,"estimateDigest":%q}`, sessionID, digest.digest),
		"Idempotency-Key: "+strings.Repeat("s", 16))
	l.conforms(t, saved, schedulesItem, "post", http.StatusCreated)
	schedulePath := saved.header.Get("Location")

	evalBody := fmt.Sprintf(`{"revision":1,"itinerary":[{"date":%q,"stops":[{"stopId":"00000000-0000-0000-0000-000000000001","placeId":%q,"startMinute":570,"endMinute":630,"selections":[]}]}]}`, day, liveIndoorStopPlace)
	sharedEval := l.call(t, minhID, http.MethodPost, schedulePath+"/evaluation", evalBody)
	l.conforms(t, sharedEval, sharedScheduleEvalItem, "post", http.StatusOK)
	sharedDigest := sharedEval.json(t)["reviewDigest"].(string)

	patchBody := fmt.Sprintf(`{"revision":1,"reviewDigest":%q,"itinerary":[{"date":%q,"stops":[{"stopId":"00000000-0000-0000-0000-000000000001","placeId":%q,"startMinute":570,"endMinute":630,"selections":[]}]}]}`, sharedDigest, day, liveIndoorStopPlace)
	patched := l.call(t, minhID, http.MethodPatch, schedulePath, patchBody)
	l.conforms(t, patched, "paths/planning/schedule.yaml", "patch", http.StatusOK)

	stale := l.call(t, linhID, http.MethodPatch, schedulePath, patchBody)
	l.conforms(t, stale, "paths/planning/schedule.yaml", "patch", http.StatusConflict)

	outsider := l.call(t, baoID, http.MethodPost, schedulePath+"/evaluation", evalBody)
	l.conforms(t, outsider, sharedScheduleEvalItem, "post", http.StatusNotFound)

	unauth := l.call(t, "", http.MethodPost, schedulePath+"/evaluation", evalBody)
	l.conforms(t, unauth, sharedScheduleEvalItem, "post", http.StatusUnauthorized)
}
