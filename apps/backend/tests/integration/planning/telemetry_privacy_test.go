//go:build integration

package planningintegration

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/telemetry"
	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/dataimport"
	"go.opentelemetry.io/otel"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonv1 "go.opentelemetry.io/proto/otlp/common/v1"
	metricsv1 "go.opentelemetry.io/proto/otlp/metrics/v1"
	"google.golang.org/protobuf/proto"
)

// Canary values. Each is distinctive, so a match can only be a leak.
const (
	canaryName         = "Linh Tran"
	canaryEmail        = "linh@example.com"
	canaryInviteeName  = "Canary Business Owner"
	canaryInviteeEmail = "owner-canary@example.com"
	canaryOTLPHeader   = "glc_canary-otlp-header-4b2e"
	canaryClientSecret = "canary-google-client-secret-91d3"
	canaryRefreshToken = "canary-gmail-refresh-token-6f0a"
	canaryAccessToken  = "canary-gmail-access-token-2c7b"
	canaryPromptText   = "canary-prompt-text-lakeside-8e5d"
	// canaryResponseText is model output: an unusable answer that the run
	// rejects and repairs.
	canaryResponseText = "canary-response-text-unusable-5c1e"
	// canaryRationale is accepted model output, kept in the proposal.
	canaryRationale = "Quokkazephyrlumen"
)

// otlpExport is one request the fake OTLP receiver accepted.
type otlpExport struct {
	path, authorization string
	body                []byte
}

func startOTLPCapture(t *testing.T) (*httptest.Server, func() []otlpExport) {
	t.Helper()
	var (
		mu      sync.Mutex
		exports []otlpExport
	)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reader io.Reader = r.Body
		if r.Header.Get("Content-Encoding") == "gzip" {
			unzipped, err := gzip.NewReader(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			reader = unzipped
		}
		body, _ := io.ReadAll(reader)
		mu.Lock()
		exports = append(exports, otlpExport{r.URL.Path, r.Header.Get("Authorization"), body})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	t.Cleanup(server.Close)
	return server, func() []otlpExport {
		mu.Lock()
		defer mu.Unlock()
		return append([]otlpExport(nil), exports...)
	}
}

// fakeGoogle answers the Gmail token and send endpoints on the default
// transport, keeps the forecast off the network and passes the rest on.
type fakeGoogle struct {
	next http.RoundTripper

	mu                sync.Mutex
	tokenForms, sends []string
}

func (g *fakeGoogle) RoundTrip(request *http.Request) (*http.Response, error) {
	reply := func(body string) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(body)), Request: request}, nil
	}
	switch host := request.URL.Host; {
	case strings.HasSuffix(host, "open-meteo.com"):
		return nil, errors.New("no forecast in this test")
	case host == "oauth2.googleapis.com":
		form, _ := io.ReadAll(request.Body)
		g.mu.Lock()
		g.tokenForms = append(g.tokenForms, string(form))
		g.mu.Unlock()
		return reply(`{"access_token":"` + canaryAccessToken + `","expires_in":3600,"token_type":"Bearer"}`)
	case host == "gmail.googleapis.com":
		g.mu.Lock()
		g.sends = append(g.sends, request.Header.Get("Authorization"))
		g.mu.Unlock()
		return reply(`{"id":"message-1"}`)
	}
	return g.next.RoundTrip(request)
}

// installExportedTelemetry installs telemetry that exports to the receiver,
// as run does, and puts the process globals back afterwards.
func installExportedTelemetry(t *testing.T, receiver *httptest.Server, stdout io.Writer) *telemetry.Telemetry {
	t.Helper()
	logger, errorHandler := slog.Default(), otel.GetErrorHandler()
	tracers, meters, loggers := otel.GetTracerProvider(), otel.GetMeterProvider(), otel.GetLoggerProvider()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		otel.SetErrorHandler(errorHandler)
		otel.SetTracerProvider(tracers)
		otel.SetMeterProvider(meters)
		otel.SetLoggerProvider(loggers)
	})
	tel, err := telemetry.New(telemetry.Options{
		Endpoint: receiver.URL + "/otlp", Headers: map[string]string{"Authorization": "Basic " + canaryOTLPHeader},
		Version: "canary-revision", Stdout: stdout, HTTPClient: receiver.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	tel.Install()
	return tel
}

// exchange sends one request to the handler as the account.
func exchange(t *testing.T, handler http.Handler, s *startServer, method, path, account, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if account != "" {
		raw, err := s.tokens.Issue(account, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+raw)
	}
	request.Header.Set("Accept-Language", "vi")
	for _, header := range headers {
		name, value, _ := strings.Cut(header, ": ")
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// metricLabelAllowlist is every exported metric with its label keys and the
// bounded values of each key.
var metricLabelAllowlist = map[string]map[string][]string{
	"tripmind.planning.runs.finished":            {"state": {"completed", "limited", "failed", "cancelled", "other"}},
	"tripmind.planning.run.limit_exits":          {"limit": {"toolLimit", "repairLimit", "processingLimit", "providerLimit", "candidateShortfall", "other"}},
	"tripmind.planning.run.active_processing":    {},
	"tripmind.planning.run.queue_delay":          {},
	"tripmind.planning.tool.attempts":            {"operation": {"tools", "validation", "cost_check", "other"}, "arguments_valid": {"true", "false", "unknown"}},
	"tripmind.planning.repair.rounds":            {},
	"tripmind.planning.violations.blocked":       {},
	"tripmind.planning.model.errors":             {"failure_kind": {"throttled", "quota_exhausted", "spend_cap_reached", "unavailable", "timeout", "other"}},
	"tripmind.planning.dispatch.timeouts":        {"operation": {"model", "tools", "repair", "cost_check", "validation", "other"}},
	"tripmind.planning.model.tokens":             {"kind": {"input", "output", "cache_read", "cache_write"}},
	"tripmind.planning.model.spend":              {},
	"tripmind.planning.model.unknown_cost_calls": {},
	"tripmind.planning.model.spend_cap":          {"period": {"day", "month", "other"}},
	"tripmind.planning.quota.events":             {"event_type": {"limit_changed", "quota_rejected", "other"}, "scope": {"individual", "group", "other"}},
	"tripmind.planning.streams.open":             {},
	"tripmind.planning.streams.refused":          {"reason": {"capacity", "shutdown", "other"}},
	"tripmind.planning.streams.reconnects":       {},
	"tripmind.planning.status.fallback_reads":    {"result": {"ok", "not_found", "denied", "error", "other"}},
}

// pointAttributes are the attributes of every data point of the metric.
func pointAttributes(m *metricsv1.Metric) [][]*commonv1.KeyValue {
	var out [][]*commonv1.KeyValue
	switch data := m.Data.(type) {
	case *metricsv1.Metric_Sum:
		for _, p := range data.Sum.DataPoints {
			out = append(out, p.Attributes)
		}
	case *metricsv1.Metric_Gauge:
		for _, p := range data.Gauge.DataPoints {
			out = append(out, p.Attributes)
		}
	case *metricsv1.Metric_Histogram:
		for _, p := range data.Histogram.DataPoints {
			out = append(out, p.Attributes)
		}
	case *metricsv1.Metric_ExponentialHistogram:
		for _, p := range data.ExponentialHistogram.DataPoints {
			out = append(out, p.Attributes)
		}
	case *metricsv1.Metric_Summary:
		for _, p := range data.Summary.DataPoints {
			out = append(out, p.Attributes)
		}
	}
	return out
}

// FEAT-013-T02.7-AC-1, AC-2 and AC-3
func TestTelemetryKeepsCanariesOutAndMetricLabelsBounded(t *testing.T) {
	google := &fakeGoogle{next: http.DefaultTransport}
	http.DefaultTransport = google
	t.Cleanup(func() { http.DefaultTransport = google.next })

	s := newConfiguredServer(t, serverConfig{published: true, now: time.Now, agentMode: true})
	priced := release1()
	priced.version = "hcm-r2"
	for i := 1; i <= 10; i++ {
		priced.effects[fmt.Sprintf("p%03d-m1", i)] = "covers_visit"
	}
	priced.edit = func(checked *dataimport.Checked) {
		for i := range checked.Places {
			if checked.Places[i].ID == "p001" {
				checked.Places[i].Description += " " + canaryPromptText
			}
		}
	}
	s.publishRelease(priced)
	s.exec(`UPDATE checked_releases SET is_active = false`)
	s.exec(`UPDATE checked_releases SET is_active = true WHERE version = 'hcm-r2'`)
	s.exec(`UPDATE accounts SET display_name = $1, email = $2 WHERE id = $3`, canaryName, canaryEmail, linhID)
	date := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	insertAgentWorkspace(s, sessionRow{id: readOne, draft: stoppedDraft, request: `{"v":1,"days":[{"date":"` + date +
		`","opensAtMinute":480,"closesAtMinute":1260}],"startingPlaceId":"p017","individualBudgetVnd":1000000,` +
		`"participantIds":["` + linhID + `"]}`})

	var candidates []map[string]any
	for i := 1; i <= 10; i++ {
		candidates = append(candidates, map[string]any{"place": fmt.Sprintf("p%03d", i), "scores": []any{
			map[string]any{"member": "traveler-1", "score": 8, "rationale": "Fits the trip " + canaryRationale + "."}}})
	}
	provider := newFakeModel(t,
		answer(t, map[string]any{"candidates": candidates, "dayFrame": []any{
			map[string]any{"date": date, "period": "morning", "placeIds": []string{"p001"}}}}),
		// The visit ends after the day closes, so the draft asks for a repair.
		scheduleOfPin(t, date, "20:30", "21:30"),
		completion("stop", map[string]any{"role": "assistant", "content": "not a schedule " + canaryResponseText}),
		scheduleOfPin(t, date, "09:00", "10:30"))

	// Installed once the database container runs: the container client
	// reports its own HTTP calls to the global providers, which are not
	// TripMind telemetry.
	receiver, exports := startOTLPCapture(t)
	stdout := &bytes.Buffer{}
	var stdoutMu sync.Mutex
	tel := installExportedTelemetry(t, receiver, writerFunc(func(p []byte) (int, error) {
		stdoutMu.Lock()
		defer stdoutMu.Unlock()
		return stdout.Write(p)
	}))

	model := modelSettings(provider.url, "fake-model")
	settings := agentServerSettings(s.store, model)
	overrides := map[string]string{
		"EMAIL_PROVIDER": "gmail", "GMAIL_USER": "noreply@example.test", "EMAIL_FROM": "TripMind <noreply@example.test>",
		"GOOGLE_CLIENT_SECRET": canaryClientSecret, "GMAIL_REFRESH_TOKEN": canaryRefreshToken,
	}
	get := func(name string) string {
		if value, ok := overrides[name]; ok {
			return value
		}
		return settings(name)
	}
	handler, closeHandler, err := bootstrap.NewHandler(s.ctx, get, "https://tripmind.example.test")
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			closeHandler()
		}
	})

	// A planning run: proposal, a draft that needs a repair, an unusable
	// answer and the repaired draft.
	runs := "/planning-sessions/" + readOne + "/agent-runs"
	if admitted := exchange(t, handler, s, http.MethodPost, runs, linhID, `{"inputRevision":1}`,
		"Idempotency-Key: "+strings.Repeat("c", 16)); admitted.Code != http.StatusAccepted {
		t.Fatalf("admission = %d: %s", admitted.Code, admitted.Body)
	}
	var runID string
	if err := s.conn.QueryRow(s.ctx, `SELECT id FROM agent_runs`).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	if state, outcome := awaitOutcome(t, s.store, runID); state != "awaiting_confirmation" {
		t.Fatalf("proposal = %s/%s", state, outcome)
	}
	if selected := exchange(t, handler, s, http.MethodPut, runs+"/"+runID+"/selection", linhID,
		selectionJSON(1, []string{"p001"}, []string{"p002"})); selected.Code != http.StatusOK {
		t.Fatalf("selection = %d: %s", selected.Code, selected.Body)
	}
	if confirmed := exchange(t, handler, s, http.MethodPost, runs+"/"+runID+"/confirmation", linhID,
		revisionJSON(2)); confirmed.Code != http.StatusAccepted {
		t.Fatalf("confirmation = %d: %s", confirmed.Code, confirmed.Body)
	}
	state, outcome := awaitOutcome(t, s.store, runID)
	if state == "queued" || state == "processing" {
		t.Fatalf("run = %s/%s, want it finished", state, outcome)
	}
	if state != "completed" {
		t.Fatalf("run = %s/%s, want completed after the repairs", state, outcome)
	}
	if read := exchange(t, handler, s, http.MethodGet, runs+"/"+runID, linhID, ""); read.Code != http.StatusOK {
		t.Fatalf("snapshot read = %d: %s", read.Code, read.Body)
	}

	// A limit change, then a start the lowered allowance rejects.
	limits := exchange(t, handler, s, http.MethodGet, "/admin/agent-usage-limits", adminID, "")
	if limits.Code != http.StatusOK {
		t.Fatalf("limits = %d: %s", limits.Code, limits.Body)
	}
	revision := decode(t, limits)["individual"].(map[string]any)["revision"].(float64)
	if changed := exchange(t, handler, s, http.MethodPut, "/admin/agent-usage-limits/individual", adminID,
		fmt.Sprintf(`{"dailyLimit":1,"revision":%d}`, int(revision))); changed.Code != http.StatusOK {
		t.Fatalf("limit change = %d: %s", changed.Code, changed.Body)
	}
	rejected := exchange(t, handler, s, http.MethodPost, runs, linhID, `{"inputRevision":1}`,
		"Idempotency-Key: "+strings.Repeat("d", 16))
	if rejected.Code != http.StatusTooManyRequests || problemType(t, rejected) != "agent-daily-allowance-exhausted" {
		t.Fatalf("second start = %d: %s, want the exhausted allowance", rejected.Code, rejected.Body)
	}
	accountingDate, _ := decode(t, rejected)["accountingDate"].(string)
	if accountingDate == "" {
		t.Fatalf("the rejection names no accounting date: %s", rejected.Body)
	}

	// A business invitation, delivered through the stubbed Gmail API.
	if invited := exchange(t, handler, s, http.MethodPost, "/admin/business-invitations", adminID,
		`{"displayName":"`+canaryInviteeName+`","email":"`+canaryInviteeEmail+`"}`); invited.Code != http.StatusCreated {
		t.Fatalf("business invitation = %d: %s", invited.Code, invited.Body)
	}

	closeHandler()
	closed = true
	flush, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := tel.Shutdown(flush); err != nil {
		t.Fatalf("flush telemetry: %v", err)
	}

	// Positive controls: each canary reached the place it must not leak from.
	_, modelBodies := provider.received()
	if len(modelBodies) != 4 {
		t.Fatalf("model requests = %d, want 4: the proposal, the draft, the unusable answer and the repair", len(modelBodies))
	}
	if !slices.ContainsFunc(modelBodies, func(body string) bool { return strings.Contains(body, canaryPromptText) }) {
		t.Fatal("the prompt canary never reached the model, so its absence proves nothing")
	}
	google.mu.Lock()
	tokenForms, sends := google.tokenForms, google.sends
	google.mu.Unlock()
	if len(sends) == 0 || sends[0] != "Bearer "+canaryAccessToken || !slices.ContainsFunc(tokenForms, func(form string) bool {
		return strings.Contains(form, url.QueryEscape(canaryRefreshToken)) && strings.Contains(form, url.QueryEscape(canaryClientSecret))
	}) {
		t.Fatalf("the email credentials were not used: %d sends, token forms %d", len(sends), len(tokenForms))
	}
	captured := exports()
	byPath := map[string][][]byte{}
	for _, export := range captured {
		if export.authorization != "Basic "+canaryOTLPHeader {
			t.Errorf("export to %s lacked the configured header", export.path)
		}
		byPath[export.path] = append(byPath[export.path], export.body)
	}
	for _, path := range []string{"/otlp/v1/logs", "/otlp/v1/traces", "/otlp/v1/metrics"} {
		if len(byPath[path]) == 0 {
			t.Fatalf("nothing was exported to %s", path)
		}
	}

	// AC-1: no canary in the payloads or the local log lines.
	dsn, err := url.Parse(s.database.DSN)
	if err != nil {
		t.Fatal(err)
	}
	signingKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x6b}, 32))
	canaries := map[string]string{
		"member name": canaryName, "member email": canaryEmail, "invitee name": canaryInviteeName,
		"invitee email": canaryInviteeEmail, "model key": modelKey, "OTLP header": canaryOTLPHeader,
		"database URL": s.database.DSN, "token signing key": signingKey, "Google client secret": canaryClientSecret,
		"Gmail refresh token": canaryRefreshToken, "Gmail access token": canaryAccessToken,
		"prompt text": canaryPromptText, "response text": canaryResponseText, "rationale": canaryRationale,
	}
	// The container's password is a common word, so its credentials are
	// searched in the form the URL carries them.
	if dsn.User != nil {
		canaries["database credentials"] = dsn.User.String() + "@"
	}
	stdoutMu.Lock()
	local := stdout.String()
	stdoutMu.Unlock()
	for what, canary := range canaries {
		for _, export := range captured {
			if bytes.Contains(export.body, []byte(canary)) {
				t.Errorf("the %s appears in the export to %s", what, export.path)
			}
		}
		if strings.Contains(local, canary) {
			t.Errorf("the %s appears in the local log lines", what)
		}
	}

	// AC-2: every label of every exported metric is allowlisted and bounded.
	seen := map[string]bool{}
	for _, body := range byPath["/otlp/v1/metrics"] {
		var request collectormetrics.ExportMetricsServiceRequest
		if err := proto.Unmarshal(body, &request); err != nil {
			t.Fatalf("decode exported metrics: %v", err)
		}
		for _, resource := range request.ResourceMetrics {
			for _, scope := range resource.ScopeMetrics {
				for _, m := range scope.Metrics {
					seen[m.Name] = true
					for _, attributes := range pointAttributes(m) {
						for _, kv := range attributes {
							if kv.Key == "event_type" {
								seen["event_type="+kv.Value.GetStringValue()] = true
							}
						}
					}
					allowed, known := metricLabelAllowlist[m.Name]
					if !known {
						t.Errorf("metric %s from %s is not in the allowlist", m.Name, scope.GetScope().GetName())
						continue
					}
					for _, attributes := range pointAttributes(m) {
						for _, kv := range attributes {
							values, ok := allowed[kv.Key]
							if !ok {
								t.Errorf("metric %s has label %s outside its allowlist", m.Name, kv.Key)
							} else if !slices.Contains(values, kv.Value.GetStringValue()) {
								t.Errorf("metric %s label %s = %q, outside its bounded set", m.Name, kv.Key, kv.Value.GetStringValue())
							}
						}
					}
				}
			}
		}
		for what, identifier := range map[string]string{"run ID": runID, "session ID": readOne, "member account ID": linhID,
			"admin account ID": adminID, "accounting date": accountingDate, "violation code": "outsideDailyWindow"} {
			if bytes.Contains(body, []byte(identifier)) {
				t.Errorf("the %s appears in the exported metrics", what)
			}
		}
	}
	for _, name := range []string{"tripmind.planning.runs.finished", "tripmind.planning.quota.events",
		"tripmind.planning.status.fallback_reads", "tripmind.planning.model.tokens",
		"tripmind.planning.violations.blocked", "tripmind.planning.repair.rounds"} {
		if !seen[name] {
			t.Errorf("metric %s was not exported, so its labels went unchecked", name)
		}
	}
	for _, eventType := range []string{"limit_changed", "quota_rejected"} {
		if !seen["event_type="+eventType] {
			t.Errorf("no quota event of type %s was exported", eventType)
		}
	}

	// AC-3: the run ID correlates the run's logs and traces.
	for _, path := range []string{"/otlp/v1/logs", "/otlp/v1/traces"} {
		if !slices.ContainsFunc(byPath[path], func(body []byte) bool { return bytes.Contains(body, []byte(runID)) }) {
			t.Errorf("the run ID is missing from the export to %s", path)
		}
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
