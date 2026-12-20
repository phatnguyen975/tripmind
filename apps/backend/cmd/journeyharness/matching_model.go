package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	matchingModelHost     = "matching-model.journey.test"
	matchingModelEndpoint = "https://" + matchingModelHost + "/v1/chat/completions"
)

// matchingModel stands in for the hosted matching scoring model. It intercepts
// requests to matchingModelHost, serves any queued scriptedTurn (including
// held turns for mid-call recheck testing), and otherwise auto-scores the
// requested candidate labels deterministically.
type matchingModel struct {
	next http.RoundTripper
	now  func() time.Time

	mu       sync.Mutex
	queue    []*queuedTurn
	gates    []*queuedTurn
	held     []string
	requests []modelRequest
	reset    chan struct{}
}

func newMatchingModel(next http.RoundTripper, now func() time.Time) *matchingModel {
	return &matchingModel{next: next, now: now, reset: make(chan struct{})}
}

// Queue appends scripted turns for upcoming matching requests.
func (m *matchingModel) Queue(turns ...scriptedTurn) error {
	for _, turn := range turns {
		if err := turn.check(); err != nil {
			return err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, turn := range turns {
		m.queue = append(m.queue, &queuedTurn{
			scriptedTurn: turn,
			released:     make(chan struct{}),
		})
	}
	return nil
}

// Release unblocks the oldest held turn matching name.
func (m *matchingModel) Release(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, gate := range m.gates {
		if gate.Hold == name {
			close(gate.released)
			m.gates = append(m.gates[:i], m.gates[i+1:]...)
			return true
		}
	}
	return false
}

// State returns a snapshot of queued, held, and recorded requests.
func (m *matchingModel) State() modelState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return modelState{
		Pending:  len(m.queue),
		Held:     slices.Clone(m.held),
		Requests: slices.Clone(m.requests),
	}
}

// Reset clears queued turns, releases any held turns, and clears recorded requests.
func (m *matchingModel) Reset() {
	m.mu.Lock()
	oldReset := m.reset
	m.reset = make(chan struct{})
	m.queue = nil
	m.gates = nil
	m.held = nil
	m.requests = nil
	m.mu.Unlock()
	close(oldReset)
}

func (m *matchingModel) RoundTrip(req *http.Request) (*http.Response, error) {
	if !strings.EqualFold(req.URL.Hostname(), matchingModelHost) {
		return m.next.RoundTrip(req)
	}

	var bodyBytes []byte
	if req.Body != nil {
		bodyBytes, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}

	m.mu.Lock()
	resetCh := m.reset
	var turn *queuedTurn
	if len(m.queue) > 0 {
		turn = m.queue[0]
		m.queue = m.queue[1:]
		if turn.Hold != "" {
			m.gates = append(m.gates, turn)
			m.held = append(m.held, turn.Hold)
		}
	}
	m.mu.Unlock()

	if turn != nil && turn.Hold != "" {
		select {
		case <-turn.released:
		case <-resetCh:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}

	status, respBody := m.buildResponse(turn, bodyBytes)

	m.mu.Lock()
	m.requests = append(m.requests, modelRequest{
		Stage:  "matching",
		Body:   string(bodyBytes),
		Status: status,
		At:     m.now().UTC(),
	})
	m.mu.Unlock()

	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(respBody)),
		Request:    req,
	}, nil
}

func (m *matchingModel) buildResponse(turn *queuedTurn, reqBody []byte) (int, []byte) {
	if turn != nil {
		if turn.Failure != "" {
			f := failures[turn.Failure]
			return f.status, []byte(f.body)
		}
		if turn.Text != nil {
			return http.StatusOK, chatCompletionBody(*turn.Text)
		}
		if turn.Output != nil {
			return http.StatusOK, chatCompletionBody(string(turn.Output))
		}
	}
	return http.StatusOK, chatCompletionBody(autoScoreJSON(reqBody))
}

func chatCompletionBody(content string) []byte {
	payload := map[string]any{
		"choices": []map[string]any{
			{
				"finish_reason": "stop",
				"message": map[string]any{
					"role":    "assistant",
					"content": content,
				},
			},
		},
		"usage": map[string]any{
			"prompt_tokens":     10,
			"completion_tokens": 5,
			"total_tokens":      15,
		},
	}
	raw, _ := json.Marshal(payload)
	return raw
}

func autoScoreJSON(reqBody []byte) string {
	var parsed struct {
		ResponseFormat struct {
			JSONSchema struct {
				Schema struct {
					Required []string `json:"required"`
				} `json:"schema"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	_ = json.Unmarshal(reqBody, &parsed)
	scores := make(map[string]int, len(parsed.ResponseFormat.JSONSchema.Schema.Required))
	for i, label := range parsed.ResponseFormat.JSONSchema.Schema.Required {
		score := 88 - (i * 7)
		if score < 10 {
			score = 10
		}
		scores[label] = score
	}
	raw, _ := json.Marshal(scores)
	return string(raw)
}
