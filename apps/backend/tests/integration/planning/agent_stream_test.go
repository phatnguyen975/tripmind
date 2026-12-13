//go:build integration

package planningintegration

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// servedAgent is the production composition on the loopback.
type servedAgent struct {
	url string
	// shutDown cancels the context the server was composed under, which is
	// what bootstrap.Run does first when it is told to stop.
	shutDown context.CancelFunc
	tokens   func(account string) string
}

func serveAgent(t *testing.T, s *startServer, model map[string]string, stages bootstrap.AgentStages) servedAgent {
	t.Helper()
	ctx, cancel := context.WithCancel(s.ctx)
	handler, closeHandler, err := bootstrap.NewHandlerWithAgentStages(ctx, agentServerSettings(s.store, model),
		"https://tripmind.example.test", stages)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	// Cleanups run last first. Close waits for every handler, so the streams
	// are cut before it, and the pool closes after both.
	t.Cleanup(closeHandler)
	t.Cleanup(server.Close)
	t.Cleanup(func() {
		cancel()
		server.CloseClientConnections()
	})
	return servedAgent{url: server.URL, shutDown: cancel, tokens: func(account string) string {
		token, err := s.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return token
	}}
}

// send sends a request as the account. A stream that does not end fails its
// reader after 30 seconds.
func (a servedAgent) send(t *testing.T, method, path, account, body string) *http.Response {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, method, a.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+a.tokens(account))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", strings.Repeat("s", 16))
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func bodyOf(t *testing.T, response *http.Response) string {
	t.Helper()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// insertUpcomingWorkspace is an Agent workspace whose trip is a week ahead of
// the composed server's clock, and returns its date.
func insertUpcomingWorkspace(s *startServer) (date string) {
	date = time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft, request: `{"v":1,"days":[{"date":"` + date +
		`","opensAtMinute":480,"closesAtMinute":1260}],"startingPlaceId":"p017","individualBudgetVnd":1000000,` +
		`"participantIds":["` + linhID + `"]}`})
	return date
}

const runsPath = "/planning-sessions/" + readOne + "/agent-runs"

// admit starts a run of the workspace and returns its identifier.
func (a servedAgent) admit(t *testing.T, s *startServer) (runID string) {
	t.Helper()
	response := a.send(t, http.MethodPost, runsPath, linhID, `{"inputRevision":1}`)
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("admission = %d: %s", response.StatusCode, bodyOf(t, response))
	}
	if err := s.conn.QueryRow(s.ctx, `SELECT id FROM agent_runs`).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	return runID
}

type progressEvent struct {
	id    int64
	state string
	data  string
}

type progressStream struct{ lines *bufio.Reader }

func (a servedAgent) follow(t *testing.T, runID string) (progressStream, *http.Response) {
	t.Helper()
	response := a.send(t, http.MethodGet, runsPath+"/"+runID+"/events", linhID, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stream = %d: %s", response.StatusCode, bodyOf(t, response))
	}
	return progressStream{lines: bufio.NewReader(response.Body)}, response
}

// next returns the next progress event, passing over heartbeats, or false when
// the server ends the response.
func (p progressStream) next(t *testing.T) (progressEvent, bool) {
	t.Helper()
	var event progressEvent
	for {
		line, err := p.lines.ReadString('\n')
		if errors.Is(err, io.EOF) && line == "" && event == (progressEvent{}) {
			return progressEvent{}, false
		}
		if err != nil {
			t.Fatalf("read the stream: %v", err)
		}
		switch line = strings.TrimSuffix(line, "\n"); {
		case strings.HasPrefix(line, "id: "):
			if event.id, err = strconv.ParseInt(line[len("id: "):], 10, 64); err != nil {
				t.Fatal(err)
			}
		case strings.HasPrefix(line, "data: "):
			event.data = line[len("data: "):]
			var body struct {
				State            string
				ProgressRevision int64
			}
			if err := json.Unmarshal([]byte(event.data), &body); err != nil || body.ProgressRevision != event.id {
				t.Fatalf("event %d = %s, %v", event.id, event.data, err)
			}
			event.state = body.State
		case line == "" && event.id != 0:
			return event, true
		case line == "":
			event = progressEvent{}
		}
	}
}

// keptProgress is the run's saved state and progress revision.
func keptProgress(t *testing.T, s *startServer, runID string) (state string, revision int64) {
	t.Helper()
	if err := s.conn.QueryRow(s.ctx, `SELECT state, progress_revision FROM agent_runs WHERE id = $1`,
		runID).Scan(&state, &revision); err != nil {
		t.Fatal(err)
	}
	return state, revision
}

// FEAT-006-T07.5-AC-02, and AC-01: the runner's Notify reaches the notifier.
func TestAgentProgressStreamDeliversTheRunnersRevisions(t *testing.T) {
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
	date := insertUpcomingWorkspace(s)
	var candidates []map[string]any
	for i := 1; i <= 10; i++ {
		candidates = append(candidates, map[string]any{"place": fmt.Sprintf("p%03d", i), "scores": []any{
			map[string]any{"member": "traveler-1", "score": 8, "rationale": "Fits the trip."}}})
	}
	provider := newFakeModel(t, toolRound(),
		answer(t, map[string]any{"candidates": candidates, "dayFrame": []any{
			map[string]any{"date": date, "period": "morning", "placeIds": []string{"p001"}}}}))

	// Claiming takes this lock first, so the run stays queued while it is held.
	gate, err := s.pool.Begin(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gate.Rollback(s.ctx) }()
	if _, err := gate.Exec(s.ctx, `SELECT pg_advisory_xact_lock(hashtextextended('planning-agent-processing', 0))`); err != nil {
		t.Fatal(err)
	}
	server := serveAgent(t, s, modelSettings(provider.url, "fake-model"), bootstrap.AgentStages{})
	runID := server.admit(t, s)
	stream, _ := server.follow(t, runID)
	last, ok := stream.next(t)
	if !ok || last.state != "queued" {
		t.Fatalf("first event = %+v, %t", last, ok)
	}

	released := time.Now()
	if err := gate.Commit(s.ctx); err != nil {
		t.Fatal(err)
	}
	for event, more := stream.next(t); more; event, more = stream.next(t) {
		if event.id <= last.id {
			t.Errorf("revision %d followed %d", event.id, last.id)
		}
		last = event
	}

	// The stream rereads only every 10 seconds, so ending sooner shows that the
	// runner's signal reached it.
	if elapsed := time.Since(released); elapsed > 5*time.Second {
		t.Errorf("the stream ended %s after the run was released", elapsed)
	}
	state, revision := keptProgress(t, s, runID)
	if last.state != "awaitingConfirmation" || state != "awaiting_confirmation" || last.id != revision {
		t.Errorf("last event = %d %s, run = %d %s", last.id, last.state, revision, state)
	}
}

// heldStages run nothing: each stage is handed to the test and then waits for
// the server to stop.
func heldStages() (bootstrap.AgentStages, <-chan planning.AgentStage) {
	entered := make(chan planning.AgentStage, 1)
	return bootstrap.AgentStages{
		ResolveProfile: func(_ context.Context, version string) (planning.AgentExecutionProfile, error) {
			return planning.AgentExecutionProfile{Version: version, Provider: "fake", Model: "fixture",
				PromptRevision: "fixture", ToolSchemaRevision: "fixture"}, nil
		},
		Execute: func(ctx context.Context, stage planning.AgentStage) (planning.AgentStageOutput, error) {
			entered <- stage
			<-ctx.Done()
			return planning.AgentStageOutput{}, ctx.Err()
		},
	}, entered
}

// processingRun serves a workspace whose run is being processed.
func processingRun(t *testing.T) (*startServer, servedAgent, planning.AgentStage) {
	t.Helper()
	s := newStartServer(t)
	insertUpcomingWorkspace(s)
	stages, entered := heldStages()
	server := serveAgent(t, s, map[string]string{"AGENT_MODEL_PROFILE_VERSION": "bundle-1"}, stages)
	server.admit(t, s)
	select {
	case stage := <-entered:
		return s, server, stage
	case <-time.After(10 * time.Second):
		t.Fatal("the run was not claimed")
		return nil, servedAgent{}, planning.AgentStage{}
	}
}

// FEAT-006-T07.5-AC-03, and AC-01: shutting the server down ends open streams.
func TestAgentProgressStreamReconnectsToTheSameRun(t *testing.T) {
	s, server, stage := processingRun(t)
	runID := stage.Claim.RunID
	stream, response := server.follow(t, runID)
	first, ok := stream.next(t)
	if !ok || first.state != "processing" {
		t.Fatalf("first event = %+v, %t", first, ok)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}

	// The run goes on while nobody follows it.
	if err := stage.Save(s.ctx, planning.AgentStageData{}, planning.AgentProgress{Milestone: "checkingSchedule"}); err != nil {
		t.Fatal(err)
	}
	read := server.send(t, http.MethodGet, runsPath+"/"+runID, linhID, "")
	snapshot := bodyOf(t, read)
	if read.StatusCode != http.StatusOK || !strings.Contains(snapshot, `"milestone":"checkingSchedule"`) {
		t.Fatalf("snapshot = %d %s", read.StatusCode, snapshot)
	}
	again, _ := server.follow(t, runID)
	resumed, ok := again.next(t)

	if !ok || resumed.data != snapshot || resumed.id <= first.id {
		t.Errorf("first event after reconnecting = %d %s, snapshot %s", resumed.id, resumed.data, snapshot)
	}
	var runs int
	if err := s.conn.QueryRow(s.ctx, `SELECT count(*) FROM agent_runs WHERE session_id = $1`, readOne).Scan(&runs); err != nil || runs != 1 {
		t.Errorf("runs of the session = %d, %v", runs, err)
	}

	stopped := time.Now()
	server.shutDown()
	if event, more := again.next(t); more {
		t.Errorf("an event followed the shutdown: %+v", event)
	}
	if elapsed := time.Since(stopped); elapsed > 5*time.Second {
		t.Errorf("the stream ended %s after the shutdown", elapsed)
	}
	refused := server.send(t, http.MethodGet, runsPath+"/"+runID+"/events", linhID, "")
	if body := bodyOf(t, refused); refused.StatusCode != http.StatusServiceUnavailable ||
		!strings.Contains(body, "urn:tripmind:problem:agent-stream-unavailable") {
		t.Errorf("stream after the shutdown = %d %s", refused.StatusCode, body)
	}
}

// FEAT-006-T07.5-AC-04
func TestAgentProgressStreamClosesWhenTheAccountIsSuspendedInTheDatabase(t *testing.T) {
	s, server, stage := processingRun(t)
	runID := stage.Claim.RunID
	stream, _ := server.follow(t, runID)
	if _, ok := stream.next(t); !ok {
		t.Fatal("no first event")
	}
	state, revision := keptProgress(t, s, runID)

	suspended := time.Now()
	s.exec(`UPDATE accounts SET status = 'suspended' WHERE id = $1`, linhID)

	if event, more := stream.next(t); more {
		t.Errorf("an event followed the suspension: %+v", event)
	}
	// The next check is due within the contract's 15 seconds.
	if elapsed := time.Since(suspended); elapsed > 15*time.Second {
		t.Errorf("the stream ended %s after the suspension", elapsed)
	}
	read := server.send(t, http.MethodGet, runsPath+"/"+runID, linhID, "")
	confirm := server.send(t, http.MethodPost, runsPath+"/"+runID+"/confirmation", linhID, `{"selectionRevision":1}`)
	if read.StatusCode != http.StatusForbidden || confirm.StatusCode != http.StatusForbidden {
		t.Errorf("read = %d, confirmation = %d, want 403", read.StatusCode, confirm.StatusCode)
	}
	if afterState, afterRevision := keptProgress(t, s, runID); afterState != state || afterRevision != revision {
		t.Errorf("run = %d %s, was %d %s", afterRevision, afterState, revision, state)
	}
	other := server.send(t, http.MethodGet, runsPath+"/"+runID+"/events", minhID, "")
	if body := bodyOf(t, other); other.StatusCode != http.StatusNotFound ||
		!strings.Contains(body, "urn:tripmind:problem:planning-session-not-found") || strings.Contains(body, runID) {
		t.Errorf("another member's stream = %d %s", other.StatusCode, body)
	}
}
