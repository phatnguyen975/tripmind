//go:build integration

package planningintegration

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// modelKey uses no character a JSON encoder escapes, so a search for it cannot
// miss an encoded copy.
const modelKey = "secret-model-key-7c41d9"

// fakeModel answers chat completions on the loopback with its script.
type fakeModel struct {
	url string

	mu          sync.Mutex
	script      []string
	credentials []string
	bodies      []string
}

func newFakeModel(t *testing.T, script ...string) *fakeModel {
	t.Helper()
	fake := &fakeModel{script: script}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fake.mu.Lock()
		defer fake.mu.Unlock()
		fake.credentials = append(fake.credentials, r.Header.Get("Authorization"))
		fake.bodies = append(fake.bodies, string(body))
		if len(fake.script) == 0 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, fake.script[0])
		fake.script = fake.script[1:]
	}))
	t.Cleanup(server.Close)
	fake.url = server.URL + "/chat/completions"
	return fake
}

func (f *fakeModel) received() (credentials, bodies []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.credentials...), append([]string(nil), f.bodies...)
}

func completion(finish string, message map[string]any) string {
	body, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"finish_reason": finish, "message": message}},
		"usage":   map[string]int{"prompt_tokens": 11, "completion_tokens": 7},
	})
	return string(body)
}

// toolRound asks for one call of each proposal tool.
func toolRound() string {
	var calls []any
	for _, call := range [][2]string{
		{"get_profile", `{"members":["traveler-1"]}`},
		{"search_places", `{}`},
		{"get_menu", `{"places":["p002"]}`},
	} {
		calls = append(calls, map[string]any{"id": "call-" + call[0], "type": "function",
			"function": map[string]string{"name": call[0], "arguments": call[1]}})
	}
	return completion("tool_calls", map[string]any{"role": "assistant", "tool_calls": calls})
}

func modelSettings(endpoint, model string) map[string]string {
	return map[string]string{
		"AGENT_MODEL_PROFILE_VERSION": "bundle-1", "AGENT_MODEL_ENDPOINT": endpoint,
		"AGENT_MODEL_ID": model, "AGENT_MODEL_API_KEY": modelKey,
	}
}

// pinnedVersion is the version a deployment with these settings resolves.
func pinnedVersion(t *testing.T, values map[string]string) string {
	t.Helper()
	settings, err := config.Settings(func(name string) string { return values[name] }).AgentModel()
	if err != nil {
		t.Fatal(err)
	}
	_, stages, err := bootstrap.PlanningAgentModel(settings, planning.AgentPromptRevision)
	if err != nil {
		t.Fatal(err)
	}
	return stages.ProfileVersion
}

// agentServerSettings are the settings of a server over the store, with Agent
// Mode on and the access tokens of the startServer.
func agentServerSettings(s *store, model map[string]string) func(string) string {
	key := func(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }
	values := map[string]string{
		"DATABASE_URL": s.database.DSN, "ACCESS_TOKEN_SIGNING_KEY": key(0x6b),
		"REGISTRATION_REF_SIGNING_KEY": key('y'), "ACTIVATION_CODE_DIGEST_KEY": key('z'),
		"GOOGLE_CLIENT_ID": "fixture.apps.googleusercontent.com", "EMAIL_PROVIDER": "mailpit",
		"EMAIL_FROM": "TripMind <noreply@example.test>", "MAILPIT_SMTP_ADDR": "127.0.0.1:1",
		"AGENT_MODE_ENABLED": "true", "AGENT_PENDING_LIMIT": "5",
	}
	for name, value := range model {
		values[name] = value
	}
	return func(name string) string { return values[name] }
}

// composeAgentServer is the production composition over the store.
func composeAgentServer(t *testing.T, s *store, model map[string]string) http.Handler {
	t.Helper()
	handler, closeHandler, err := bootstrap.NewHandler(s.ctx, agentServerSettings(s, model),
		"https://tripmind.example.test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeHandler)
	return handler
}

// awaitOutcome waits for the run to leave the queue and its stage.
func awaitOutcome(t *testing.T, s *store, runID string) (state, outcome string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		err := s.conn.QueryRow(s.ctx, `SELECT state, COALESCE(outcome_code, '') FROM agent_runs WHERE id = $1`,
			runID).Scan(&state, &outcome)
		if err != nil {
			t.Fatal(err)
		}
		if (state != "queued" && state != "processing") || time.Now().After(deadline) {
			return state, outcome
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// captureTelemetry collects what the composed server logs and traces. It
// changes process defaults, so its test does not run in parallel.
func captureTelemetry(t *testing.T) (*bytes.Buffer, *tracetest.InMemoryExporter) {
	t.Helper()
	logs, spans := &bytes.Buffer{}, tracetest.NewInMemoryExporter()
	logger, provider := slog.Default(), otel.GetTracerProvider()
	exporter := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	otel.SetTracerProvider(exporter)
	t.Cleanup(func() {
		slog.SetDefault(logger)
		otel.SetTracerProvider(provider)
	})
	return logs, spans
}

// FEAT-006-T04.4-AC-01 and AC-03: the composed server admits under the pinned
// version, runs the proposal stage of that bundle with its tools, and keeps the
// credential out of everything it records.
func TestAgentComposedServerRunsAnAdmittedRunOnItsBundle(t *testing.T) {
	s := newStartServer(t)
	date := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	insertAgentWorkspace(s, sessionRow{id: readOne, request: `{"v":1,"days":[{"date":"` + date +
		`","opensAtMinute":480,"closesAtMinute":1260}],"startingPlaceId":"p017","individualBudgetVnd":1000000,` +
		`"participantIds":["` + linhID + `"]}`})
	provider := newFakeModel(t, toolRound(),
		completion("stop", map[string]any{"role": "assistant", "content": "not a proposal"}))
	model := modelSettings(provider.url, "fake-model")
	// The runner reads its tracer and logger when the server is composed.
	logs, spans := captureTelemetry(t)
	handler := composeAgentServer(t, s.store, model)

	token, err := s.tokens.Issue(linhID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/planning-sessions/"+readOne+"/agent-runs",
		strings.NewReader(`{"inputRevision":1}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Idempotency-Key", strings.Repeat("c", 16))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("admission = %d: %s", response.Code, response.Body.String())
	}

	var runID, admitted string
	if err := s.conn.QueryRow(s.ctx, `SELECT id, model_profile_version FROM agent_runs`).Scan(&runID, &admitted); err != nil {
		t.Fatal(err)
	}
	if want := pinnedVersion(t, model); admitted != want {
		t.Errorf("admitted under %q, want the pinned %q", admitted, want)
	}
	// The unusable answer shows the run resolved its bundle and reached the model.
	if state, outcome := awaitOutcome(t, s.store, runID); state != "failed" || outcome != "invalidModelOutput" {
		t.Fatalf("run = %s/%s, want failed/invalidModelOutput", state, outcome)
	}
	credentials, bodies := provider.received()
	if len(credentials) != 2 || credentials[0] != "Bearer "+modelKey || credentials[1] != "Bearer "+modelKey {
		t.Fatalf("provider credentials = %d requests", len(credentials))
	}
	// A tool without a handler or a source would end the run before this turn,
	// and a refused call would answer with an error object.
	var sent struct {
		Messages []struct {
			Role    string
			Content json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(bodies[1]), &sent); err != nil {
		t.Fatal(err)
	}
	var results int
	for _, message := range sent.Messages {
		if message.Role != "tool" {
			continue
		}
		results++
		if strings.Contains(string(message.Content), `error`) {
			t.Errorf("tool result = %s", message.Content)
		}
	}
	if results != 3 {
		t.Errorf("tool results = %d, want 3", results)
	}

	var stored string
	err = s.conn.QueryRow(s.ctx, `SELECT (SELECT jsonb_agg(to_jsonb(r))::text FROM agent_runs r)
		|| (SELECT jsonb_agg(to_jsonb(e))::text FROM agent_run_events e)`).Scan(&stored)
	if err != nil {
		t.Fatal(err)
	}
	var traced strings.Builder
	for _, span := range spans.GetSpans() {
		for _, field := range span.Attributes {
			traced.WriteString(string(field.Key) + "=" + field.Value.String() + " ")
		}
	}
	if !strings.Contains(logs.String(), runID) || !strings.Contains(traced.String(), runID) {
		t.Fatal("run evidence was not captured")
	}
	for name, text := range map[string]string{
		"profile, admission and run records": stored, "logs": logs.String(), "traces": traced.String(),
		"model requests": strings.Join(bodies, "\n"),
	} {
		if strings.Contains(text, modelKey) {
			t.Errorf("%s hold the credential", name)
		}
	}
}

// FEAT-006-T04.4-AC-02: a run of an earlier bundle, queued for its proposal or
// confirmed and queued for generation, ends on its next claim and keeps its
// draft.
func TestAgentComposedServerEndsRunsOfAnEarlierBundle(t *testing.T) {
	s := newStore(t)
	seedAgentWork(t, s)
	provider := newFakeModel(t)
	earlier := pinnedVersion(t, modelSettings(provider.url, "earlier-model"))
	s.exec(`UPDATE agent_runs SET model_profile_version = $1`, earlier)
	s.exec(`UPDATE planning_sessions SET draft = $2::jsonb WHERE id IN
		(SELECT session_id FROM agent_runs WHERE id = ANY($1))`, []string{workOne, workTwo}, stoppedDraft)
	at := time.Date(2026, 12, 7, 3, 1, 0, 0, time.UTC)
	commitProposal(t, s, postgres.PlanningAgentWork{Pool: s.pool, Now: func() time.Time { return at }},
		proposalOf(planning.AgentProposalComplete, 8))
	confirmProposal(s, at)

	kept := func(runID string) (value string) {
		t.Helper()
		err := s.conn.QueryRow(s.ctx, `SELECT jsonb_build_object('draft', p.draft, 'draftRevision', p.draft_revision,
			'checkpoint', r.checkpoint, 'selectionRevision', r.selection_revision,
			'selections', (SELECT jsonb_agg(to_jsonb(c)) FROM agent_candidate_selections c WHERE c.run_id = r.id))::text
			FROM agent_runs r JOIN planning_sessions p ON p.id = r.session_id WHERE r.id = $1`, runID).Scan(&value)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := map[string]string{workOne: kept(workOne), workTwo: kept(workTwo)}

	composeAgentServer(t, s, modelSettings(provider.url, "fake-model"))

	for runID, want := range before {
		if state, outcome := awaitOutcome(t, s, runID); state != "failed" || outcome != "profileUnavailable" {
			t.Errorf("run %s = %s/%s, want failed/profileUnavailable", runID, state, outcome)
		}
		if got := kept(runID); got != want {
			t.Errorf("run %s lost its draft:\n%s\nwas\n%s", runID, got, want)
		}
	}
	if _, bodies := provider.received(); len(bodies) != 0 {
		t.Errorf("the model received %d requests for an earlier bundle", len(bodies))
	}
}
