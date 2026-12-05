//go:build integration

package placesintegration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

// TestPlacesRoutesFollowPublicMediaConfiguration proves T02.1-D through the
// production composition root: the routes exist only when R2_PUBLIC_BASE_URL
// is configured, and then they are served by the real adapter.
func TestPlacesRoutesFollowPublicMediaConfiguration(t *testing.T) {
	ctx, _, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	statusOf := func(path string, values map[string]string) int {
		t.Helper()
		values["DATABASE_URL"] = dsn
		handler, closeHandler, err := bootstrap.NewHandler(context.Background(), func(name string) string { return values[name] }, "")
		if err != nil {
			t.Fatal(err)
		}
		defer closeHandler()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response.Code
	}
	status := func(values map[string]string) int {
		t.Helper()
		return statusOf("/place-filter-options", values)
	}

	if got := status(map[string]string{}); got != http.StatusNotFound {
		t.Fatalf("without R2_PUBLIC_BASE_URL the route returned %d, want it absent (404)", got)
	}
	// The importer's own object-storage settings do not enable discovery.
	if got := status(map[string]string{"R2_ENDPOINT": "https://storage.example.test"}); got != http.StatusNotFound {
		t.Fatalf("with only R2_ENDPOINT the route returned %d, want it absent (404)", got)
	}
	// Configured, the route answers from the empty database as unavailable.
	if got := status(map[string]string{"R2_PUBLIC_BASE_URL": "https://media.example.test"}); got != http.StatusServiceUnavailable {
		t.Fatalf("with R2_PUBLIC_BASE_URL the route returned %d, want 503 from the empty store", got)
	}

	// The details route follows the same gate (T03.1-G).
	for _, path := range []string{"/places/p002", "/places/%00"} {
		if got := statusOf(path, map[string]string{}); got != http.StatusNotFound {
			t.Fatalf("without R2_PUBLIC_BASE_URL GET %s returned %d, want it absent (404)", path, got)
		}
		if got := statusOf(path, map[string]string{"R2_ENDPOINT": "https://storage.example.test"}); got != http.StatusNotFound {
			t.Fatalf("with only R2_ENDPOINT GET %s returned %d, want it absent (404)", path, got)
		}
		if got := statusOf(path, map[string]string{"R2_PUBLIC_BASE_URL": "https://media.example.test"}); got != http.StatusServiceUnavailable {
			t.Fatalf("with R2_PUBLIC_BASE_URL GET %s returned %d, want 503 from the empty store", path, got)
		}
	}
}
