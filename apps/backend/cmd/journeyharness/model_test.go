package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// productModel is the product's own adapter, sending through the provider.
func productModel(t *testing.T, provider http.RoundTripper) (*model.Client, planning.AgentModelRequest) {
	t.Helper()
	profile := planning.AgentExecutionProfile{
		Version: "journey-1", Provider: "gemini", Model: "journey-scripted", Endpoint: modelEndpoint,
		PromptRevision: "prompts-1", ToolSchemaRevision: planning.AgentToolSchemaRevision(),
	}.Pinned()
	client, err := model.NewClient(model.Config{
		Profile: profile, APIKey: "journey-model-key", HTTP: &http.Client{Transport: provider},
	})
	if err != nil {
		t.Fatal(err)
	}
	return client, planning.AgentModelRequest{Profile: profile, Stage: "proposal", Instructions: "Propose.", Input: `{"travelers":["traveler-1"]}`}
}

func offline(t *testing.T) *scriptedModel {
	t.Helper()
	return newScriptedModel(transportFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("a request left the harness for %s", r.URL.Host)
		return nil, errors.New("offline")
	}), time.Now)
}

func queue(t *testing.T, provider *scriptedModel, turns ...scriptedTurn) {
	t.Helper()
	if err := provider.Queue(turns...); err != nil {
		t.Fatal(err)
	}
}

func failureOf(err error) planning.AgentProviderFailure {
	var failed *planning.AgentModelError
	if errors.As(err, &failed) {
		return failed.Failure
	}
	return 0
}

func TestScriptedModelAnswersTheProductAdapterInQueueOrder(t *testing.T) {
	provider := offline(t)
	client, request := productModel(t, provider)
	text := "not a schedule"
	queue(t, provider,
		scriptedTurn{ToolCalls: []scriptedCall{{Name: "search_places", Arguments: json.RawMessage(`{"setting":"indoor"}`)}}},
		scriptedTurn{Output: json.RawMessage(`{"candidates":[],"dayFrame":[]}`)},
		scriptedTurn{Text: &text},
	)

	calls, err := client.Turn(t.Context(), request)
	if err != nil || len(calls.Calls) != 1 || calls.Calls[0].Name != "search_places" ||
		string(calls.Calls[0].Arguments) != `{"setting":"indoor"}` || calls.Calls[0].Ref == "" {
		t.Errorf("tool turn = %+v, %v", calls, err)
	}
	answer, err := client.Turn(t.Context(), request)
	if err != nil || answer.InvalidOutput || string(answer.Output) != `{"candidates":[],"dayFrame":[]}` {
		t.Errorf("output turn = %s, %v", answer.Output, err)
	}
	malformed, err := client.Turn(t.Context(), request)
	if err != nil || !malformed.InvalidOutput {
		t.Errorf("malformed turn = %+v, %v", malformed, err)
	}
	state := provider.State()
	if state.Pending != 0 || len(state.Requests) != 3 || state.Requests[0].Stage != "proposal" ||
		!strings.Contains(state.Requests[0].Body, `traveler-1`) || strings.Contains(state.Requests[0].Body, "journey-model-key") {
		t.Errorf("state = %+v", state)
	}
}

func TestScriptedModelFailuresAreClassifiedByTheProductAdapter(t *testing.T) {
	provider := offline(t)
	client, request := productModel(t, provider)
	for name, want := range map[string]planning.AgentProviderFailure{
		"unavailable":     planning.AgentProviderUnavailable,
		"throttled":       planning.AgentProviderThrottled,
		"quotaExhausted":  planning.AgentProviderQuotaExhausted,
		"spendCapReached": planning.AgentProviderSpendCapReached,
	} {
		queue(t, provider, scriptedTurn{Failure: name})
		if _, err := client.Turn(t.Context(), request); failureOf(err) != want {
			t.Errorf("%s = %v, want failure %v", name, err, want)
		}
	}
}

func TestScriptedModelRefusesATurnWithoutExactlyOneAnswer(t *testing.T) {
	provider := offline(t)
	text := "x"
	for name, turn := range map[string]scriptedTurn{
		"none":            {},
		"two":             {Text: &text, Failure: "unavailable"},
		"unknown failure": {Failure: "exploded"},
	} {
		if err := provider.Queue(turn); err == nil {
			t.Errorf("%s: queued", name)
		}
	}
	if pending := provider.State().Pending; pending != 0 {
		t.Errorf("pending = %d", pending)
	}
}

func TestScriptedModelFailsAnUnscriptedRequestAndForwardsOtherHosts(t *testing.T) {
	forwarded := []string{}
	provider := newScriptedModel(transportFunc(func(r *http.Request) (*http.Response, error) {
		forwarded = append(forwarded, r.URL.Host)
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody, Header: http.Header{}}, nil
	}), time.Now)
	client, request := productModel(t, provider)

	if _, err := client.Turn(t.Context(), request); failureOf(err) != planning.AgentProviderUnavailable {
		t.Errorf("unscripted turn = %v", err)
	}
	other, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.open-meteo.com/v1/forecast", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := provider.RoundTrip(other)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if !slices.Equal(forwarded, []string{"api.open-meteo.com"}) {
		t.Errorf("forwarded = %v", forwarded)
	}
}

func turnResult(ctx context.Context, client *model.Client, request planning.AgentModelRequest) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := client.Turn(ctx, request)
		done <- err
	}()
	return done
}

func awaitHeld(t *testing.T, provider *scriptedModel, key string) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); !slices.Contains(provider.State().Held, key); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no request is held at %q", key)
		}
	}
}

func finished(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("the model request did not end")
		return nil
	}
}

func TestScriptedModelHoldsATurnUntilReleasedCancelledOrReset(t *testing.T) {
	provider := offline(t)
	client, request := productModel(t, provider)
	held := func(key string) scriptedTurn {
		return scriptedTurn{Output: json.RawMessage(`{"stops":[]}`), Hold: key}
	}

	queue(t, provider, held("release"))
	released := turnResult(t.Context(), client, request)
	awaitHeld(t, provider, "release")
	select {
	case err := <-released:
		t.Fatalf("the held turn ended early: %v", err)
	default:
	}
	if !provider.Release("release") {
		t.Error("release found no held turn")
	}
	if err := finished(t, released); err != nil {
		t.Errorf("released turn = %v", err)
	}

	queue(t, provider, held("cancel"))
	ctx, cancel := context.WithCancel(t.Context())
	cancelled := turnResult(ctx, client, request)
	awaitHeld(t, provider, "cancel")
	cancel()
	if err := finished(t, cancelled); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled turn = %v", err)
	}

	queue(t, provider, held("reset"), held("never"))
	reset := turnResult(t.Context(), client, request)
	awaitHeld(t, provider, "reset")
	provider.Reset()
	if err := finished(t, reset); failureOf(err) != planning.AgentProviderUnavailable {
		t.Errorf("turn held across a reset = %v", err)
	}
	if state := provider.State(); state.Pending != 0 || len(state.Held) != 0 || len(state.Requests) != 0 {
		t.Errorf("state after reset = %+v", state)
	}
}
