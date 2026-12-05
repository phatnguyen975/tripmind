package placesapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

type filterOptionsStub struct {
	options places.FilterOptions
	err     error
	calls   int
}

func (s *filterOptionsStub) Read(context.Context) (places.FilterOptions, error) {
	s.calls++
	return s.options, s.err
}

func newFilterOptionsRouter(service FilterOptionsService) http.Handler {
	router := httpapi.NewRouter("http://127.0.0.1:5173")
	RegisterRoutes(router, Services{FilterOptions: service})
	return router
}

func getFilterOptions(handler http.Handler, authorization *string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/place-filter-options", nil)
	if authorization != nil {
		request.Header.Set("Authorization", *authorization)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func sampleOptions() places.FilterOptions {
	return places.FilterOptions{
		Release:     places.Release{ID: "release-1", Version: "hcm-r1"},
		Types:       []places.PlaceType{{Code: "market", LabelVI: "Chợ"}, {Code: "museum", LabelVI: "Bảo tàng"}},
		Districts:   []string{"Củ Chi", "Quận 1"},
		PriceLevels: []int{1, 2, 3, 4},
	}
}

func TestFilterOptionsReturnsTheActiveReleaseValues(t *testing.T) {
	response := getFilterOptions(newFilterOptionsRouter(&filterOptionsStub{options: sampleOptions()}), nil)

	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-cache" ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"release": map[string]any{"version": "hcm-r1"},
		"types": []any{
			map[string]any{"code": "market", "labelVi": "Chợ"},
			map[string]any{"code": "museum", "labelVi": "Bảo tàng"},
		},
		"districts":   []any{"Củ Chi", "Quận 1"},
		"priceLevels": []any{1.0, 2.0, 3.0, 4.0},
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("body = %s, want exactly the contract fields %v", response.Body.String(), want)
	}
}

func TestFilterOptionsWritesEmptyListsAsArrays(t *testing.T) {
	options := sampleOptions()
	options.Types, options.Districts = nil, nil
	response := getFilterOptions(newFilterOptionsRouter(&filterOptionsStub{options: options}), nil)

	var body map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if string(body["types"]) != "[]" || string(body["districts"]) != "[]" {
		t.Fatalf("empty lists = %s and %s, want []", body["types"], body["districts"])
	}
}

func TestFilterOptionsReportsUnavailablePlaces(t *testing.T) {
	response := getFilterOptions(newFilterOptionsRouter(&filterOptionsStub{err: places.ErrUnavailable}), nil)

	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Cache-Control") != "no-store" ||
		response.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	var problem map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"type": "urn:tripmind:problem:places-unavailable", "title": "Places are temporarily unavailable",
		"status": 503.0, "detail": "Try again later.",
	}
	if !reflect.DeepEqual(problem, want) {
		t.Fatalf("problem = %v, want %v", problem, want)
	}
}

func TestFilterOptionsHidesStorageFailures(t *testing.T) {
	response := getFilterOptions(newFilterOptionsRouter(&filterOptionsStub{err: errors.New("pq: password=hunter2")}), nil)

	if response.Code != http.StatusInternalServerError || response.Header().Get("Cache-Control") != "no-store" ||
		response.Header().Get("Content-Type") != "application/problem+json" ||
		!strings.Contains(response.Body.String(), "urn:tripmind:problem:internal-error") ||
		strings.Contains(response.Body.String(), "hunter2") {
		t.Fatalf("status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
}

// TestFilterOptionsIgnoresCredentials proves BR-005: a credential, whatever
// its shape, neither changes the response nor is rejected.
func TestFilterOptionsIgnoresCredentials(t *testing.T) {
	credentials := map[string]*string{
		"absent":    nil,
		"empty":     ptr(""),
		"scheme":    ptr("Bearer"),
		"basic":     ptr("Basic dXNlcjpwYXNz"),
		"garbage":   ptr("Bearer not-a-token"),
		"jwt-shape": ptr("Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ4In0.invalid-signature"),
	}
	for name, service := range map[string]*filterOptionsStub{
		"success":     {options: sampleOptions()},
		"unavailable": {err: places.ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			handler := newFilterOptionsRouter(service)
			reference := getFilterOptions(handler, nil)
			for credential, header := range credentials {
				got := getFilterOptions(handler, header)
				if got.Code != reference.Code || got.Body.String() != reference.Body.String() ||
					got.Header().Get("Cache-Control") != reference.Header().Get("Cache-Control") {
					t.Fatalf("%s authorization changed the response: status=%d body=%s, want status=%d body=%s",
						credential, got.Code, got.Body.String(), reference.Code, reference.Body.String())
				}
				if got.Header().Get("Set-Cookie") != "" || got.Header().Get("WWW-Authenticate") != "" {
					t.Fatalf("%s authorization produced session or challenge headers: %v", credential, got.Header())
				}
			}
		})
	}
}

func ptr(value string) *string { return &value }
