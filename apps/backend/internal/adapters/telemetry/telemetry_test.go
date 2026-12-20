package telemetry

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	collectorlogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	"google.golang.org/protobuf/proto"
)

const (
	headerCanary = "glc_canary-header-value"
	testRevision = "0123456789abcdef0123456789abcdef01234567"
)

type exportRequest struct {
	path, authorization string
	body                []byte
}

// otlpReceiver is a fake OTLP/HTTP collector served over TLS.
type otlpReceiver struct {
	mu       sync.Mutex
	requests []exportRequest
	server   *httptest.Server
}

func newOTLPReceiver(t *testing.T, hang bool) *otlpReceiver {
	t.Helper()
	receiver := &otlpReceiver{}
	release := make(chan struct{})
	receiver.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hang {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		body, _ := io.ReadAll(r.Body)
		receiver.mu.Lock()
		receiver.requests = append(receiver.requests, exportRequest{r.URL.Path, r.Header.Get("Authorization"), body})
		receiver.mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	t.Cleanup(receiver.server.Close)
	t.Cleanup(func() { close(release) })
	return receiver
}

func (r *otlpReceiver) byPath() map[string][]exportRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	paths := map[string][]exportRequest{}
	for _, request := range r.requests {
		paths[request.path] = append(paths[request.path], request)
	}
	return paths
}

// lockedBuffer collects stdout lines written from several goroutines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func emitEachSignal(t *testing.T, tel *Telemetry) {
	t.Helper()
	tel.Logger.Info("telemetry probe log")
	_, span := tel.TracerProvider.Tracer("telemetry-test").Start(t.Context(), "telemetry probe span")
	span.End()
	counter, err := tel.MeterProvider.Meter("telemetry-test").Int64Counter("telemetry_probe_total")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(t.Context(), 1)
}

func resourceAttributes(t *testing.T, path string, body []byte) []map[string]string {
	t.Helper()
	var resources [][]*commonpb.KeyValue
	switch {
	case strings.HasSuffix(path, "/v1/traces"):
		var request collectortrace.ExportTraceServiceRequest
		if err := proto.Unmarshal(body, &request); err != nil {
			t.Fatalf("decode traces: %v", err)
		}
		for _, item := range request.GetResourceSpans() {
			resources = append(resources, item.GetResource().GetAttributes())
		}
	case strings.HasSuffix(path, "/v1/metrics"):
		var request collectormetrics.ExportMetricsServiceRequest
		if err := proto.Unmarshal(body, &request); err != nil {
			t.Fatalf("decode metrics: %v", err)
		}
		for _, item := range request.GetResourceMetrics() {
			resources = append(resources, item.GetResource().GetAttributes())
		}
	case strings.HasSuffix(path, "/v1/logs"):
		var request collectorlogs.ExportLogsServiceRequest
		if err := proto.Unmarshal(body, &request); err != nil {
			t.Fatalf("decode logs: %v", err)
		}
		for _, item := range request.GetResourceLogs() {
			resources = append(resources, item.GetResource().GetAttributes())
		}
	}
	var out []map[string]string
	for _, attributes := range resources {
		values := map[string]string{}
		for _, attribute := range attributes {
			values[attribute.GetKey()] = attribute.GetValue().GetStringValue()
		}
		out = append(out, values)
	}
	return out
}

func TestExportsEverySignalWithServiceResourceAndProtectedHeader(t *testing.T) {
	receiver := newOTLPReceiver(t, false)
	stdout := &lockedBuffer{}
	tel, err := New(Options{
		Endpoint: receiver.server.URL + "/otlp", Headers: map[string]string{"Authorization": "Basic " + headerCanary},
		Version: testRevision, Stdout: stdout, HTTPClient: receiver.server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	emitEachSignal(t, tel)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := tel.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	paths := receiver.byPath()
	for _, path := range []string{"/otlp/v1/traces", "/otlp/v1/metrics", "/otlp/v1/logs"} {
		requests := paths[path]
		if len(requests) == 0 {
			t.Errorf("receiver got no %s export; paths = %v", path, len(paths))
			continue
		}
		for _, request := range requests {
			if request.authorization != "Basic "+headerCanary {
				t.Errorf("%s Authorization header missing", path)
			}
			if bytes.Contains(request.body, []byte(headerCanary)) {
				t.Errorf("%s payload contains the header value", path)
			}
			resources := resourceAttributes(t, path, request.body)
			if len(resources) == 0 {
				t.Errorf("%s export has no resource", path)
			}
			for _, resource := range resources {
				if resource["service.name"] != ServiceName || resource["service.version"] != testRevision {
					t.Errorf("%s resource = %v, want service %s at %s", path, resource, ServiceName, testRevision)
				}
			}
		}
	}
	if strings.Contains(stdout.String(), headerCanary) {
		t.Error("stdout logs contain the header value")
	}
}

func TestShutdownStopsAtDeadlineWhenReceiverHangs(t *testing.T) {
	receiver := newOTLPReceiver(t, true)
	endpoint := receiver.server.URL + "/otlp"
	tel, err := New(Options{
		Endpoint: endpoint, Headers: map[string]string{"Authorization": "Basic " + headerCanary},
		Version: testRevision, Stdout: &lockedBuffer{}, HTTPClient: receiver.server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	emitEachSignal(t, tel)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	started := time.Now()
	err = tel.Shutdown(ctx)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("shutdown took %v with a hanging receiver", elapsed)
	}
	if err == nil {
		t.Fatal("shutdown reported success although nothing was delivered")
	}
	if strings.Contains(err.Error(), headerCanary) || strings.Contains(err.Error(), endpoint) {
		t.Fatalf("shutdown error %q exposes the endpoint or header", err)
	}
}

func TestWithoutEndpointWritesJSONLogsAndExportsNothing(t *testing.T) {
	var hits atomic.Int32
	collector := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(collector.Close)
	// The SDK's own environment lookup must not turn export on.
	for _, name := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"} {
		t.Setenv(name, collector.URL)
	}
	stdout := &lockedBuffer{}
	tel, err := New(Options{Version: "dev", Stdout: stdout})
	if err != nil {
		t.Fatal(err)
	}
	emitEachSignal(t, tel)
	tel.Logger.Warn("second probe", "attempt", 2)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := tel.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("export requests = %d, want none", hits.Load())
	}
	assertJSONLogLines(t, stdout.String(), 2)
}

func assertJSONLogLines(t *testing.T, output string, want int) {
	t.Helper()
	lines := 0
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		lines++
		var record map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("stdout line %q is not JSON", scanner.Text())
		}
		if record["level"] == nil || record["time"] == nil || record["service"] != ServiceName {
			t.Fatalf("stdout record %v lacks level, time or service", record)
		}
	}
	if lines != want {
		t.Fatalf("stdout lines = %d, want %d", lines, want)
	}
}

func TestInMemoryModeCapturesEverySignal(t *testing.T) {
	stdout := &lockedBuffer{}
	tel, memory := NewInMemory(stdout, testRevision)
	emitEachSignal(t, tel)

	if spans := memory.Spans(); len(spans) != 1 || spans[0].Name != "telemetry probe span" {
		t.Errorf("spans = %v, want the probe span", spans)
	}
	logs := memory.Logs()
	if len(logs) != 1 || logs[0].Body().AsString() != "telemetry probe log" {
		t.Errorf("log records = %d, want the probe record", len(logs))
	}
	metrics, err := memory.Metrics(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, scope := range metrics.ScopeMetrics {
		for _, metric := range scope.Metrics {
			found = found || metric.Name == "telemetry_probe_total"
		}
	}
	if !found {
		t.Error("metrics do not include the probe counter")
	}
	if name, _ := metrics.Resource.Set().Value("service.name"); name.AsString() != ServiceName {
		t.Errorf("metric resource service.name = %q", name.AsString())
	}
	assertJSONLogLines(t, stdout.String(), 1)
	if err := tel.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
}
