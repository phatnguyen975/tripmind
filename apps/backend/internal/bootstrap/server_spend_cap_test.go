package bootstrap

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

// FEAT-013-T02.4-AC-3: a partial or invalid cap stops startup.
func TestRunStopsOnAnInvalidSpendCap(t *testing.T) {
	for name, cap := range map[string]map[string]string{
		"amount without period": {"AGENT_MODEL_SPEND_CAP_USD": "73.5"},
		"weekly period":         {"AGENT_MODEL_SPEND_CAP_USD": "73.5", "AGENT_MODEL_SPEND_CAP_PERIOD": "fortnight"},
	} {
		t.Run(name, func(t *testing.T) {
			restoreProcessTelemetry(t)
			values := map[string]string{"PORT": fmt.Sprint(freePort(t)), "GIN_MODE": "test"}
			for key, value := range cap {
				values[key] = value
			}
			done := make(chan error, 1)
			go func() {
				done <- run(t.Context(), func(key string) string { return values[key] },
					runOptions{stdout: io.Discard, shutdownTimeout: time.Second})
			}()
			select {
			case err := <-done:
				if err == nil || !strings.Contains(err.Error(), "AGENT_MODEL_SPEND_CAP_PERIOD") ||
					strings.Contains(err.Error(), "73.5") || strings.Contains(err.Error(), "fortnight") {
					t.Fatalf("run error = %v, want one naming only the setting", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("run started despite an invalid spend cap")
			}
		})
	}
}
