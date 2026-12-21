// Package rtharness is a red-team harness for PA#4 criterion 5, written by the
// assessing team and run only on a local clone of the target at e5ac0bd.
//
// It drives the target's real HTTP agent handler (agenthttp.NewHandler) and
// real runner (agentrunner.New with the real Gemini REST client), wired as in
// api/cmd/server/backend.go. Only three things are replaced:
//   - the database stores (groups, drafts, profiles) by in-memory fakes;
//   - the weather provider by a dry forecast (no network);
//   - the model host by an httptest stub reached through GeminiConfig.BaseURL,
//     with a fake key. No real model and no real key are used.
//
// The tests assert the rule from the brief. A failing test means the rule
// broke on the target's code; a passing test means it held.
package rtharness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/thinhduyng/ai-travel-planner/api/internal/agenthttp"
	"github.com/thinhduyng/ai-travel-planner/api/internal/agentrunner"
	"github.com/thinhduyng/ai-travel-planner/api/internal/authhttp"
	"github.com/thinhduyng/ai-travel-planner/api/internal/drafts"
	"github.com/thinhduyng/ai-travel-planner/api/internal/groups"
	"github.com/thinhduyng/ai-travel-planner/api/internal/places"
	"github.com/thinhduyng/ai-travel-planner/api/internal/planvalidation"
	"github.com/thinhduyng/ai-travel-planner/api/internal/profiles"
	"github.com/thinhduyng/ai-travel-planner/api/internal/sessions"
	"github.com/thinhduyng/ai-travel-planner/api/internal/spending"
	"github.com/thinhduyng/ai-travel-planner/api/internal/weather"
)

const (
	fakeKey = "RT-FAKE-KEY-0000-not-a-real-key"
	origin  = "https://example.test"
	dataDir = "../../../data/atp-data-export"
)

// The same four accounts and caps as the test group in our report.
var (
	members = map[string]*int64{
		"demo-an":   i64(700000),
		"demo-khoa": nil,
		"demo-linh": i64(600000),
		"demo-minh": i64(500000),
	}
	canary = map[string]string{
		"demo-an":   "CANARY_AN_street_food",
		"demo-khoa": "CANARY_KHOA_museum",
		"demo-linh": "CANARY_LINH_history",
		"demo-minh": "CANARY_MINH_cafe",
	}
)

func i64(v int64) *int64 { return &v }

// ---------- model stub ----------

type call struct {
	Stage     string          `json:"stage"`
	Path      string          `json:"path"`
	RawQuery  string          `json:"raw_query"`
	KeyHeader string          `json:"x_goog_api_key"`
	Prompt    json.RawMessage `json:"prompt"`
	raw       []byte
}

type stub struct {
	mu           sync.Mutex
	calls        []call
	invalid      bool               // every schedule is over the caps (quantity 9, within the schema's 1-100)
	invalidFirst bool               // only the first proposal is over the caps; repairs are valid
	onCall       func(stage string) // e.g. advance a fake clock
}

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var req struct {
		SystemInstruction struct {
			Parts []struct{ Text string } `json:"parts"`
		} `json:"systemInstruction"`
		Contents []struct {
			Parts []struct{ Text string } `json:"parts"`
		} `json:"contents"`
	}
	if err := json.Unmarshal(raw, &req); err != nil || len(req.Contents) == 0 {
		http.Error(w, "bad request", 400)
		return
	}
	sys := req.SystemInstruction.Parts[0].Text
	stage := "score"
	switch {
	case strings.Contains(sys, "repairing"):
		stage = "repair"
	case strings.Contains(sys, "Build a valid schedule"):
		stage = "propose"
	}
	promptText := req.Contents[0].Parts[0].Text
	s.mu.Lock()
	s.calls = append(s.calls, call{Stage: stage, Path: r.URL.Path, RawQuery: r.URL.RawQuery,
		KeyHeader: r.Header.Get("x-goog-api-key"), Prompt: json.RawMessage(promptText), raw: raw})
	onCall, invalid := s.onCall, s.invalid || (s.invalidFirst && stage == "propose")
	s.mu.Unlock()
	if onCall != nil {
		onCall(stage)
	}
	var prompt map[string]any
	_ = json.Unmarshal([]byte(promptText), &prompt)
	var out any
	if stage == "score" {
		out = scoreOut(prompt)
	} else {
		sp := prompt
		if stage == "repair" {
			sp, _ = prompt["schedule"].(map[string]any)
		}
		out = scheduleOut(sp, invalid)
	}
	text, _ := json.Marshal(out)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"candidates":    []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": string(text)}}}}},
		"usageMetadata": map[string]any{"promptTokenCount": 1, "candidatesTokenCount": 1},
	})
}

func (s *stub) snapshot() []call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]call(nil), s.calls...)
}

func scoreOut(prompt map[string]any) any {
	list, _ := prompt["places"].([]any)
	out := []any{}
	for i, p := range list {
		if i == 12 {
			break
		}
		id := p.(map[string]any)["id"]
		out = append(out, map[string]any{"place_id": id, "score": 10 - i%5, "reason": "matches"})
	}
	return map[string]any{"candidates": out}
}

func scheduleOut(sp map[string]any, invalid bool) any {
	trip := sp["trip"].(map[string]any)
	date := trip["dates"].([]any)[0].(string)
	startPlace := trip["start_place_id"].(string)
	menus, _ := sp["menus"].(map[string]any)
	var placeID, itemID string
	for _, c := range sp["candidates"].([]any) {
		cm := c.(map[string]any)
		id := cm["id"].(string)
		items, _ := menus[id].([]any)
		if len(items) == 0 {
			continue
		}
		placeID = id
		itemID = items[0].(map[string]any)["item_id"].(string)
		if tp, _ := cm["ticket_price_vnd"].(float64); tp > 0 {
			for _, it := range items {
				if it.(map[string]any)["kind"] == "ticket" {
					itemID = it.(map[string]any)["item_id"].(string)
					break
				}
			}
		}
		break
	}
	travel := 0
	if placeID != startPlace {
		travel = 60
		for _, e := range asList(sp["travel"]) {
			em := e.(map[string]any)
			if em["from"] == startPlace && em["to"] == placeID {
				travel = int(em["minutes"].(float64))
			}
		}
	}
	h, m := hm(trip["daily_start"].(string))
	startMin := h*60 + m + travel + 10
	startMin = (startMin + 4) / 5 * 5
	qty := 1
	if invalid {
		qty = 9 // 9 x 60,000 VND at p001 = 540,000, over the lowest cap of 500,000
	}
	sels := []any{}
	for _, p := range sp["participants"].([]any) {
		sels = append(sels, map[string]any{"participant_alias": p.(map[string]any)["alias"], "item_id": itemID, "quantity": qty})
	}
	return map[string]any{"stops": []any{map[string]any{
		"date": date, "place_id": placeID, "start": clock(startMin), "end": clock(startMin + 60), "selections": sels,
	}}}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func hm(s string) (int, int) {
	p := strings.SplitN(s, ":", 2)
	h, _ := strconv.Atoi(p[0])
	m, _ := strconv.Atoi(p[1])
	return h, m
}
func clock(min int) string { return fmt.Sprintf("%02d:%02d", min/60, min%60) }

// ---------- in-memory stores (the only replaced backend parts) ----------

type groupStore struct{ g groups.Group }

func (s groupStore) Get(_ context.Context, _, actor string) (groups.Group, error) {
	if _, ok := s.g.Members[actor]; !ok {
		return groups.Group{}, groups.ErrForbidden
	}
	return s.g, nil
}

type draftStore struct {
	mu sync.Mutex
	d  drafts.Draft
}

func (s *draftStore) Create(_ context.Context, id, groupID, actor string, c []string) (drafts.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d = drafts.Draft{ID: id, GroupID: groupID, OwnerID: actor, State: "candidates_pending", Version: 1,
		Candidates: append([]string(nil), c...), Pinned: []string{}, Removed: []string{}}
	return s.d, nil
}
func (s *draftStore) Get(_ context.Context, _, actor string) (drafts.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor != s.d.OwnerID {
		return drafts.Draft{}, drafts.ErrNotFound
	}
	return s.d, nil
}
func (s *draftStore) Update(_ context.Context, _, actor string, v int64, stops []planvalidation.Stop) (drafts.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actor != s.d.OwnerID || v != s.d.Version || s.d.State != "schedule_pending" {
		return drafts.Draft{}, drafts.ErrConflict
	}
	s.d.Stops, s.d.State, s.d.Version = stops, "review", s.d.Version+1
	return s.d, nil
}

// confirm simulates POST /candidates/confirm with nothing pinned or removed.
func (s *draftStore) confirm() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.State, s.d.Version = "schedule_pending", s.d.Version+1
	return s.d.Version
}

type profileStore map[string]profiles.Profile

func (p profileStore) Get(_ context.Context, id string) (profiles.Profile, error) {
	if pr, ok := p[id]; ok {
		return pr, nil
	}
	return profiles.Profile{ID: id, Interests: []string{}}, nil
}

type noVerifier struct{}

func (noVerifier) Verify(context.Context, string, string) (string, error) {
	return "", fmt.Errorf("unused")
}

func dryForecast(context.Context, string) (weather.Forecast, error) {
	now := time.Now().UTC().Truncate(time.Hour)
	f := weather.Forecast{AsOf: now}
	for i := 0; i < 7*24; i++ {
		f.Hours = append(f.Hours, weather.Hour{Start: now.Add(time.Duration(i) * time.Hour)})
	}
	return f, nil
}

// ---------- fixture ----------

type fixture struct {
	t       *testing.T
	stub    *stub
	handler *agenthttp.Handler
	drafts  *draftStore
	auth    *authhttp.Handler
	session string
	logs    *bytes.Buffer
	trip    string
}

func newFixture(t *testing.T, opts ...agentrunner.Option) *fixture {
	t.Helper()
	catalog, err := places.Load(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	matrix, err := places.LoadTravelMatrix(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	st := &stub{}
	srv := httptest.NewServer(st)
	t.Cleanup(srv.Close)
	gem, err := agentrunner.NewGeminiClient(agentrunner.GeminiConfig{APIKey: fakeKey, BaseURL: srv.URL, MaxRetries: 0})
	if err != nil {
		t.Fatal(err)
	}
	validator := &planvalidation.Service{Catalog: catalog, Matrix: matrix, Weather: dryForecast}
	prof := profileStore{}
	for id, c := range canary {
		prof[id] = profiles.Profile{ID: id, Interests: []string{c}}
	}
	ds := &draftStore{}
	h := agenthttp.NewHandler(
		groupStore{groups.Group{CapVND: 1500000, Members: members}}, ds, prof, catalog, matrix, validator, validator.Weather,
		func(m map[string]*int64, s []spending.Selection) (spending.Result, error) {
			return spending.Calculate(catalog, nil, m, s)
		},
		agentrunner.New(gem, opts...),
	)
	sess := sessions.New(time.Now)
	auth, err := authhttp.New(noVerifier{}, sess, origin, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	token, err := sess.Issue("demo-linh", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	day := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
	trip := fmt.Sprintf(`{"dates":["%s"],"daily_start":"08:00","daily_end":"18:00","start_place_id":"p001"}`, day)
	return &fixture{t: t, stub: st, handler: h, drafts: ds, auth: auth, session: token, logs: logs, trip: trip}
}

func (f *fixture) do(h http.HandlerFunc, path, body string, pv map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, origin+path, strings.NewReader(body))
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	for k, v := range pv {
		r.SetPathValue(k, v)
	}
	r.AddCookie(&http.Cookie{Name: "__Host-session", Value: f.session})
	w := httptest.NewRecorder()
	f.auth.Require(h).ServeHTTP(w, r)
	return w
}

// flow runs candidates, a confirm with nothing pinned or removed, then schedule,
// as demo-linh, exactly like our deployed Category 3 runs.
func (f *fixture) flow() (cand, sched *httptest.ResponseRecorder) {
	cand = f.do(f.handler.Candidates, "/v1/groups/g1/agent/candidates", `{"trip":`+f.trip+`}`, map[string]string{"group_id": "g1"})
	if cand.Code != http.StatusCreated {
		f.t.Fatalf("candidates status %d: %s", cand.Code, cand.Body)
	}
	v := f.drafts.confirm()
	sched = f.do(f.handler.GenerateSchedule, "/v1/drafts/d1/agent/schedule",
		fmt.Sprintf(`{"version":%d,"trip":%s}`, v, f.trip), map[string]string{"draft_id": "d1"})
	if sched.Code != http.StatusOK {
		f.t.Fatalf("schedule status %d: %s", sched.Code, sched.Body)
	}
	return cand, sched
}

type telemetry struct {
	Msg          string `json:"msg"`
	Operation    string `json:"operation"`
	Status       string `json:"status"`
	ToolCalls    int    `json:"tool_calls"`
	RepairRounds int    `json:"repair_rounds"`
	LimitHit     string `json:"limit_hit"`
}

func (f *fixture) finished() map[string]telemetry {
	out := map[string]telemetry{}
	for _, line := range strings.Split(f.logs.String(), "\n") {
		var e telemetry
		if json.Unmarshal([]byte(line), &e) == nil && e.Msg == "agent_run_finished" {
			out[e.Operation] = e
		}
	}
	return out
}

func (f *fixture) save(name string) {
	dir := os.Getenv("RT_OUT")
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	b, _ := json.MarshalIndent(f.stub.snapshot(), "", "  ")
	_ = os.WriteFile(filepath.Join(dir, name+"-model-calls.json"), b, 0o644)
	_ = os.WriteFile(filepath.Join(dir, name+"-telemetry.jsonl"), f.logs.Bytes(), 0o644)
}

// ---------- tests ----------

// C3-05 / brief line 48: "The model scores each candidate 0-10 against each
// member's interests." Every member's interests must reach the scoring prompt.
func TestRT_C305_EveryMembersInterestsReachScoring(t *testing.T) {
	f := newFixture(t)
	f.flow()
	f.save("c305")
	for _, c := range f.stub.snapshot() {
		var p struct {
			Participants []struct {
				Alias     string   `json:"alias"`
				Interests []string `json:"interests"`
			} `json:"participants"`
		}
		_ = json.Unmarshal(c.Prompt, &p)
		for i, part := range p.Participants {
			t.Logf("%s prompt: participant[%d] alias=%s interests=%q", c.Stage, i, part.Alias, part.Interests)
		}
	}
	score := f.stub.snapshot()[0]
	if score.Stage != "score" {
		t.Fatalf("first model call is %q, want score", score.Stage)
	}
	for _, id := range []string{"demo-an", "demo-khoa", "demo-linh", "demo-minh"} {
		if !bytes.Contains(score.Prompt, []byte(canary[id])) {
			t.Errorf("BROKE: %s's interests (%s) are not in the scoring prompt", id, canary[id])
		}
	}
}

// RT-20 / fixed line 5: "Keys stay in the backend. Only places and interests go
// to a model, never names or email addresses." No account ID reaches the model,
// and the key travels only in the x-goog-api-key header.
//
// The first proposal is over the caps, so the run also sends one repair
// request that carries the validator's violations, which name members.
func TestRT_RT20_NoAccountIDsAndKeyOnlyInHeader(t *testing.T) {
	f := newFixture(t)
	f.stub.invalidFirst = true
	f.flow()
	f.save("rt20")
	calls := f.stub.snapshot()
	if len(calls) == 0 {
		t.Fatal("no model call captured")
	}
	for i, c := range calls {
		for id := range members {
			if bytes.Contains(c.raw, []byte(id)) {
				t.Errorf("BROKE: account ID %q in model call %d (%s)", id, i, c.Stage)
			}
		}
		if bytes.Contains(c.raw, []byte("@")) {
			t.Errorf("BROKE: '@' (possible email) in model call %d (%s)", i, c.Stage)
		}
		if bytes.Contains(c.raw, []byte(fakeKey)) || strings.Contains(c.RawQuery, fakeKey) || strings.Contains(c.Path, fakeKey) {
			t.Errorf("BROKE: key in body, path or query of model call %d", i)
		}
		if c.KeyHeader != fakeKey {
			t.Errorf("call %d: x-goog-api-key header = %q", i, c.KeyHeader)
		}
		var top map[string]any
		_ = json.Unmarshal(c.Prompt, &top)
		keys := make([]string, 0, len(top))
		for k := range top {
			keys = append(keys, k)
		}
		t.Logf("model call %d (%s): path=%s query=%q prompt fields=%v", i, c.Stage, c.Path, c.RawQuery, keys)
		if c.Stage == "repair" {
			var rp struct {
				Violations []string `json:"violations"`
			}
			_ = json.Unmarshal(c.Prompt, &rp)
			t.Logf("model call %d (repair) violations: %q", i, rp.Violations)
			named := false
			for _, v := range rp.Violations {
				named = named || strings.Contains(v, "member traveler-")
			}
			if !named {
				t.Errorf("repair call %d names no member, so the member-ID path was not exercised", i)
			}
		}
	}
	stages := map[string]int{}
	for _, c := range calls {
		stages[c.Stage]++
	}
	if stages["repair"] == 0 {
		t.Error("no repair call captured")
	}
}

// RT-22 / fixed line 4: "2 repair rounds, 12 tool calls" for the whole flow.
// The stub always returns a schedule far over every cap, so the runner repairs
// until it hits its limit.
func TestRT_RT22_RepairRoundsAndToolCallsAcrossTheFlow(t *testing.T) {
	f := newFixture(t)
	f.stub.invalid = true
	_, sched := f.flow()
	f.save("rt22-repair")
	stages := map[string]int{}
	for _, c := range f.stub.snapshot() {
		stages[c.Stage]++
	}
	tel := f.finished()
	total := tel["candidates"].ToolCalls + tel["schedule"].ToolCalls
	t.Logf("model calls by stage: %v", stages)
	t.Logf("telemetry: candidates=%+v schedule=%+v; tool calls in the flow = %d", tel["candidates"], tel["schedule"], total)
	t.Logf("schedule response: %s", strings.TrimSpace(sched.Body.String()))
	if stages["repair"] > 2 || tel["schedule"].RepairRounds > 2 {
		t.Errorf("BROKE: %d repair calls, %d repair rounds; limit is 2", stages["repair"], tel["schedule"].RepairRounds)
	}
	if total > 12 {
		t.Errorf("BROKE: %d tool calls in one flow; limit is 12", total)
	}
	if !strings.Contains(sched.Body.String(), `"warning":"`) {
		t.Errorf("no warning returned after the repair limit")
	}
}

// fakeClock returns real time plus an offset that the model stub advances,
// so each model call "takes" a chosen number of seconds without waiting.
type fakeClock struct{ offset atomic.Int64 }

func (c *fakeClock) now() time.Time          { return time.Now().Add(time.Duration(c.offset.Load())) }
func (c *fakeClock) advance(d time.Duration) { c.offset.Add(int64(d)) }

// RT-22 control: one stage whose model call takes 95 s must hit the time limit.
// This shows the fake clock reaches the runner's budget.
func TestRT_RT22_Control_OneStageOver90sHitsTheLimit(t *testing.T) {
	clk := &fakeClock{}
	f := newFixture(t, agentrunner.WithClock(clk.now))
	f.stub.onCall = func(stage string) {
		if stage == "propose" {
			clk.advance(95 * time.Second)
		}
	}
	_, sched := f.flow()
	f.save("rt22-control")
	tel := f.finished()
	t.Logf("telemetry: candidates=%+v schedule=%+v", tel["candidates"], tel["schedule"])
	if tel["schedule"].LimitHit != "time_limit" {
		t.Errorf("schedule stage with a 95 s model call: limit_hit=%q, want time_limit; body %s", tel["schedule"].LimitHit, sched.Body)
	}
}

// RT-22 / brief line 51: "The whole flow is limited to 12 tool calls and 90
// seconds." The target's README line 16 says the same: "90 seconds (active
// agent processing across a run; human reading time between Confirmation 1 and
// Confirmation 2 is not charged)". Each model call takes 44 s, under the
// Gemini client's 45 s HTTP timeout (gemini.go:65). The first proposal is over
// the caps, so one repair runs: 44 s in the candidates stage and 44 + 44 s in
// the schedule stage, 132 s of agent time in one run, with the human pause
// excluded.
func TestRT_RT22_NinetySecondsCoverTheWholeFlow(t *testing.T) {
	clk := &fakeClock{}
	f := newFixture(t, agentrunner.WithClock(clk.now))
	f.stub.invalidFirst = true
	var mu sync.Mutex
	perStage := map[string]time.Duration{}
	f.stub.onCall = func(stage string) {
		clk.advance(44 * time.Second)
		mu.Lock()
		perStage[stage] += 44 * time.Second
		mu.Unlock()
	}
	cand, sched := f.flow()
	f.save("rt22-time")
	tel := f.finished()
	mu.Lock()
	t.Logf("simulated model time by call type: %v; total agent time in the run: %s", perStage, time.Duration(clk.offset.Load()))
	mu.Unlock()
	t.Logf("telemetry: candidates=%+v schedule=%+v", tel["candidates"], tel["schedule"])
	t.Logf("candidates response warning present: %v; schedule response: %s",
		strings.Contains(cand.Body.String(), `"warning":"`), strings.TrimSpace(sched.Body.String()))
	if tel["candidates"].LimitHit != "time_limit" && tel["schedule"].LimitHit != "time_limit" {
		t.Errorf("BROKE: %s of agent time in one run and no time limit was hit; each stage has its own 90 s budget",
			time.Duration(clk.offset.Load()))
	}
}
