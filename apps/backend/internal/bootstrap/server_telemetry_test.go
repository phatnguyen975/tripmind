package bootstrap

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	collectorlogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	"google.golang.org/protobuf/proto"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
)

const otlpHeaderCanary = "glc_canary-run-header"

type capturedExport struct {
	path, authorization string
	body                []byte
}

func startOTLPReceiver(t *testing.T, hang bool) (*httptest.Server, func() []capturedExport) {
	t.Helper()
	var (
		mu      sync.Mutex
		exports []capturedExport
	)
	release := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hang {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		exports = append(exports, capturedExport{r.URL.Path, r.Header.Get("Authorization"), body})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	return server, func() []capturedExport {
		mu.Lock()
		defer mu.Unlock()
		return append([]capturedExport(nil), exports...)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// restoreProcessTelemetry puts back the globals that run installs.
func restoreProcessTelemetry(t *testing.T) {
	t.Helper()
	logger, errors := slog.Default(), otel.GetErrorHandler()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		otel.SetErrorHandler(errors)
	})
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func startRun(t *testing.T, receiver *httptest.Server, stdout io.Writer, timeout time.Duration) (int, context.CancelFunc, <-chan error) {
	t.Helper()
	restoreProcessTelemetry(t)
	port := freePort(t)
	values := map[string]string{
		"PORT": fmt.Sprint(port), "GIN_MODE": "test",
		"OTEL_EXPORTER_OTLP_ENDPOINT": receiver.URL + "/otlp",
		"OTEL_EXPORTER_OTLP_HEADERS":  "Authorization=Basic%20" + otlpHeaderCanary,
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, func(key string) string { return values[key] },
			runOptions{stdout: stdout, exportClient: receiver.Client(), shutdownTimeout: timeout})
	}()
	t.Cleanup(cancel)
	return port, cancel, done
}

func getWhenReady(t *testing.T, url string) []byte {
	t.Helper()
	client := &http.Client{Timeout: time.Second}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		response, err := client.Get(url)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		return body
	}
	t.Fatalf("%s never answered", url)
	return nil
}

func TestRunExportsUnderVersionRevisionAndFlushesBeforeReturning(t *testing.T) {
	receiver, exports := startOTLPReceiver(t, false)
	stdout := &syncBuffer{}
	port, cancel, done := startRun(t, receiver, stdout, 5*time.Second)

	var version struct{ Revision string }
	if err := json.Unmarshal(getWhenReady(t, fmt.Sprintf("http://127.0.0.1:%d/version", port)), &version); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run: %v", err)
	}

	var logExports int
	for _, export := range exports() {
		if export.authorization != "Basic "+otlpHeaderCanary {
			t.Errorf("%s export lacks the configured header", export.path)
		}
		if export.path != "/otlp/v1/logs" {
			continue
		}
		var request collectorlogs.ExportLogsServiceRequest
		if err := proto.Unmarshal(export.body, &request); err != nil {
			t.Fatal(err)
		}
		for _, resourceLogs := range request.GetResourceLogs() {
			logExports++
			serviceVersion := ""
			for _, attribute := range resourceLogs.GetResource().GetAttributes() {
				if attribute.GetKey() == "service.version" {
					serviceVersion = attribute.GetValue().GetStringValue()
				}
			}
			if version.Revision == "" || serviceVersion != version.Revision {
				t.Errorf("service.version = %q, want /version revision %q", serviceVersion, version.Revision)
			}
		}
	}
	if logExports == 0 {
		t.Fatal("no log export reached the receiver before run returned")
	}
	output := stdout.String()
	if strings.Contains(output, otlpHeaderCanary) {
		t.Error("stdout contains the OTLP header value")
	}
	lines := 0
	for scanner := bufio.NewScanner(strings.NewReader(output)); scanner.Scan(); lines++ {
		var record map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil || record["service"] != "tripmind-backend" {
			t.Fatalf("stdout line %q is not a service JSON record", scanner.Text())
		}
	}
	if lines == 0 {
		t.Fatal("run wrote no stdout log lines")
	}
}

func TestRunShutdownIsBoundedWhenReceiverHangs(t *testing.T) {
	receiver, _ := startOTLPReceiver(t, true)
	port, cancel, done := startRun(t, receiver, &syncBuffer{}, 300*time.Millisecond)
	getWhenReady(t, fmt.Sprintf("http://127.0.0.1:%d/health", port))

	cancel()
	select {
	case err := <-done:
		if err != nil && strings.Contains(err.Error(), otlpHeaderCanary) {
			t.Fatalf("run error exposes the header: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("run did not return within the shutdown timeout while the receiver hung")
	}
}

func TestRunReportsTheRevisionRenderDeployed(t *testing.T) {
	const sha = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903"
	restoreProcessTelemetry(t)
	t.Cleanup(func() { httpapi.SetHostRevision("") })
	port := freePort(t)
	values := map[string]string{"PORT": fmt.Sprint(port), "GIN_MODE": "test", "RENDER_GIT_COMMIT": sha}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, func(key string) string { return values[key] },
			runOptions{stdout: io.Discard, shutdownTimeout: 5 * time.Second})
	}()

	var version struct{ Revision, ShortRevision string }
	if err := json.Unmarshal(getWhenReady(t, fmt.Sprintf("http://127.0.0.1:%d/version", port)), &version); err != nil {
		t.Fatal(err)
	}
	if version.Revision != sha || version.ShortRevision != sha[:8] {
		t.Errorf("GET /version = %+v, want revision %s", version, sha)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run: %v", err)
	}
}
