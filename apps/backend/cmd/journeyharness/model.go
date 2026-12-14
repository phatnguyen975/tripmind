package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// modelHost is a reserved name, so a request that missed the transport could
// not reach any provider.
const (
	modelHost     = "agent-model.journey.test"
	modelEndpoint = "https://" + modelHost + "/v1/chat/completions"
)

type scriptedCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// scriptedTurn is the answer to one model request: exactly one of tool calls,
// a JSON output, free text or a failure.
type scriptedTurn struct {
	ToolCalls []scriptedCall  `json:"toolCalls,omitempty"`
	Output    json.RawMessage `json:"output,omitempty"`
	Text      *string         `json:"text,omitempty"`
	Failure   string          `json:"failure,omitempty"`
	// Hold names a turn that waits for its release before it answers.
	Hold string `json:"hold,omitempty"`
}

// failures are the provider refusals a turn can script, as the product's
// adapter classifies them.
var failures = map[string]struct {
	status int
	body   string
}{
	"unavailable":     {http.StatusServiceUnavailable, `{}`},
	"throttled":       {http.StatusTooManyRequests, `{}`},
	"quotaExhausted":  {http.StatusTooManyRequests, `{"error":{"code":"quota_exceeded"}}`},
	"spendCapReached": {http.StatusPaymentRequired, `{}`},
}

func (t scriptedTurn) check() error {
	answers := 0
	for _, present := range []bool{len(t.ToolCalls) > 0, t.Output != nil, t.Text != nil, t.Failure != ""} {
		if present {
			answers++
		}
	}
	if answers != 1 {
		return errors.New("a turn needs exactly one of toolCalls, output, text or failure")
	}
	if _, known := failures[t.Failure]; t.Failure != "" && !known {
		return fmt.Errorf("unknown failure %q", t.Failure)
	}
	return nil
}

type modelRequest struct {
	// Stage is the run stage the requested output belongs to.
	Stage  string    `json:"stage"`
	Body   string    `json:"body"`
	Status int       `json:"status"`
	At     time.Time `json:"at"`
}

type modelState struct {
	Pending  int            `json:"pending"`
	Held     []string       `json:"held"`
	Requests []modelRequest `json:"requests"`
}

type queuedTurn struct {
	scriptedTurn
	// released is closed when the turn may answer.
	released chan struct{}
}

// scriptedModel stands in for the hosted model. It is a harness-only transport
// that answers the reserved model host from a queue of scripted turns, first
// in first out, and forwards every other host. A request with no turn left
// fails, so nothing reaches a provider and nothing waits.
type scriptedModel struct {
	next http.RoundTripper
	now  func() time.Time

	mu       sync.Mutex
	queue    []*queuedTurn
	gates    []*queuedTurn
	held     []string
	requests []modelRequest
	// key is the credential of the latest request. No state reports it.
	key string
	// reset is closed and replaced by Reset, which ends every held turn.
	reset chan struct{}
}

func newScriptedModel(next http.RoundTripper, now func() time.Time) *scriptedModel {
	return &scriptedModel{next: next, now: now, reset: make(chan struct{})}
}

// Queue appends turns. It appends none when one of them is not usable.
func (m *scriptedModel) Queue(turns ...scriptedTurn) error {
	for _, turn := range turns {
		if err := turn.check(); err != nil {
			return err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, turn := range turns {
		queued := &queuedTurn{scriptedTurn: turn, released: make(chan struct{})}
		if turn.Hold == "" {
			close(queued.released)
		} else {
			m.gates = append(m.gates, queued)
		}
		m.queue = append(m.queue, queued)
	}
	return nil
}

// Release lets every turn held under the key answer, whether or not its request
// has arrived. It reports whether there was one.
func (m *scriptedModel) Release(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	m.gates = slices.DeleteFunc(m.gates, func(turn *queuedTurn) bool {
		if turn.Hold != key {
			return false
		}
		close(turn.released)
		found = true
		return true
	})
	return found
}

// Reset drops the queued turns and the recorded requests, and fails the turns
// that are held.
func (m *scriptedModel) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	close(m.reset)
	m.reset = make(chan struct{})
	m.queue, m.gates, m.held, m.requests = nil, nil, nil, nil
}

// State reports the turns not yet asked for, the keys that have a waiting
// request and every model request so far. Credentials are never recorded.
func (m *scriptedModel) State() modelState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return modelState{
		Pending:  len(m.queue),
		Held:     append([]string{}, m.held...),
		Requests: append([]modelRequest{}, m.requests...),
	}
}

// RoundTrip implements http.RoundTripper.
func (m *scriptedModel) RoundTrip(req *http.Request) (*http.Response, error) {
	if !strings.EqualFold(req.URL.Hostname(), modelHost) {
		return m.next.RoundTrip(req)
	}
	var body []byte
	if req.Body != nil {
		read, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
		body = read
	}
	turn, call, reset := m.take(body, strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer "))
	if turn == nil {
		return modelResponse(req, http.StatusInternalServerError, `{}`), nil
	}
	if err := m.await(req, turn, reset); err != nil {
		return nil, err
	}
	status, answer := turn.answer(call)
	m.mu.Lock()
	// A reset drops the record this status belongs to.
	if reset == m.reset && call <= len(m.requests) {
		m.requests[call-1].Status = status
	}
	m.mu.Unlock()
	return modelResponse(req, status, answer), nil
}

// take records the request and removes the next turn from the queue.
func (m *scriptedModel) take(body []byte, key string) (*queuedTurn, int, chan struct{}) {
	var sent struct {
		ResponseFormat struct {
			JSONSchema struct {
				Name string `json:"name"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	// A body that names no stage is recorded without one.
	_ = json.Unmarshal(body, &sent)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.key = key
	record := modelRequest{Stage: sent.ResponseFormat.JSONSchema.Name, Body: string(body), At: m.now()}
	if len(m.queue) == 0 {
		record.Status = http.StatusInternalServerError
		m.requests = append(m.requests, record)
		return nil, len(m.requests), m.reset
	}
	m.requests = append(m.requests, record)
	turn := m.queue[0]
	m.queue = m.queue[1:]
	return turn, len(m.requests), m.reset
}

// await holds the request until its turn is released. It ends with the
// request's context, and a reset fails the request as a lost connection would.
func (m *scriptedModel) await(req *http.Request, turn *queuedTurn, reset chan struct{}) error {
	select {
	case <-turn.released:
		return nil
	default:
	}
	m.mu.Lock()
	m.held = append(m.held, turn.Hold)
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if i := slices.Index(m.held, turn.Hold); i >= 0 {
			m.held = slices.Delete(m.held, i, i+1)
		}
	}()
	select {
	case <-turn.released:
		return nil
	case <-reset:
		return errors.New("journey harness: the scripted model was reset")
	case <-req.Context().Done():
		return req.Context().Err()
	}
}

// answer renders the turn as the Chat Completions endpoint would.
func (t *queuedTurn) answer(call int) (int, string) {
	if failed, ok := failures[t.Failure]; ok {
		return failed.status, failed.body
	}
	finish, message := "stop", map[string]any{"role": "assistant"}
	switch {
	case len(t.ToolCalls) > 0:
		finish = "tool_calls"
		calls := make([]any, len(t.ToolCalls))
		for i, scripted := range t.ToolCalls {
			arguments := string(scripted.Arguments)
			if arguments == "" {
				arguments = "{}"
			}
			calls[i] = map[string]any{"id": fmt.Sprintf("call-%d-%d", call, i+1), "type": "function",
				"function": map[string]string{"name": scripted.Name, "arguments": arguments}}
		}
		message["tool_calls"] = calls
	case t.Output != nil:
		message["content"] = string(t.Output)
	default:
		message["content"] = *t.Text
	}
	encoded, err := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"finish_reason": finish, "message": message}},
		"usage":   map[string]int{"prompt_tokens": 100, "completion_tokens": 50},
	})
	if err != nil {
		return http.StatusInternalServerError, `{}`
	}
	return http.StatusOK, string(encoded)
}

func modelResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status, Status: fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Request: req,
		Header: http.Header{"Content-Type": []string{"application/json"}},
		Body:   io.NopCloser(bytes.NewBufferString(body)), ContentLength: int64(len(body)),
	}
}
