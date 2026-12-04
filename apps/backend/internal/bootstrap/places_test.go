package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const unreachableDatabase = "postgres://invalid:invalid@127.0.0.1:1/tripmind?sslmode=disable"

func settings(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestPrepareRouteGroupsEnablesPlacesOnlyWithPublicMediaURL(t *testing.T) {
	for _, test := range []struct {
		name   string
		values map[string]string
		groups int
	}{
		{name: "unset", values: map[string]string{}, groups: 0},
		{name: "HTTPS origin", values: map[string]string{"R2_PUBLIC_BASE_URL": "https://media.example.test"}, groups: 1},
		{name: "importer settings alone", values: map[string]string{
			"R2_ENDPOINT": "https://storage.example.test", "R2_BUCKET": "media",
		}, groups: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			groups, err := prepareRouteGroups(settings(test.values), "")
			if err != nil || len(groups) != test.groups {
				t.Fatalf("prepareRouteGroups() = (%d groups, %v), want %d groups", len(groups), err, test.groups)
			}
		})
	}
}

func TestNewHandlerRejectsInvalidPublicMediaURLBeforeOpeningDatabase(t *testing.T) {
	for _, value := range []string{"media.example.test", "http://media.example.test", "https://media.example.test/path", " "} {
		t.Run(value, func(t *testing.T) {
			values := map[string]string{"DATABASE_URL": unreachableDatabase, "R2_PUBLIC_BASE_URL": value}
			_, _, err := NewHandler(context.Background(), settings(values), "")
			if err == nil || !strings.Contains(err.Error(), "R2_PUBLIC_BASE_URL") {
				t.Fatalf("NewHandler error = %v, want a configuration error naming R2_PUBLIC_BASE_URL before database connection", err)
			}
		})
	}
}

// Without DATABASE_URL the server exposes health only, as for accounts, but an
// invalid R2_PUBLIC_BASE_URL still stops startup so a misconfiguration is not
// hidden until a database is added.
func TestNewHandlerWithoutDatabaseLeavesPlacesAbsent(t *testing.T) {
	values := map[string]string{"R2_PUBLIC_BASE_URL": "https://media.example.test"}
	handler, closeHandler, err := NewHandler(context.Background(), settings(values), "")
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/place-filter-options", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("places route status without a database = %d, want 404", response.Code)
	}
}

func TestNewHandlerWithoutDatabaseRejectsInvalidPublicMediaURL(t *testing.T) {
	for _, value := range []string{"media.example.test", "http://media.example.test", " "} {
		t.Run(value, func(t *testing.T) {
			values := map[string]string{"R2_PUBLIC_BASE_URL": value}
			_, _, err := NewHandler(context.Background(), settings(values), "")
			if err == nil || !strings.Contains(err.Error(), "R2_PUBLIC_BASE_URL") {
				t.Fatalf("NewHandler error = %v, want a configuration error naming R2_PUBLIC_BASE_URL", err)
			}
		})
	}
}
