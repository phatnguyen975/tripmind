//go:build integration

package placesintegration

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
)

const detailsPath = "paths/places/place.yaml"

// denyNetwork makes any HTTP request through the default transport fail and
// the test fail with it. The checks load only local files and call the
// router in process, so none is expected (T03.5-D).
func denyNetwork(t *testing.T) {
	t.Helper()
	var attempts atomic.Int32
	previous := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		attempts.Add(1)
		return nil, errors.New("external network call to " + request.URL.String())
	})
	t.Cleanup(func() {
		http.DefaultTransport = previous
		if n := attempts.Load(); n != 0 {
			t.Errorf("the check made %d external network calls", n)
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// detailsBody decodes a response body into a generic object.
func detailsBody(t *testing.T, raw string) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func object(value any) map[string]any { return value.(map[string]any) }

// TestEveryPlaceDetailsResponseConformsToThePinnedSchema covers T03.5-A.
func TestEveryPlaceDetailsResponseConformsToThePinnedSchema(t *testing.T) {
	denyNetwork(t)
	contracts := contractschema.New(t)
	store := newPlacesStore(t)
	base := store.seedHcmR1()

	checked := 0
	for _, place := range base.Places {
		documented(t, contracts, detailsPath, "200", store.getPlace(place.ID, ""))
		checked++
	}
	// The fixture places of the controlled release: options of every relation,
	// no options, an overnight period.
	release, effects, defaults := optionFixture(t, base)
	store.publishWithEffects(release, effects, defaults)
	for _, id := range []string{"p900", "p901", "p902"} {
		documented(t, contracts, detailsPath, "200", store.getPlace(id, ""))
		checked++
	}
	t.Logf("%d place details responses conform to the contract", checked)

	// A deliberately malformed response fails the same check. p002 has
	// images, options, several sources and hours.
	store.activate(releaseVersion1)
	valid := store.getPlace("p002", "").Body.String()
	check := contracts.Response(t, detailsPath, "200")
	if err := contracts.Validate(t, check, []byte(valid)); err != nil {
		t.Fatalf("the unmodified p002 response must conform: %v", err)
	}
	first := func(list any) map[string]any { return object(list.([]any)[0]) }
	repeat := func(list any, n int) []any {
		items := list.([]any)
		out := make([]any, 0, n)
		for len(out) < n {
			out = append(out, items[0])
		}
		return out
	}
	for name, mutate := range map[string]func(b map[string]any){
		"no release":            func(b map[string]any) { delete(b, "release") },
		"no weeklyHours":        func(b map[string]any) { delete(b, "weeklyHours") },
		"no images":             func(b map[string]any) { delete(b, "images") },
		"no pricedOptions":      func(b map[string]any) { delete(b, "pricedOptions") },
		"no sources":            func(b map[string]any) { delete(b, "sources") },
		"no checkedOn":          func(b map[string]any) { delete(b, "checkedOn") },
		"no openingHoursNote":   func(b map[string]any) { delete(b, "openingHoursNote") },
		"no location":           func(b map[string]any) { delete(b, "location") },
		"extra member":          func(b map[string]any) { b["email"] = "member@example.test" },
		"extra location member": func(b map[string]any) { object(b["location"])["altitude"] = 3 },
		"extra image member":    func(b map[string]any) { first(b["images"])["width"] = 10 },
		"extra option member":   func(b map[string]any) { first(b["pricedOptions"])["stock"] = 1 },
		"extra source member":   func(b map[string]any) { first(b["sources"])["note"] = "x" },
		"place id pattern":      func(b map[string]any) { b["id"] = "P-001" },
		"type code pattern":     func(b map[string]any) { object(b["type"])["code"] = "Museum" },
		"price level range":     func(b map[string]any) { b["priceLevel"] = 5 },
		"negative visit price":  func(b map[string]any) { b["listedVisitPriceVnd"] = -1 },
		"fractional price":      func(b map[string]any) { b["listedVisitPriceVnd"] = 1.5 },
		"empty description":     func(b map[string]any) { b["description"] = "" },
		"empty address":         func(b map[string]any) { b["address"] = "" },
		"latitude range":        func(b map[string]any) { object(b["location"])["latitude"] = 91 },
		"longitude range":       func(b map[string]any) { object(b["location"])["longitude"] = -181 },
		"precision value":       func(b map[string]any) { object(b["location"])["precision"] = "building" },
		"missing weekday":       func(b map[string]any) { delete(object(b["weeklyHours"]), "sun") },
		"extra weekday":         func(b map[string]any) { object(b["weeklyHours"])["xyz"] = []any{} },
		"weekday not a list":    func(b map[string]any) { object(b["weeklyHours"])["mon"] = nil },
		"period time format": func(b map[string]any) {
			object(b["weeklyHours"])["mon"] = []any{map[string]any{"opens": "8:00", "closes": "17:00"}}
		},
		"period extra member": func(b map[string]any) {
			object(b["weeklyHours"])["mon"] = []any{map[string]any{"opens": "08:00", "closes": "17:00", "open": true}}
		},
		"too many images":       func(b map[string]any) { b["images"] = repeat(b["images"], 21) },
		"image url":             func(b map[string]any) { first(b["images"])["url"] = "not a url" },
		"image no author":       func(b map[string]any) { delete(first(b["images"]), "author") },
		"too many options":      func(b map[string]any) { b["pricedOptions"] = repeat(b["pricedOptions"], 201) },
		"option kind":           func(b map[string]any) { first(b["pricedOptions"])["kind"] = "gift" },
		"option relation":       func(b map[string]any) { first(b["pricedOptions"])["visitChargeRelation"] = "covered" },
		"option negative price": func(b map[string]any) { first(b["pricedOptions"])["priceVnd"] = -5 },
		"option empty id":       func(b map[string]any) { first(b["pricedOptions"])["id"] = "" },
		"empty sources":         func(b map[string]any) { b["sources"] = []any{} },
		"too many sources":      func(b map[string]any) { b["sources"] = repeat(b["sources"], 21) },
		"source url":            func(b map[string]any) { first(b["sources"])["url"] = "not a url" },
		"duplicate topics":      func(b map[string]any) { first(b["sources"])["covers"] = []any{"address", "address"} },
		"no topics":             func(b map[string]any) { first(b["sources"])["covers"] = []any{} },
		"checkedOn format":      func(b map[string]any) { b["checkedOn"] = "24/11/2026" },
		"checkedOn not a date":  func(b map[string]any) { b["checkedOn"] = "2026-13-45" },
	} {
		body := detailsBody(t, valid)
		mutate(body)
		raw, _ := json.Marshal(body)
		if err := contracts.Validate(t, check, raw); err == nil {
			t.Errorf("a response with %s passed the contract check: %s", name, raw[:min(len(raw), 200)])
		}
	}
}

// TestPlaceDetailsProblemsConformToTheirSchemas covers T03.5-B.
func TestPlaceDetailsProblemsConformToTheirSchemas(t *testing.T) {
	denyNetwork(t)
	contracts := contractschema.New(t)
	store := newPlacesStore(t)

	// 503 places-unavailable: no release has been published, for a place that
	// exists elsewhere and for an identifier no place can have.
	for _, id := range []string{"p002", "p999", "%00", "a%2Fb", "p002%2F", "%2F"} {
		response := store.getPlace(id, "")
		documented(t, contracts, detailsPath, "503", response)
		if !strings.Contains(response.Body.String(), "places-unavailable") {
			t.Fatalf("GET /places/%s without a release: want places-unavailable, got %s", id, response.Body.String())
		}
	}

	// 404 place-not-found: a place outside the active release and every
	// identifier that names no place.
	store.seedHcmR1()
	for _, id := range []string{"p999", "%00", "a%00b", "%FF", strings.Repeat("a", 65), "%20%20%20", "a%2Fb", "p002%2F", "%2F"} {
		response := store.getPlace(id, "")
		documented(t, contracts, detailsPath, "404", response)
		if !strings.Contains(response.Body.String(), "place-not-found") {
			t.Fatalf("GET /places/%s: want place-not-found, got %s", id, response.Body.String())
		}
	}

	// The problem check also rejects a malformed problem.
	for name, malformed := range map[string]string{
		"no title":      `{"type":"urn:tripmind:problem:place-not-found","status":404,"detail":"x"}`,
		"no type":       `{"title":"Place not found","status":404,"detail":"x"}`,
		"status string": `{"type":"urn:tripmind:problem:place-not-found","title":"x","status":"404","detail":"x"}`,
	} {
		if err := contracts.Validate(t, contracts.Response(t, detailsPath, "404"), []byte(malformed)); err == nil {
			t.Errorf("a 404 problem with %s passed the contract check", name)
		}
	}
}

// TestCredentialsNeverChangePlaceDetails covers T03.5-C. p079 answers every
// credential the way it answers none, and exposes no account data.
func TestCredentialsNeverChangePlaceDetails(t *testing.T) {
	denyNetwork(t)
	store := newPlacesStore(t)
	store.seedHcmR1()
	fixture := newCredentialFixture(t, store)
	targets := []string{"/places/p079"}

	assertCredentialsIgnored(t, fixture.router, fixture.cases, fixture.secrets, targets)
	assertCredentialsIgnored(t, productionHandler(t, store), fixture.cases, fixture.secrets, targets)
}

// TestPlaceDetailsCarryTheTypicalDurationInTheContractShape covers
// FEAT-004-T03.1-AC-02: the responses for p001 and p015 conform to the pinned
// place details schema and carry typicalDurationMin.
func TestPlaceDetailsCarryTheTypicalDurationInTheContractShape(t *testing.T) {
	denyNetwork(t)
	contracts := contractschema.New(t)
	store := newPlacesStore(t)
	store.seedHcmR1()

	for id, want := range map[string]float64{"p001": 120, "p015": 30} {
		response := store.getPlace(id, "")
		documented(t, contracts, detailsPath, "200", response)
		got, present := detailsBody(t, response.Body.String())["typicalDurationMin"]
		if !present || got != want {
			t.Errorf("%s typicalDurationMin = %v (present=%t), want %v", id, got, present, want)
		}
	}
}
