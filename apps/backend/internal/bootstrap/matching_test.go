package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewHandlerWithoutDatabaseLeavesMatchingAbsent(t *testing.T) {
	router, _, err := NewHandler(t.Context(), settings(map[string]string{}), "")
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/matching/consent", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /matching/consent without DATABASE_URL = %d; want 404", rec.Code)
	}
}
