package httpapi

import (
	"bufio"
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRouterWritesAccessLogsThroughSlog(t *testing.T) {
	var logs, ginOutput bytes.Buffer
	previous, previousWriter, previousMode := slog.Default(), gin.DefaultWriter, gin.Mode()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	gin.DefaultWriter = &ginOutput
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { slog.SetDefault(previous); gin.DefaultWriter = previousWriter; gin.SetMode(previousMode) })

	router := NewRouter("")
	router.GET("/items/:itemId", func(c *gin.Context) { c.Status(http.StatusAccepted) })
	for _, target := range []string{"/items/canary-item-id?token=canary-query", "/missing"} {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
	}

	if ginOutput.Len() != 0 {
		t.Errorf("Gin wrote plain access lines: %q", ginOutput.String())
	}
	if strings.Contains(logs.String(), "canary") {
		t.Errorf("access log carries a path value or query: %s", logs.String())
	}
	var records []map[string]any
	scanner := bufio.NewScanner(&logs)
	for scanner.Scan() {
		var record map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("access log line %q is not JSON", scanner.Text())
		}
		records = append(records, record)
	}
	want := []struct {
		route  string
		status float64
	}{{"/items/:itemId", http.StatusAccepted}, {"unmatched", http.StatusNotFound}}
	if len(records) != len(want) {
		t.Fatalf("access records = %v, want %d", records, len(want))
	}
	for index, record := range records {
		if record["method"] != http.MethodGet || record["route"] != want[index].route ||
			record["status"] != want[index].status || record["duration_ms"] == nil {
			t.Errorf("access record %v, want GET %s %v with duration", record, want[index].route, want[index].status)
		}
	}
}
