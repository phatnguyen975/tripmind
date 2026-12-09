package main

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// openMeteoHost is the only host the gate may fail.
	openMeteoHost = "api.open-meteo.com"
	// forecastCacheLifetime mirrors how long the product's Open-Meteo client
	// reuses a successful forecast of one cell.
	forecastCacheLifetime = 60 * time.Minute

	outcomeForwarded = "forwarded"
	outcomeOutage    = "outage"
)

// errSimulatedOutage is what the product's Open-Meteo client sees while the
// outage is on. It is an immediate failure, not a timeout, so an outage
// scenario costs no waiting.
var errSimulatedOutage = errors.New("journey harness: simulated Open-Meteo outage")

// forecastRequest is one request to the Open-Meteo host that the gate saw.
type forecastRequest struct {
	Scheme    string `json:"scheme"`
	Host      string `json:"host"`
	Latitude  string `json:"latitude"`
	Longitude string `json:"longitude"`
	// Outcome is "forwarded" for a request sent on to the provider and
	// "outage" for one the simulated outage failed.
	Outcome string `json:"outcome"`
	// Status is the provider's HTTP status, or 0 when the request never got
	// an answer.
	Status int       `json:"status"`
	At     time.Time `json:"at"`
}

// openMeteoGate is a harness-only transport. It stands in for the process
// default transport, so the product's Open-Meteo client, which sets none,
// goes through it without any change to product code. It forwards everything
// to the real transport, except that while the outage is on it fails requests
// to the Open-Meteo host, and no other host. It records each Open-Meteo
// request so a journey can tell which forecast cells the product may have
// cached and that an outage was actually observed.
type openMeteoGate struct {
	next http.RoundTripper
	now  func() time.Time

	mu       sync.Mutex
	outage   bool
	requests []forecastRequest
}

func newOpenMeteoGate(next http.RoundTripper, now func() time.Time) *openMeteoGate {
	return &openMeteoGate{next: next, now: now}
}

// SetOutage switches the simulated outage on or off.
func (g *openMeteoGate) SetOutage(on bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.outage = on
}

// Outage reports whether the simulated outage is on.
func (g *openMeteoGate) Outage() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.outage
}

// Requests returns the Open-Meteo requests seen so far, in order.
func (g *openMeteoGate) Requests() []forecastRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.requests)
}

// CachedCells returns the 0.1° cells, as "latitude,longitude", for which a
// successful forecast was retrieved within the cache lifetime. The product's
// client may still serve these from memory, so an outage does not reach them.
// A scenario that needs the outage to be observed picks a place in another
// cell.
func (g *openMeteoGate) CachedCells() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	cells := []string{}
	for _, r := range g.requests {
		if r.Outcome != outcomeForwarded || r.Status != http.StatusOK || now.Sub(r.At) >= forecastCacheLifetime {
			continue
		}
		cell := r.Latitude + "," + r.Longitude
		if !slices.Contains(cells, cell) {
			cells = append(cells, cell)
		}
	}
	slices.Sort(cells)
	return cells
}

// RoundTrip implements http.RoundTripper.
func (g *openMeteoGate) RoundTrip(req *http.Request) (*http.Response, error) {
	if !strings.EqualFold(req.URL.Hostname(), openMeteoHost) {
		return g.next.RoundTrip(req)
	}
	record := forecastRequest{
		Scheme:    req.URL.Scheme,
		Host:      strings.ToLower(req.URL.Hostname()),
		Latitude:  req.URL.Query().Get("latitude"),
		Longitude: req.URL.Query().Get("longitude"),
		At:        g.now(),
	}
	if g.Outage() {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		record.Outcome = outcomeOutage
		g.record(record)
		return nil, errSimulatedOutage
	}
	record.Outcome = outcomeForwarded
	resp, err := g.next.RoundTrip(req)
	if resp != nil {
		record.Status = resp.StatusCode
	}
	g.record(record)
	return resp, err
}

func (g *openMeteoGate) record(r forecastRequest) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests = append(g.requests, r)
}
