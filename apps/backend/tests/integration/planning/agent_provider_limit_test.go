//go:build integration

package planningintegration

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
)

// providerReply is one scripted answer of the model provider.
type providerReply struct {
	status int
	body   string
}

// scriptedProvider answers chat completions on the loopback in order, with
// the status of each reply, and counts every request it receives.
type scriptedProvider struct {
	url string

	mu       sync.Mutex
	script   []providerReply
	requests int
}

func newScriptedProvider(t *testing.T, script ...providerReply) *scriptedProvider {
	t.Helper()
	provider := &scriptedProvider{script: script}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		provider.mu.Lock()
		defer provider.mu.Unlock()
		provider.requests++
		if len(provider.script) == 0 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		reply := provider.script[0]
		provider.script = provider.script[1:]
		if reply.status != 0 {
			w.WriteHeader(reply.status)
		}
		_, _ = io.WriteString(w, reply.body)
	}))
	t.Cleanup(server.Close)
	provider.url = server.URL + "/chat/completions"
	return provider
}

func (p *scriptedProvider) received() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.requests
}

func ok(body string) providerReply { return providerReply{body: body} }

// snapshotIn reads the run snapshot as the creator in the language.
func (p proposalRead) snapshotIn(t *testing.T, language string) map[string]any {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/planning-sessions/"+readOne+"/agent-runs/"+p.runID, nil)
	raw, err := p.tokens.Issue(linhID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+raw)
	request.Header.Set("Accept-Language", language)
	response := httptest.NewRecorder()
	p.router.ServeHTTP(response, request)
	p.documentedAs(t, runItem, "get", "200", response)
	return decode(t, response)
}

// providerLimitedRun runs one Agent Mode run on the composed server: the
// proposal, then a generation draft that breaks the day window and asks for a
// repair, whose turn the provider refuses. A further valid answer stays on
// offer, so a later model request would show.
func providerLimitedRun(t *testing.T, refusal providerReply) (proposalRead, *scriptedProvider, string) {
	t.Helper()
	withoutForecast(t)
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
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft, request: `{"v":1,"days":[{"date":"` + date +
		`","opensAtMinute":480,"closesAtMinute":1260}],"startingPlaceId":"p017","individualBudgetVnd":1000000,` +
		`"participantIds":["` + linhID + `"]}`})

	var candidates []map[string]any
	for i := 1; i <= 10; i++ {
		candidates = append(candidates, map[string]any{"place": fmt.Sprintf("p%03d", i), "scores": []any{
			map[string]any{"member": "traveler-1", "score": 8, "rationale": "Fits the trip."}}})
	}
	provider := newScriptedProvider(t,
		ok(answer(t, map[string]any{"candidates": candidates, "dayFrame": []any{
			map[string]any{"date": date, "period": "morning", "placeIds": []string{"p001"}}}})),
		// The visit ends after the day closes at 21:00.
		ok(scheduleOfPin(t, date, "20:30", "21:30")),
		refusal,
		ok(scheduleOfPin(t, date, "10:00", "11:00")))
	handler := composeAgentServer(t, s.store, modelSettings(provider.url, "fake-model"))
	p := proposalRead{startServer: s}

	token, err := s.tokens.Issue(linhID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/planning-sessions/"+readOne+"/agent-runs",
		strings.NewReader(`{"inputRevision":1}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Idempotency-Key", strings.Repeat("q", 16))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("admission = %d: %s", response.Code, response.Body.String())
	}
	if err := s.conn.QueryRow(s.ctx, `SELECT id FROM agent_runs`).Scan(&p.runID); err != nil {
		t.Fatal(err)
	}
	if state, outcome := awaitOutcome(t, s.store, p.runID); state != "awaiting_confirmation" {
		t.Fatalf("proposal = %s/%s", state, outcome)
	}
	p.replace(t, "200", selectionJSON(1, []string{"p001"}, []string{"p002"}))
	if confirmed := p.postConfirmation(t, linhID, p.runID, revisionJSON(2)); confirmed.Code != http.StatusAccepted {
		t.Fatalf("confirmation = %d: %s", confirmed.Code, confirmed.Body)
	}
	if state, outcome := awaitOutcome(t, s.store, p.runID); state != "limited" || outcome != "providerLimit" {
		t.Fatalf("run = %s/%s, want limited/providerLimit", state, outcome)
	}
	return p, provider, date
}

// requireBestDraftKept checks what the provider-limited run offers.
func requireBestDraftKept(t *testing.T, p proposalRead, provider *scriptedProvider) {
	t.Helper()
	// The limited run is terminal, so no executor can claim it for another
	// model turn, whenever it next polls.
	if claim, found, err := (postgres.PlanningAgentWork{Pool: p.pool, Now: time.Now}).Claim(p.ctx, 1, time.Minute); err != nil || found {
		t.Errorf("claim after the provider limit = %+v, %t, %v; want no claimable work", claim, found, err)
	}
	if got := provider.received(); got != 3 {
		t.Errorf("model requests = %d, want 3: the proposal, the draft and the refused repair", got)
	}
	for language, message := range map[string]string{
		"vi": "Lượt lập kế hoạch đã đạt giới hạn xử lý.",
		"en": "The planning run reached a processing limit.",
	} {
		body := p.snapshotIn(t, language)
		outcome, _ := body["outcome"].(map[string]any)
		if body["state"] != "limited" || outcome["code"] != "providerLimit" || outcome["message"] != message ||
			outcome["severity"] != "error" || body["resultAvailable"] != true {
			t.Errorf("%s snapshot = %v", language, body)
		}
	}
	result := decode(t, p.result(t, "200"))
	stops := resultStops(result)
	if len(stops) == 0 {
		t.Fatalf("result has no stops: %v", result)
	}
	place, _ := stops[0]["place"].(map[string]any)
	if validationOf(result)["state"] != "invalid" || len(stops) != 1 || place["placeId"] != "p001" ||
		stops[0]["startMinute"] != float64(1230) || stops[0]["endMinute"] != float64(1290) {
		t.Errorf("result = %v", result)
	}
}

// FEAT-013-T02.6-AC-1 and AC-3
func TestAgentSpendCapRefusalKeepsTheBestDraftAndManualMode(t *testing.T) {
	p, provider, date := providerLimitedRun(t, providerReply{status: http.StatusPaymentRequired})
	requireBestDraftKept(t, p, provider)

	// FEAT-013-T02.6-AC-3: the same member plans, edits and saves in Manual Mode.
	day := `[{"date":"` + date + `","opensAtMinute":480,"closesAtMinute":1260}]`
	started := p.post(t, linhID, "application/json", startBody(day, budget+`,"mode":"manual"`))
	if started.Code != http.StatusCreated {
		t.Fatalf("manual start = %d %s", started.Code, started.Body.String())
	}
	opened := decode(t, started)
	if opened["mode"] != "manual" {
		t.Fatalf("started session mode = %v, want manual", opened["mode"])
	}
	session := opened["sessionId"].(string)
	if put := p.startServer.put(t, linhID, session, edit(1, date, stopJSON("", "p001", 540, 600, ""))); put.Code != http.StatusOK {
		t.Fatalf("manual edit = %d %s", put.Code, put.Body.String())
	}
	saved := p.save(t, linhID, strings.Repeat("m", 16), p.reviewAs(t, linhID, session).body(), "Accept-Language: en")
	if saved.Code != http.StatusCreated {
		t.Fatalf("manual save = %d %s", saved.Code, saved.Body.String())
	}
	if provider.received() != 3 {
		t.Errorf("Manual Mode made model requests: %d in all", provider.received())
	}
}

// FEAT-013-T02.6-AC-2
func TestAgentQuotaRefusalKeepsTheBestDraft(t *testing.T) {
	p, provider, _ := providerLimitedRun(t, providerReply{status: http.StatusTooManyRequests,
		body: `{"error":{"code":"quota_exceeded","message":"daily"}}`})
	requireBestDraftKept(t, p, provider)
}
