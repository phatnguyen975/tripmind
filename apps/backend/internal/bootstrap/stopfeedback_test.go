package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewHandlerWithoutDatabaseLeavesStopFeedbackAbsent(t *testing.T) {
	router, _, err := NewHandler(t.Context(), settings(map[string]string{}), "")
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e/stop-reports", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST /schedules/.../stop-reports without db = %d, want 404", rec.Code)
	}
}
