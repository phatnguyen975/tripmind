package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const otlpCanary = "glc_canary-binary-header"

func buildServer(t *testing.T) string {
	t.Helper()
	executable := filepath.Join(t.TempDir(), "server")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	if output, err := exec.CommandContext(t.Context(), "go", "build", "-o", executable, ".").CombinedOutput(); err != nil {
		t.Fatalf("build server: %v: %s", err, output)
	}
	return executable
}

// serverEnvironment drops inherited server and telemetry settings, then adds extra.
func serverEnvironment(extra ...string) []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		upper := strings.ToUpper(name)
		if upper == "PORT" || upper == "GIN_MODE" || upper == "DATABASE_URL" || strings.HasPrefix(upper, "OTEL_") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, extra...)
}

func localPort(t *testing.T) int {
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

func TestServerWithoutOTLPEndpointLogsJSONAndExportsNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("graceful shutdown is driven by an interrupt signal")
	}
	var hits atomic.Int32
	collector := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(collector.Close)
	port := localPort(t)

	command := exec.Command(buildServer(t))
	command.Dir = t.TempDir()
	// Signal-specific SDK settings must not turn export on by themselves.
	command.Env = serverEnvironment(fmt.Sprintf("PORT=%d", port), "GIN_MODE=release", "DATABASE_URL=",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT="+collector.URL, "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT="+collector.URL,
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT="+collector.URL)
	var stdout bytes.Buffer
	command.Stdout = &stdout
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill() })

	client := &http.Client{Timeout: time.Second}
	ready := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && !ready; time.Sleep(50 * time.Millisecond) {
		if response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port)); err == nil {
			_ = response.Body.Close()
			ready = true
		}
	}
	if !ready {
		t.Fatal("server did not become ready")
	}
	if err := command.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("server exit: %v", err)
	}

	if hits.Load() != 0 {
		t.Fatalf("export requests = %d, want none without OTEL_EXPORTER_OTLP_ENDPOINT", hits.Load())
	}
	lines := 0
	for scanner := bufio.NewScanner(&stdout); scanner.Scan(); lines++ {
		var record map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("stdout line %q is not JSON", scanner.Text())
		}
		if record["level"] == nil || record["time"] == nil || record["service"] != "tripmind-backend" {
			t.Fatalf("stdout record %v lacks level, time or service", record)
		}
	}
	if lines == 0 {
		t.Fatal("server wrote no stdout log lines")
	}
}

func TestServerRejectsInvalidOTLPSettings(t *testing.T) {
	executable := buildServer(t)
	for _, tt := range []struct {
		name, endpoint, headers, setting string
	}{
		{"plain HTTP endpoint", "http://collector.example.test/otlp", "Authorization=" + otlpCanary, "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{"malformed endpoint", "https://[" + otlpCanary, "Authorization=" + otlpCanary, "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{"missing headers", "https://collector.example.test/otlp", "", "OTEL_EXPORTER_OTLP_HEADERS"},
		{"malformed headers", "https://collector.example.test/otlp", "Authorization " + otlpCanary, "OTEL_EXPORTER_OTLP_HEADERS"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, executable)
			command.Dir = t.TempDir()
			command.Env = serverEnvironment(fmt.Sprintf("PORT=%d", localPort(t)), "GIN_MODE=release", "DATABASE_URL=",
				"OTEL_EXPORTER_OTLP_ENDPOINT="+tt.endpoint, "OTEL_EXPORTER_OTLP_HEADERS="+tt.headers)
			output, err := command.CombinedOutput()
			if err == nil || ctx.Err() != nil {
				t.Fatalf("server did not stop at startup: %v", err)
			}
			if !strings.Contains(string(output), tt.setting) {
				t.Fatalf("startup error does not name %s", tt.setting)
			}
			if strings.Contains(string(output), otlpCanary) || strings.Contains(string(output), tt.endpoint) {
				t.Fatal("startup error prints the setting value")
			}
		})
	}
}
