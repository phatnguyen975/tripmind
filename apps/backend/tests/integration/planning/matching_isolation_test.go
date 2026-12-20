//go:build integration

package planningintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
)

const matchingKey = "fake-matching-key"

// loopbackOnly keeps every client of the composed server, the forecast client
// included, off the network. It keeps the type of the default transport, which
// the matching client clones.
func loopbackOnly(t *testing.T) {
	t.Helper()
	previous := http.DefaultTransport
	transport := previous.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("no external network calls in this test: %s", address)
		}
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = previous })
}

// providerFake is a loopback model provider that keeps the credential of each
// request. When held, its first request waits for release.
type providerFake struct {
	url     string
	entered chan struct{}
	release func()

	mu          sync.Mutex
	credentials []string
}

func newProviderFake(t *testing.T, held bool, reply func(request []byte) (int, string)) *providerFake {
	t.Helper()
	fake := &providerFake{entered: make(chan struct{})}
	gate := make(chan struct{})
	fake.release = sync.OnceFunc(func() { close(gate) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, _ := io.ReadAll(r.Body)
		fake.mu.Lock()
		fake.credentials = append(fake.credentials, r.Header.Get("Authorization"))
		first := len(fake.credentials) == 1
		fake.mu.Unlock()
		if first {
			close(fake.entered)
			if held {
				select {
				case <-gate:
				case <-r.Context().Done():
					return
				}
			}
		}
		status, body := reply(request)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(fake.release)
	fake.url = server.URL + "/chat/completions"
	return fake
}

func (f *providerFake) await(t *testing.T) {
	t.Helper()
	select {
	case <-f.entered:
	case <-time.After(15 * time.Second):
		t.Fatal("the provider received no request")
	}
}

// requireCredentials checks that the provider received exactly one request per
// expected key, so neither model caller reached the other's provider.
func (f *providerFake) requireCredentials(t *testing.T, name string, keys ...string) {
	t.Helper()
	want := []string{}
	for _, key := range keys {
		want = append(want, "Bearer "+key)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.credentials, want) {
		t.Errorf("%s provider received %d requests %q, want %q", name, len(f.credentials), f.credentials, want)
	}
}

func quotaRefusal([]byte) (int, string) {
	return http.StatusTooManyRequests, `{"error":{"code":429,"status":"RESOURCE_EXHAUSTED"}}`
}

// scoreEveryCandidate scores each label of a matching request 50.
func scoreEveryCandidate(request []byte) (int, string) {
	var sent struct {
		Messages []struct{ Content string }
	}
	var data struct {
		Candidates []struct{ Label string }
	}
	if json.Unmarshal(request, &sent) != nil || len(sent.Messages) != 2 ||
		json.Unmarshal([]byte(sent.Messages[1].Content), &data) != nil {
		return http.StatusBadRequest, ""
	}
	scores := map[string]int{}
	for _, candidate := range data.Candidates {
		scores[candidate.Label] = 50
	}
	content, _ := json.Marshal(scores)
	return http.StatusOK, completion("stop", map[string]any{"role": "assistant", "content": string(content)})
}

// isolation is the composed server with Agent Mode and a matching model on
// separate providers, both with room for one request at a time. Linh and Minh of
// "Saigon Weekend" are opted in to matching, Linh's group has an Agent Mode
// workspace and Linh has used part of the individual allowance.
type isolation struct {
	s                  *startServer
	server             servedAgent
	planning, matching *providerFake
	date               string
}

func newIsolation(t *testing.T, holdMatching bool, matchingReply func([]byte) (int, string)) isolation {
	t.Helper()
	loopbackOnly(t)
	s := newConfiguredServer(t, serverConfig{published: true, now: time.Now, agentMode: true})
	priced := release1()
	priced.version = "hcm-r2"
	for i := 1; i <= 10; i++ {
		priced.effects[fmt.Sprintf("p%03d-m1", i)] = "covers_visit"
	}
	s.publishRelease(priced)
	s.exec(`UPDATE checked_releases SET is_active = false`)
	s.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r2'`)
	date := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	insertAgentWorkspace(s, sessionRow{id: readOne, group: groupID, request: `{"v":1,"days":[{"date":"` + date +
		`","opensAtMinute":480,"closesAtMinute":1260}],"startingPlaceId":"p017","individualBudgetVnd":null,` +
		`"participantIds":["` + linhID + `","` + minhID + `"]}`})
	s.exec(`UPDATE accounts SET interest_tags = ARRAY['museums'], matching_opted_in_at = now()
		WHERE id = ANY($1)`, []string{linhID, minhID})
	s.exec(`INSERT INTO agent_daily_usage_counters (id, account_id, local_date, admitted_count)
		VALUES (gen_random_uuid(), $1, (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date, 2)`, linhID)

	var candidates []map[string]any
	for i := 1; i <= 10; i++ {
		candidates = append(candidates, map[string]any{"place": fmt.Sprintf("p%03d", i), "scores": []any{
			map[string]any{"member": "traveler-1", "score": 8, "rationale": "Fits the trip."},
			map[string]any{"member": "traveler-2", "score": 7, "rationale": "Fits the trip."}}})
	}
	proposal := answer(t, map[string]any{"candidates": candidates, "dayFrame": []any{
		map[string]any{"date": date, "period": "morning", "placeIds": []string{"p001"}}}})
	planningModel := newProviderFake(t, true, func([]byte) (int, string) { return http.StatusOK, proposal })
	matchingModel := newProviderFake(t, holdMatching, matchingReply)

	settings := modelSettings(planningModel.url, "fake-model")
	for name, value := range map[string]string{
		"AGENT_PROCESSING_LIMIT":  "1",
		"MATCHING_MODEL_ENDPOINT": matchingModel.url, "MATCHING_MODEL_ID": "fake-matching-model",
		"MATCHING_MODEL_API_KEY": matchingKey, "MATCHING_MODEL_TIMEOUT": "60s",
		"MATCHING_MODEL_MAX_IN_FLIGHT": "1",
	} {
		settings[name] = value
	}
	return isolation{s: s, server: serveAgent(t, s, settings, bootstrap.AgentStages{}),
		planning: planningModel, matching: matchingModel, date: date}
}

type candidatesResult struct {
	status int
	body   string
	err    error
}

// candidates sends GET /matching/candidates with the token. It is safe to call
// from any goroutine.
func (i isolation) candidates(token string) candidatesResult {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, i.server.url+"/matching/candidates", nil)
	if err != nil {
		return candidatesResult{err: err}
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return candidatesResult{err: err}
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	return candidatesResult{status: response.StatusCode, body: string(body), err: err}
}

func requireMatchingUnavailable(t *testing.T, got candidatesResult) {
	t.Helper()
	if got.err != nil || got.status != http.StatusServiceUnavailable ||
		!strings.Contains(got.body, `"urn:tripmind:problem:matching-unavailable"`) {
		t.Fatalf("candidates = %d %s, %v; want 503 matching-unavailable", got.status, got.body, got.err)
	}
}

// records are every Agent Mode run with its events, and every daily allowance
// count.
func (i isolation) records(t *testing.T) (runs, allowances string) {
	t.Helper()
	if err := i.s.conn.QueryRow(i.s.ctx, `SELECT
		(SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY r.id), '[]')::text FROM agent_runs r) ||
		(SELECT COALESCE(jsonb_agg(to_jsonb(e) ORDER BY e.run_id, e.event_no), '[]')::text FROM agent_run_events e),
		(SELECT jsonb_agg(to_jsonb(c) ORDER BY c.id)::text FROM agent_daily_usage_counters c)`).
		Scan(&runs, &allowances); err != nil {
		t.Fatal(err)
	}
	return runs, allowances
}

func (i isolation) requireRun(t *testing.T, runID, state string, toolCalls, repairRounds int) {
	t.Helper()
	var gotState string
	var gotCalls, gotRounds int
	if err := i.s.conn.QueryRow(i.s.ctx, `SELECT state, tool_attempt_count, repair_rounds_used
		FROM agent_runs WHERE id = $1`, runID).Scan(&gotState, &gotCalls, &gotRounds); err != nil {
		t.Fatal(err)
	}
	if gotState != state || gotCalls != toolCalls || gotRounds != repairRounds {
		t.Fatalf("run = %s with %d tool calls and %d repair rounds, want %s, %d and %d",
			gotState, gotCalls, gotRounds, state, toolCalls, repairRounds)
	}
}

// saveManualPlan has Linh start, edit, review and save a Manual Mode plan.
func (i isolation) saveManualPlan(t *testing.T) {
	t.Helper()
	step := func(method, path, body string, status int) map[string]any {
		t.Helper()
		response := i.server.send(t, method, path, linhID, body)
		text := bodyOf(t, response)
		var out map[string]any
		if response.StatusCode != status || json.Unmarshal([]byte(text), &out) != nil {
			t.Fatalf("%s %s = %d %s, want %d", method, path, response.StatusCode, text, status)
		}
		return out
	}
	day := `[{"date":"` + i.date + `","opensAtMinute":480,"closesAtMinute":1260}]`
	session, _ := step(http.MethodPost, "/planning-sessions", startBody(day, budget), http.StatusCreated)["sessionId"].(string)
	path := "/planning-sessions/" + session
	step(http.MethodPut, path+"/draft",
		edit(1, i.date, stopJSON("", "p001", 540, 600, selecting(linhID, "p001-m1"))), http.StatusOK)
	evaluation := step(http.MethodGet, path+"/evaluation", "", http.StatusOK)
	input, _ := evaluation["inputRevision"].(float64)
	draft, _ := evaluation["draftRevision"].(float64)
	digest, _ := evaluation["estimateDigest"].(string)
	step(http.MethodPost, "/schedules",
		reviewed{session: session, input: int(input), draft: int(draft), digest: digest}.body(), http.StatusCreated)
}

// FEAT-015-T02.4-AC-1: a quota refusal of the matching provider changes nothing
// of the run in progress, the daily allowances or Manual Mode.
func TestMatchingIsolationWhenTheProviderRefuses(t *testing.T) {
	i := newIsolation(t, false, quotaRefusal)
	runID := i.server.admit(t, i.s)
	i.planning.await(t)
	i.requireRun(t, runID, "processing", 3, 0)
	runs, allowances := i.records(t)

	requireMatchingUnavailable(t, i.candidates(i.server.tokens(minhID)))

	i.matching.requireCredentials(t, "matching", matchingKey)
	i.planning.requireCredentials(t, "planning", modelKey)
	if gotRuns, gotAllowances := i.records(t); gotRuns != runs || gotAllowances != allowances {
		t.Fatalf("planning records changed:\n%s\n%s\nwere\n%s\n%s", gotRuns, gotAllowances, runs, allowances)
	}

	i.planning.release()
	if state, outcome := awaitOutcome(t, i.s.store, runID); state != "awaiting_confirmation" {
		t.Fatalf("run = %s/%s, want awaiting_confirmation", state, outcome)
	}
	i.requireRun(t, runID, "awaiting_confirmation", 3, 0)
	i.saveManualPlan(t)
	if _, got := i.records(t); got != allowances {
		t.Errorf("daily allowances = %s, were %s", got, allowances)
	}
	if got := i.s.count("agent_runs"); got != 1 {
		t.Errorf("agent runs = %d, want only the admitted one", got)
	}
}

// FEAT-015-T02.4-AC-2: with the matching limit saturated, another candidates
// request is unavailable and a new run takes the only processing slot.
func TestMatchingIsolationWhenItsLimitIsSaturated(t *testing.T) {
	i := newIsolation(t, true, scoreEveryCandidate)
	held := make(chan candidatesResult, 1)
	token := i.server.tokens(minhID)
	go func() { held <- i.candidates(token) }()
	i.matching.await(t)

	requireMatchingUnavailable(t, i.candidates(i.server.tokens(linhID)))
	if got := i.s.count("agent_runs"); got != 0 {
		t.Fatalf("agent runs after the matching requests = %d, want none", got)
	}

	runID := i.server.admit(t, i.s)
	i.planning.await(t)
	i.requireRun(t, runID, "processing", 3, 0)
	i.planning.release()
	if state, outcome := awaitOutcome(t, i.s.store, runID); state != "awaiting_confirmation" {
		t.Fatalf("run = %s/%s, want awaiting_confirmation", state, outcome)
	}
	select {
	case got := <-held:
		t.Fatalf("the matching slot was freed early: %d %s, %v", got.status, got.body, got.err)
	default:
	}

	i.matching.release()
	if got := <-held; got.err != nil || got.status != http.StatusOK {
		t.Errorf("held candidates = %d %s, %v; want 200", got.status, got.body, got.err)
	}
	i.matching.requireCredentials(t, "matching", matchingKey)
	i.planning.requireCredentials(t, "planning", modelKey)
}
