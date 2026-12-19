package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

const meteredAnswer = `{"model":"gemini-test","choices":[{"finish_reason":"tool_calls","message":{"role":"assistant",` +
	`"tool_calls":[{"id":"c1","type":"function","function":{"name":"search_places","arguments":"{}"}}]}}],` +
	`"usage":{"prompt_tokens":120,"completion_tokens":30,"total_tokens":150}}`

// upstream is a local TLS stand-in for the provider. It counts the requests
// that reach it and answers each with the current answer.
type upstream struct {
	server *httptest.Server
	hits   atomic.Int64
	mu     sync.Mutex
	answer string
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	u := &upstream{answer: meteredAnswer}
	u.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		u.hits.Add(1)
		u.mu.Lock()
		answer := u.answer
		u.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(u.server.Close)
	return u
}

func (u *upstream) set(answer string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.answer = answer
}

func (u *upstream) endpoint() string { return u.server.URL + "/v1beta/openai/chat/completions" }

var meterPeople = func(context.Context) ([]string, []string, error) {
	return []string{"An", "Nguyễn Thị Linh"}, []string{"linh@example.test"}, nil
}

func meteredModel(t *testing.T, up *upstream, ceilings meterCeilings, find people) (*modelMeter, *model.Client, planning.AgentExecutionProfile) {
	t.Helper()
	meter, err := newModelMeter(up.endpoint(), realTestKey, ceilings, up.server.Client().Transport, time.Now, find)
	if err != nil {
		t.Fatal(err)
	}
	profile := planning.AgentExecutionProfile{
		Version: "real-1", Provider: "gemini", Model: "gemini-test", Endpoint: up.endpoint(),
		PromptRevision: "prompts-1", ToolSchemaRevision: planning.AgentToolSchemaRevision(),
	}.Pinned()
	client, err := model.NewClient(model.Config{Profile: profile, APIKey: realTestKey, HTTP: &http.Client{Transport: meter}})
	if err != nil {
		t.Fatal(err)
	}
	return meter, client, profile
}

func turnAt(profile planning.AgentExecutionProfile, stage, input string) planning.AgentModelRequest {
	return planning.AgentModelRequest{Profile: profile, Stage: stage, Instructions: "Plan the trip.", Input: input}
}

var wideCeilings = meterCeilings{Requests: 100, Tokens: 1_000_000}

func TestMeterRecordsEachModelCallWithoutItsContent(t *testing.T) {
	up := newUpstream(t)
	meter, client, profile := meteredModel(t, up, wideCeilings, meterPeople)

	turn, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{"travelers":["traveler-1"],"note":"Ancient temples"}`))
	if err != nil || len(turn.Calls) != 1 || turn.Calls[0].Name != "search_places" {
		t.Fatalf("the product did not get the provider's answer: %+v, %v", turn, err)
	}
	up.set(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"{\"candidates\":[]}"}}]}`)
	if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{}`)); err != nil {
		t.Fatal(err)
	}

	declared, err := planning.AgentToolDeclarations("proposal", false)
	if err != nil {
		t.Fatal(err)
	}
	state := meter.State()
	// The second answer reports no usage, so the token ceiling counts as reached.
	if state.Ceilings != wideCeilings || state.Reached != "tokens" || len(state.Calls) != 2 {
		t.Fatalf("state: %+v", state)
	}
	first, second := state.Calls[0], state.Calls[1]
	if first.Status != http.StatusOK || first.Outcome != "sent" || first.Stage != "proposal" || first.At.IsZero() ||
		first.DurationMs < 0 || first.Model == nil || *first.Model != "gemini-test" ||
		first.InputTokens == nil || *first.InputTokens != 120 || first.OutputTokens == nil || *first.OutputTokens != 30 ||
		first.TotalTokens == nil || *first.TotalTokens != 150 ||
		first.ToolsDeclared != len(declared) || first.ToolCalls == nil || *first.ToolCalls != 1 {
		t.Errorf("first call: %+v", first)
	}
	if first.Scan != (requestScan{}) {
		t.Errorf("a clean request, with a name only inside a word, was flagged: %+v", first.Scan)
	}
	if second.Model != nil || second.InputTokens != nil || second.OutputTokens != nil || second.TotalTokens != nil ||
		second.ToolCalls == nil || *second.ToolCalls != 0 {
		t.Errorf("missing usage is not unknown: %+v", second)
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"Ancient temples", "Plan the trip.", "search_places", "candidates", realTestKey} {
		if strings.Contains(string(encoded), content) {
			t.Errorf("the state keeps %q", content)
		}
	}
}

func TestMeterScansEachModelRequestForPeopleTokensAndTheKey(t *testing.T) {
	up := newUpstream(t)
	meter, client, profile := meteredModel(t, up, wideCeilings, meterPeople)
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJl"
	for _, input := range []string{
		`{"travelers":["An"]}`,
		`{"travelers":["Nguyễn Thị Linh"]}`,
		`{"contact":"linh@example.test"}`,
		`{"auth":"` + jwt + `"}`,
		`{"auth":"` + realTestKey + `"}`,
	} {
		if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", input)); err != nil {
			t.Fatal(err)
		}
	}
	calls := meter.State().Calls
	want := []requestScan{{MemberName: true}, {MemberName: true}, {Email: true}, {AccessToken: true}, {Key: true}}
	for i, scan := range want {
		if calls[i].Scan != scan {
			t.Errorf("request %d: %+v, want %+v", i+1, calls[i].Scan, scan)
		}
	}
	if got := meter.KeyExposure("a clean log"); got != (keyExposure{Received: true, InRequests: true}) {
		t.Errorf("key exposure: %+v", got)
	}
	if got := meter.KeyExposure("auth=" + realTestKey); !got.InLogs {
		t.Errorf("a log with the key: %+v", got)
	}

	unreadable, client, profile := meteredModel(t, up, wideCeilings, func(context.Context) ([]string, []string, error) {
		return nil, nil, errors.New("no database")
	})
	if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{}`)); err != nil {
		t.Fatal(err)
	}
	if scan := unreadable.State().Calls[0].Scan; !scan.Unchecked {
		t.Errorf("a scan without the people is not marked unchecked: %+v", scan)
	}
}

func TestMeterPassesOtherHostsThrough(t *testing.T) {
	up := newUpstream(t)
	other := newUpstream(t)
	meter, err := newModelMeter(up.endpoint(), realTestKey, meterCeilings{Requests: 1, Tokens: 1}, other.server.Client().Transport, time.Now, meterPeople)
	if err != nil {
		t.Fatal(err)
	}
	if got := meter.KeyExposure(""); got != (keyExposure{}) {
		t.Errorf("before any model request: %+v", got)
	}
	client := &http.Client{Transport: meter}
	for range 3 {
		response, err := client.Get(other.server.URL + "/v1/forecast")
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
	}
	if other.hits.Load() != 3 || len(meter.State().Calls) != 0 || meter.State().Reached != "" {
		t.Errorf("another host on the loopback was metered: %d hits, %+v", other.hits.Load(), meter.State())
	}
}

func spendCapReached(err error) bool {
	var failure *planning.AgentModelError
	return errors.As(err, &failure) && failure.Failure == planning.AgentProviderSpendCapReached
}

func TestMeterFailsClosedOnceACeilingIsReached(t *testing.T) {
	up := newUpstream(t)
	meter, client, profile := meteredModel(t, up, meterCeilings{Requests: 2, Tokens: 1_000_000}, meterPeople)
	for range 2 {
		if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{}`)); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{}`)); !spendCapReached(err) {
			t.Errorf("past the request ceiling: %v", err)
		}
	}
	state := meter.State()
	if up.hits.Load() != 2 || state.Reached != "requests" || len(state.Calls) != 4 ||
		state.Calls[3].Outcome != "refused" || state.Calls[3].Status != http.StatusPaymentRequired {
		t.Errorf("request ceiling: %d hits, %+v", up.hits.Load(), state)
	}

	up = newUpstream(t)
	meter, client, profile = meteredModel(t, up, meterCeilings{Requests: 100, Tokens: 200}, meterPeople)
	for range 2 {
		if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{}`)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{}`)); !spendCapReached(err) {
		t.Errorf("past the token ceiling: %v", err)
	}
	if up.hits.Load() != 2 || meter.State().Reached != "tokens" {
		t.Errorf("token ceiling: %d hits, %+v", up.hits.Load(), meter.State())
	}

	// Usage that is not reported cannot be counted, so nothing more is sent.
	up = newUpstream(t)
	up.set(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"{}"}}]}`)
	meter, client, profile = meteredModel(t, up, meterCeilings{Requests: 100, Tokens: 1_000_000}, meterPeople)
	if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{}`)); !spendCapReached(err) {
		t.Errorf("after unknown usage: %v", err)
	}
	if up.hits.Load() != 1 || meter.State().Reached != "tokens" {
		t.Errorf("unknown usage: %d hits, %+v", up.hits.Load(), meter.State())
	}
}

func TestMeterLetsConcurrentRunsTakeOnlyTheRemainingRequests(t *testing.T) {
	up := newUpstream(t)
	meter, client, profile := meteredModel(t, up, meterCeilings{Requests: 3, Tokens: 1_000_000}, meterPeople)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { _, _ = client.Turn(context.Background(), turnAt(profile, "proposal", `{}`)) })
	}
	wg.Wait()
	if up.hits.Load() != 3 || len(meter.State().Calls) != 10 {
		t.Errorf("%d requests reached the provider, %d recorded", up.hits.Load(), len(meter.State().Calls))
	}
}

func TestMeterReplacesTheNextGenerationAnswerOnce(t *testing.T) {
	up := newUpstream(t)
	meter, client, profile := meteredModel(t, up, wideCeilings, meterPeople)
	meter.InjectMalformedStopTime("2027-01-04", "p001")

	if _, err := client.Turn(t.Context(), turnAt(profile, "proposal", `{}`)); err != nil || up.hits.Load() != 1 {
		t.Fatalf("a proposal request was not sent: %v, %d hits", err, up.hits.Load())
	}
	injected, err := client.Turn(t.Context(), turnAt(profile, "generation", `{}`))
	if err != nil || up.hits.Load() != 1 {
		t.Fatalf("the generation answer was not replaced: %v, %d hits", err, up.hits.Load())
	}
	var output struct {
		Stops []struct{ Date, Place, Start, End string }
	}
	if err := json.Unmarshal(injected.Output, &output); err != nil || len(output.Stops) != 1 ||
		output.Stops[0].Date != "2027-01-04" || output.Stops[0].Place != "p001" || output.Stops[0].Start != "9:00" {
		t.Errorf("injected output: %s, %v", injected.Output, err)
	}
	if _, err := client.Turn(t.Context(), turnAt(profile, "generation", `{}`)); err != nil || up.hits.Load() != 2 {
		t.Errorf("the repair turn did not reach the provider: %v, %d hits", err, up.hits.Load())
	}

	calls := meter.State().Calls
	if len(calls) != 3 || calls[1].Outcome != "injected" || calls[1].Stage != "draft" || calls[1].TotalTokens != nil ||
		calls[2].Outcome != "sent" || calls[2].Stage != "draft" {
		t.Errorf("calls: %+v", calls)
	}
}

func TestRequestShapeNamesTheStageByItsTools(t *testing.T) {
	proposal, _, err := planning.AgentStageOutputSchema("proposal")
	if err != nil {
		t.Fatal(err)
	}
	generation, _, err := planning.AgentStageOutputSchema("generation")
	if err != nil {
		t.Fatal(err)
	}
	tools := func(names ...string) []byte {
		var declared []string
		for _, name := range names {
			declared = append(declared, `{"type":"function","function":{"name":"`+name+`"}}`)
		}
		return []byte(`{"model":"m","tools":[` + strings.Join(declared, ",") + `]}`)
	}
	for name, tc := range map[string]struct {
		body  []byte
		stage string
		count int
	}{
		// The proposal stage reads its evidence first and offers no tools.
		"no tools":         {[]byte(`{"model":"m","messages":[]}`), proposal, 0},
		"generation tools": {tools("get_menu", "get_travel_time", "get_weather"), generation, 3},
		"unknown tools":    {tools("get_menu"), "", 1},
	} {
		stage, count := requestShape(tc.body)
		if stage != tc.stage || count != tc.count {
			t.Errorf("%s: %q, %d; want %q, %d", name, stage, count, tc.stage, tc.count)
		}
	}
}
