package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// meterCeilings bound what a real-model harness may send.
type meterCeilings struct {
	Requests int   `json:"requests"`
	Tokens   int64 `json:"tokens"`
}

// requestScan says what a model request carried. It holds no value it found.
type requestScan struct {
	MemberName  bool `json:"memberName"`
	Email       bool `json:"email"`
	AccessToken bool `json:"accessToken"`
	Key         bool `json:"key"`
	// Unchecked is true when the people to look for could not be read.
	Unchecked bool `json:"unchecked"`
}

// The outcomes of a model request: sent to the provider, refused by a ceiling,
// or answered by an injected fault.
const (
	callSent     = "sent"
	callRefused  = "refused"
	callInjected = "injected"
)

// meterCall is one model request as the meter saw it. Unknown values are null.
// Status 0 is a request that got no response.
type meterCall struct {
	At            time.Time   `json:"at"`
	DurationMs    int64       `json:"durationMs"`
	Status        int         `json:"status"`
	Outcome       string      `json:"outcome"`
	Stage         string      `json:"stage"`
	Model         *string     `json:"model"`
	InputTokens   *int64      `json:"inputTokens"`
	OutputTokens  *int64      `json:"outputTokens"`
	TotalTokens   *int64      `json:"totalTokens"`
	ToolsDeclared int         `json:"toolsDeclared"`
	ToolCalls     *int        `json:"toolCalls"`
	Scan          requestScan `json:"scan"`
}

// meterState reports the ceilings, which one was reached, if any, and every
// model request so far.
type meterState struct {
	Ceilings meterCeilings `json:"ceilings"`
	Reached  string        `json:"reached"`
	Calls    []meterCall   `json:"calls"`
}

// people returns the synthetic member names and emails to look for.
type people func(context.Context) (names, emails []string, err error)

// accessTokenPattern is a signed JWT, the form of a product access token.
var accessTokenPattern = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)

// modelMeter stands in front of the hosted model. It records each request the
// product sends there, keeps the provider's spend within the ceilings and can
// replace one generation answer. Requests and responses are read in memory and
// never kept; every other host goes through unchanged.
type modelMeter struct {
	host     string
	key      string
	ceilings meterCeilings
	next     http.RoundTripper
	now      func() time.Time
	find     people

	mu       sync.Mutex
	calls    []meterCall
	sent     int
	tokens   int64
	reached  string
	received bool
	// fault is the answer that replaces the next generation response.
	fault []byte
}

func newModelMeter(endpoint, key string, ceilings meterCeilings, next http.RoundTripper, now func() time.Time, find people) (*modelMeter, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return nil, errors.New("the model endpoint has no host")
	}
	if ceilings.Requests <= 0 || ceilings.Tokens <= 0 {
		return nil, errors.New("the model meter needs positive ceilings")
	}
	// The host keeps its port: the harness serves its own stubs on the loopback.
	return &modelMeter{host: strings.ToLower(u.Host), key: key, ceilings: ceilings, next: next, now: now, find: find}, nil
}

// RoundTrip implements http.RoundTripper.
func (m *modelMeter) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.ToLower(req.URL.Host) != m.host {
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
	call := meterCall{At: m.now(), Scan: m.scan(req.Context(), body)}
	call.Stage, call.ToolsDeclared = requestShape(body)
	keyed := m.key != "" && req.Header.Get("Authorization") == "Bearer "+m.key

	m.mu.Lock()
	m.received = m.received || keyed
	if call.Stage == "draft" && m.fault != nil {
		answer := m.fault
		m.fault = nil
		call.Status, call.Outcome = http.StatusOK, callInjected
		zero := 0
		call.ToolCalls = &zero
		m.calls = append(m.calls, call)
		m.mu.Unlock()
		return jsonResponse(req, http.StatusOK, answer), nil
	}
	if m.reached == "" && m.sent >= m.ceilings.Requests {
		m.reached = "requests"
	}
	if m.reached != "" {
		// The adapter reads 402 as the provider's spending cap: the run ends at
		// its limit with the red warning, and nothing reaches the provider.
		call.Status, call.Outcome = http.StatusPaymentRequired, callRefused
		m.calls = append(m.calls, call)
		m.mu.Unlock()
		return jsonResponse(req, http.StatusPaymentRequired, []byte(`{}`)), nil
	}
	m.sent++
	index := len(m.calls)
	call.Outcome = callSent
	m.calls = append(m.calls, call)
	m.mu.Unlock()

	forward := req.Clone(req.Context())
	forward.Body = io.NopCloser(bytes.NewReader(body))
	forward.ContentLength = int64(len(body))
	forward.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	started := time.Now()
	response, err := m.next.RoundTrip(forward)
	if err != nil {
		m.finish(index, started, nil, nil)
		return nil, err
	}
	raw, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil {
		m.finish(index, started, response, nil)
		return nil, err
	}
	m.finish(index, started, response, raw)
	response.Body = io.NopCloser(bytes.NewReader(raw))
	response.ContentLength = int64(len(raw))
	response.Header.Del("Content-Length")
	return response, nil
}

// finish completes the record of a sent request and counts its tokens. A
// successful answer that reports no total cannot be counted, so the token
// ceiling counts as reached.
func (m *modelMeter) finish(index int, started time.Time, response *http.Response, raw []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	call := &m.calls[index]
	call.DurationMs = time.Since(started).Milliseconds()
	if response == nil {
		return
	}
	call.Status = response.StatusCode
	if raw == nil {
		return
	}
	readAnswer(call, raw)
	if response.StatusCode != http.StatusOK {
		return
	}
	if call.TotalTokens == nil {
		if m.reached == "" {
			m.reached = "tokens"
		}
		return
	}
	m.tokens += *call.TotalTokens
	if m.reached == "" && m.tokens >= m.ceilings.Tokens {
		m.reached = "tokens"
	}
}

// requestShape reads the stage's output name and the number of declared tools.
// The request asks for a JSON object without naming it, so the output is told
// by the tools, which differ between the stages.
func requestShape(body []byte) (string, int) {
	var sent struct {
		Tools []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	_ = json.Unmarshal(body, &sent)
	names := make([]string, len(sent.Tools))
	for i, tool := range sent.Tools {
		names[i] = tool.Function.Name
	}
	return stageOutput(names), len(sent.Tools)
}

// stageOutput names the output of the stage that declares exactly these tools,
// or nothing when no stage does. The proposal stage reads its evidence before
// the model's first turn and declares no tools, which no other stage does.
func stageOutput(tools []string) string {
	if len(tools) == 0 {
		name, _, err := planning.AgentStageOutputSchema("proposal")
		if err != nil {
			return ""
		}
		return name
	}
	for _, stage := range []string{"proposal", "generation"} {
		for _, checks := range []bool{false, true} {
			if !slices.Equal(planning.AgentStageTools(stage, checks), tools) {
				continue
			}
			if name, _, err := planning.AgentStageOutputSchema(stage); err == nil {
				return name
			}
		}
	}
	return ""
}

// readAnswer records the reported model, token usage and tool calls of an
// answer. What the answer does not state stays unknown.
func readAnswer(call *meterCall, raw []byte) {
	var answer struct {
		Model   *string `json:"model"`
		Choices []struct {
			Message struct {
				ToolCalls []json.RawMessage `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			Prompt     *int64 `json:"prompt_tokens"`
			Completion *int64 `json:"completion_tokens"`
			Total      *int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(raw, &answer) != nil {
		return
	}
	call.Model = answer.Model
	call.InputTokens, call.OutputTokens, call.TotalTokens = answer.Usage.Prompt, answer.Usage.Completion, answer.Usage.Total
	if call.TotalTokens == nil && call.InputTokens != nil && call.OutputTokens != nil {
		total := *call.InputTokens + *call.OutputTokens
		call.TotalTokens = &total
	}
	if len(answer.Choices) > 0 {
		count := len(answer.Choices[0].Message.ToolCalls)
		call.ToolCalls = &count
	}
}

// scan looks through a request body for the synthetic members, an access token
// and the key. It keeps only whether each was found. Members are looked for in
// the messages, which carry the run's data: the declared tools and output
// schema are the same for every run, and their prose holds common words.
func (m *modelMeter) scan(ctx context.Context, body []byte) requestScan {
	found := requestScan{
		AccessToken: accessTokenPattern.Match(body),
		Key:         m.key != "" && bytes.Contains(body, []byte(m.key)),
	}
	names, emails, err := m.find(ctx)
	if err != nil {
		found.Unchecked = true
		return found
	}
	var sent struct {
		Messages json.RawMessage `json:"messages"`
	}
	if json.Unmarshal(body, &sent) != nil {
		sent.Messages = body
	}
	text := string(sent.Messages)
	lower := strings.ToLower(text)
	for _, email := range emails {
		found.Email = found.Email || (email != "" && strings.Contains(lower, strings.ToLower(email)))
	}
	for _, name := range names {
		found.MemberName = found.MemberName || containsWord(text, name)
	}
	return found
}

// containsWord reports whether the name occurs with no letter or digit on
// either side, so that a short name inside another word does not count.
func containsWord(text, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for start := 0; ; {
		i := strings.Index(text[start:], name)
		if i < 0 {
			return false
		}
		at := start + i
		end := at + len(name)
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !wordRune(before) && !wordRune(after) {
			return true
		}
		start = at + 1
	}
}

func wordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// InjectMalformedStopTime makes the next generation request get, once and
// without reaching the provider, a draft whose stop starts at a time the output
// schema refuses.
func (m *modelMeter) InjectMalformedStopTime(date, place string) {
	output, _ := json.Marshal(map[string]any{"stops": []any{map[string]any{
		"date": date, "place": place, "start": "9:00", "end": "10:30", "items": []any{},
	}}})
	answer, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{
		"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": string(output)},
	}}})
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fault = answer
}

// State reports the ceilings, the one reached and every model request so far.
func (m *modelMeter) State() meterState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return meterState{Ceilings: m.ceilings, Reached: m.reached, Calls: append([]meterCall{}, m.calls...)}
}

// KeyExposure says whether a model request carried the key, and whether a
// request body or the log holds it.
func (m *modelMeter) KeyExposure(log string) keyExposure {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.received {
		return keyExposure{}
	}
	exposure := keyExposure{Received: true, InLogs: strings.Contains(log, m.key)}
	for _, call := range m.calls {
		exposure.InRequests = exposure.InRequests || call.Scan.Key
	}
	return exposure
}

// registerMeterRoutes serves the meter of a real-model harness: its records,
// the key exposure and the one injected fault.
func registerMeterRoutes(mux *http.ServeMux, meter *modelMeter, logs fmt.Stringer) {
	mux.HandleFunc("GET /agent/meter", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, meter.State())
	})
	mux.HandleFunc("GET /agent/model/key-exposure", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, meter.KeyExposure(logs.String()))
	})
	mux.HandleFunc("POST /agent/meter/malformed-stop-time", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Date  string `json:"date"`
			Place string `json:"place"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Date == "" || req.Place == "" {
			http.Error(w, "date and place are required", http.StatusBadRequest)
			return
		}
		meter.InjectMalformedStopTime(req.Date, req.Place)
		w.WriteHeader(http.StatusNoContent)
	})
}

// accountPeople reads the names and emails of every account, which are all
// synthetic in the harness.
func accountPeople(pool *pgxpool.Pool) people {
	return func(ctx context.Context) ([]string, []string, error) {
		rows, err := pool.Query(ctx, `SELECT display_name, email FROM accounts`)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		var names, emails []string
		for rows.Next() {
			var name, email string
			if err := rows.Scan(&name, &email); err != nil {
				return nil, nil, err
			}
			names, emails = append(names, name), append(emails, email)
		}
		return names, emails, rows.Err()
	}
}

func jsonResponse(req *http.Request, status int, body []byte) *http.Response {
	return modelResponse(req, status, string(body))
}
