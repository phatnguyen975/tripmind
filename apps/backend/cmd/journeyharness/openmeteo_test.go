package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// recordingTransport answers every request with 200 and remembers the URLs it
// was asked for.
type recordingTransport struct{ urls []string }

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.urls = append(r.urls, req.URL.String())
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader("{}")),
		Header:     http.Header{},
		Request:    req,
	}, nil
}

func get(t *testing.T, transport http.RoundTripper, target string) (*http.Response, error) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.RequestURI = ""
	return transport.RoundTrip(req)
}

const forecastURL = "https://api.open-meteo.com/v1/forecast?latitude=10.8&longitude=106.7&hourly=precipitation_probability"

func TestOpenMeteoGateFailsOnlyTheOpenMeteoHostWhileTheOutageIsOn(t *testing.T) {
	next := &recordingTransport{}
	gate := newOpenMeteoGate(next, time.Now)

	if resp, err := get(t, gate, forecastURL); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("forecast request without an outage = %v, %v; want it forwarded", resp, err)
	}

	gate.SetOutage(true)
	if !gate.Outage() {
		t.Fatal("Outage() = false after SetOutage(true)")
	}
	forwardedBefore := len(next.urls)
	for _, target := range []string{forecastURL, "https://API.Open-Meteo.com/v1/forecast?latitude=10.7&longitude=106.7"} {
		if _, err := get(t, gate, target); err == nil {
			t.Errorf("request to %s succeeded during the outage, want a transport failure", target)
		}
	}
	if len(next.urls) != forwardedBefore {
		t.Errorf("the outage forwarded %d Open-Meteo requests, want none", len(next.urls)-forwardedBefore)
	}

	for _, target := range []string{
		"http://127.0.0.1:8080/health",
		"https://accounts.google.com/gsi/client",
		"https://api.open-meteo.com.example.test/v1/forecast",
		"https://archive-api.open-meteo.com/v1/archive",
	} {
		if resp, err := get(t, gate, target); err != nil || resp.StatusCode != http.StatusOK {
			t.Errorf("request to %s during the outage = %v, %v; want it forwarded", target, resp, err)
		}
	}

	gate.SetOutage(false)
	if resp, err := get(t, gate, forecastURL); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("forecast request after the outage = %v, %v; want it forwarded", resp, err)
	}
}

func TestOpenMeteoGateReportsTheSimulatedOutageAsATransportError(t *testing.T) {
	gate := newOpenMeteoGate(&recordingTransport{}, time.Now)
	gate.SetOutage(true)
	_, err := get(t, gate, forecastURL)
	if err == nil || !strings.Contains(err.Error(), "simulated Open-Meteo outage") {
		t.Fatalf("error = %v, want one that names the simulated Open-Meteo outage", err)
	}
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) && netErr.Timeout() {
		t.Fatal("the outage must fail at once, not as a timeout")
	}
}

func TestOpenMeteoGateRecordsOnlyOpenMeteoRequests(t *testing.T) {
	clock := time.Date(2026, time.December, 9, 10, 0, 0, 0, time.UTC)
	gate := newOpenMeteoGate(&recordingTransport{}, func() time.Time { return clock })

	if _, err := get(t, gate, "http://127.0.0.1:8080/health"); err != nil {
		t.Fatal(err)
	}
	if _, err := get(t, gate, forecastURL); err != nil {
		t.Fatal(err)
	}
	gate.SetOutage(true)
	clock = clock.Add(time.Minute)
	_, _ = get(t, gate, "https://api.open-meteo.com/v1/forecast?latitude=11.1&longitude=106.5")

	want := []forecastRequest{
		{Scheme: "https", Host: "api.open-meteo.com", Latitude: "10.8", Longitude: "106.7", Outcome: "forwarded", Status: 200, At: clock.Add(-time.Minute)},
		{Scheme: "https", Host: "api.open-meteo.com", Latitude: "11.1", Longitude: "106.5", Outcome: "outage", Status: 0, At: clock},
	}
	if got := gate.Requests(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Requests() = %#v\nwant %#v", got, want)
	}
}

func TestOpenMeteoGateListsTheCellsItsForwardedRequestsMayStillHaveCached(t *testing.T) {
	clock := time.Date(2026, time.December, 9, 10, 0, 0, 0, time.UTC)
	gate := newOpenMeteoGate(&recordingTransport{}, func() time.Time { return clock })

	_, _ = get(t, gate, "https://api.open-meteo.com/v1/forecast?latitude=10.8&longitude=106.7")
	clock = clock.Add(30 * time.Minute)
	_, _ = get(t, gate, "https://api.open-meteo.com/v1/forecast?latitude=10.7&longitude=106.7")
	gate.SetOutage(true)
	_, _ = get(t, gate, "https://api.open-meteo.com/v1/forecast?latitude=11.1&longitude=106.5")

	if got, want := gate.CachedCells(), []string{"10.7,106.7", "10.8,106.7"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("CachedCells() = %v, want %v: a failed request caches nothing", got, want)
	}

	// The product client reuses a forecast for 60 minutes from its retrieval.
	clock = clock.Add(31 * time.Minute)
	if got, want := gate.CachedCells(), []string{"10.7,106.7"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("CachedCells() after 61 minutes = %v, want %v", got, want)
	}
}

func TestOpenMeteoGateDoesNotCacheAForwardedFailure(t *testing.T) {
	gate := newOpenMeteoGate(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusTooManyRequests, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}, Request: req}, nil
	}), time.Now)

	if _, err := get(t, gate, forecastURL); err != nil {
		t.Fatal(err)
	}
	if got := gate.CachedCells(); len(got) != 0 {
		t.Fatalf("CachedCells() = %v after a 429, want none", got)
	}
	if got := gate.Requests(); len(got) != 1 || got[0].Outcome != "forwarded" || got[0].Status != http.StatusTooManyRequests {
		t.Fatalf("Requests() = %#v, want one forwarded request with status 429", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
