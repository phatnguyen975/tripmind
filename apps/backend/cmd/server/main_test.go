package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestServerHealth(t *testing.T) {
	testServerHealth(t, "")
}

func TestServerRejectsInvalidDatabaseConfiguration(t *testing.T) {
	testServerHealth(t, "postgresql://[invalid")
}

func testServerHealth(t *testing.T, databaseURL string) {
	t.Helper()
	executable := filepath.Join(t.TempDir(), "server")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-o", executable, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build server: %v: %s", err, output)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal("allocate local port")
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal("release local port")
	}
	command := exec.Command(executable)
	command.Dir = t.TempDir()
	for _, entry := range command.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.EqualFold(name, "PORT") && !strings.EqualFold(name, "GIN_MODE") &&
			!strings.EqualFold(name, "DATABASE_URL") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, fmt.Sprintf("PORT=%d", port), "GIN_MODE=release", "DATABASE_URL="+databaseURL)
	if databaseURL != "" {
		runCtx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		run := exec.CommandContext(runCtx, executable)
		run.Dir, run.Env = command.Dir, command.Env
		output, err := run.CombinedOutput()
		if err == nil || runCtx.Err() != nil || !strings.Contains(string(output), "DATABASE_URL is invalid") ||
			strings.Contains(string(output), databaseURL) {
			t.Fatalf("expected safe DATABASE_URL configuration failure, got %v", err)
		}
		return
	}
	if err := command.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() {
		if err := command.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Errorf("stop server: %v", err)
		}
		_ = command.Wait()
	})
	client := &http.Client{Timeout: time.Second}
	url := fmt.Sprintf("http://127.0.0.1:%d/health", port)
	var response *http.Response
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		response, err = client.Get(url)
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if response == nil {
		t.Fatalf("server did not become ready: %v", err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error("close response body")
		}
	}()
	if response.StatusCode != http.StatusNoContent {
		t.Errorf("health status = %d, want %d", response.StatusCode, http.StatusNoContent)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil || len(body) != 0 {
		t.Error("health response must have an empty body")
	}
}
