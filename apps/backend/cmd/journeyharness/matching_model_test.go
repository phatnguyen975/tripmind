package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func matchingChatRequest(t *testing.T, labels ...string) *http.Request {
	t.Helper()
	payload := map[string]any{
		"model": "journey-matching-model",
		"response_format": map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "match_scores",
				"strict": true,
				"schema": map[string]any{
					"type":     "object",
					"required": labels,
				},
			},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, matchingModelEndpoint, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer journey-matching-key")
	return req
}

func TestMatchingModelAutoScoresRequestedLabels(t *testing.T) {
	m := newMatchingModel(http.DefaultTransport, time.Now)
	resp, err := m.RoundTrip(matchingChatRequest(t, "c1", "c2"))
	if err != nil {
		t.Fatalf("RoundTrip error = %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d; want 200", resp.StatusCode)
	}

	var envelope struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if len(envelope.Choices) != 1 {
		t.Fatalf("choices = %d; want 1", len(envelope.Choices))
	}
	var scores map[string]int
	if err := json.Unmarshal([]byte(envelope.Choices[0].Message.Content), &scores); err != nil {
		t.Fatalf("decode content: %v", err)
	}
	if len(scores) != 2 || scores["c1"] < 0 || scores["c1"] > 100 || scores["c2"] < 0 || scores["c2"] > 100 {
		t.Fatalf("scores = %v; want valid 0..100 scores for c1 and c2", scores)
	}
}

func TestMatchingModelScriptedFailureAndReset(t *testing.T) {
	m := newMatchingModel(http.DefaultTransport, time.Now)
	if err := m.Queue(scriptedTurn{Failure: "unavailable"}); err != nil {
		t.Fatalf("Queue error = %v", err)
	}
	resp, err := m.RoundTrip(matchingChatRequest(t, "c1"))
	if err != nil {
		t.Fatalf("RoundTrip error = %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d; want 503", resp.StatusCode)
	}

	// Subsequent request falls back to auto-scoring.
	resp2, err := m.RoundTrip(matchingChatRequest(t, "c1"))
	if err != nil {
		t.Fatalf("RoundTrip2 error = %v", err)
	}
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("status2 = %d; want 200", resp2.StatusCode)
	}

	m.Reset()
	if len(m.State().Requests) != 0 {
		t.Fatalf("requests after reset = %d; want 0", len(m.State().Requests))
	}
}

func TestMatchingModelHoldAndRelease(t *testing.T) {
	m := newMatchingModel(http.DefaultTransport, time.Now)
	if err := m.Queue(scriptedTurn{
		Output: json.RawMessage(`{"c1":88}`),
		Hold:   "recheck-gate",
	}); err != nil {
		t.Fatalf("Queue error = %v", err)
	}

	done := make(chan int, 1)
	go func() {
		resp, err := m.RoundTrip(matchingChatRequest(t, "c1"))
		if err != nil {
			done <- 0
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		done <- resp.StatusCode
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(m.State().Held) == 1 && m.State().Held[0] == "recheck-gate" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(m.State().Held) != 1 {
		t.Fatalf("held = %v; want [recheck-gate]", m.State().Held)
	}

	if !m.Release("recheck-gate") {
		t.Fatal("Release(recheck-gate) = false; want true")
	}
	if code := <-done; code != http.StatusOK {
		t.Fatalf("status = %d; want 200", code)
	}
}

func TestMatchingModelForwardsOtherHosts(t *testing.T) {
	called := false
	next := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("ok")),
			Request:    req,
		}, nil
	})
	m := newMatchingModel(next, time.Now)
	req, _ := http.NewRequest(http.MethodGet, "https://example.test/health", nil)
	resp, err := m.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip error = %v", err)
	}
	_ = resp.Body.Close()
	if !called {
		t.Fatal("expected non-matching host to be forwarded")
	}
}
