// Package weather retrieves hourly rain forecasts from Open-Meteo and maps
// them to local civil dates and clock hours.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Provider names the forecast source in recorded evidence.
const Provider = "open-meteo"

// ErrUnavailable wraps every failure to obtain a forecast. A caller treats it
// as no forecast for the requested cell.
var ErrUnavailable = errors.New("the forecast is unavailable")

// Hour identifies one local clock hour.
type Hour struct {
	// Date is the civil date of the hour as YYYY-MM-DD.
	Date string
	// Hour is the clock hour that starts the hour, from 0 to 23.
	Hour int
}

// Forecast is the hourly rain forecast of one 0.1° cell.
type Forecast struct {
	Provider string
	// RequestedLatitude and RequestedLongitude are the coordinates sent to the
	// provider, rounded to the nearest 0.1°.
	RequestedLatitude, RequestedLongitude float64
	// GridLatitude and GridLongitude are the coordinates the provider
	// returned for its grid cell.
	GridLatitude, GridLongitude float64
	// RetrievedAt is when the forecast was retrieved.
	RetrievedAt time.Time
	// RainPercent is the probability of rain, in percent, of each clock hour
	// the provider has a value for. A missing hour has no entry.
	RainPercent map[Hour]int
}

const (
	// cacheLifetime is how long a successful result of one cell is reused.
	cacheLifetime = 60 * time.Minute
	// forecastDays covers the seven days after the evaluation instant.
	forecastDays = 8
	// requestTimeout bounds one request of the default HTTP client.
	requestTimeout = 5 * time.Second
	// maxResponseBytes bounds a response body. A forecast of eight days of
	// hourly values is under 10 KiB.
	maxResponseBytes = 256 << 10
	// stampLayout is the provider's local time format.
	stampLayout = "2006-01-02T15:04"
)

// Config holds the injectable parts of a Client.
type Config struct {
	// BaseURL is the provider's base URL, without a trailing path.
	BaseURL string
	// HTTP is the client used for requests. Nil selects a client with a
	// five-second timeout. A supplied client needs its own timeout, because
	// nothing else bounds a shared request.
	HTTP *http.Client
	// Now supplies the retrieval time and the cache clock. Nil selects the
	// system clock.
	Now func() time.Time
}

// cell is a 0.1° cell, in tenths of a degree.
type cell struct{ lat, lon int }

// entry is the state of one cell: its cached forecast and the request in
// flight, if any. The Client's mutex guards it.
type entry struct {
	forecast Forecast
	stored   bool
	inFlight *flight
}

// flight is one request shared by the callers of a cell. forecast and err are
// set before done is closed.
type flight struct {
	done     chan struct{}
	forecast Forecast
	err      error
}

// Client retrieves and caches Open-Meteo forecasts. It is safe for concurrent
// use.
type Client struct {
	baseURL string
	http    *http.Client
	now     func() time.Time

	mu    sync.Mutex
	cells map[cell]*entry
}

// NewClient returns a Client for the configuration.
func NewClient(cfg Config) *Client {
	c := &Client{baseURL: strings.TrimRight(cfg.BaseURL, "/"), http: cfg.HTTP, now: cfg.Now, cells: map[cell]*entry{}}
	if c.http == nil {
		c.http = &http.Client{Timeout: requestTimeout}
	}
	if c.now == nil {
		c.now = time.Now
	}
	return c
}

// Forecast returns the forecast of the 0.1° cell that contains the coordinate.
// A successful result is reused for 60 minutes from its retrieval. Concurrent
// callers of a cell share one request, and each waits for it only until its own
// context ends. A failure is never cached and wraps ErrUnavailable.
func (c *Client) Forecast(ctx context.Context, latitude, longitude float64) (Forecast, error) {
	key := cell{lat: tenths(latitude), lon: tenths(longitude)}
	cached, shared, err := c.cachedOrShared(ctx, key)
	if err != nil {
		return Forecast{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if shared == nil {
		return cached, nil
	}
	select {
	case <-ctx.Done():
		return Forecast{}, fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
	case <-shared.done:
	}
	if shared.err != nil {
		return Forecast{}, fmt.Errorf("%w: %w", ErrUnavailable, shared.err)
	}
	return cloneForecast(shared.forecast), nil
}

// cachedOrShared returns the cached forecast of the cell while it is fresh.
// Otherwise it returns the cell's request in flight, starting one if there is
// none. It starts none for a context that has already ended.
func (c *Client) cachedOrShared(ctx context.Context, key cell) (Forecast, *flight, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.cells[key]
	if !ok {
		e = &entry{}
		c.cells[key] = e
	}
	if e.stored && c.now().Sub(e.forecast.RetrievedAt) < cacheLifetime {
		return cloneForecast(e.forecast), nil, nil
	}
	if e.inFlight == nil {
		if err := ctx.Err(); err != nil {
			return Forecast{}, nil, err
		}
		e.inFlight = &flight{done: make(chan struct{})}
		// The request outlives the caller that starts it, so that caller's
		// cancellation does not fail the others.
		go c.retrieveShared(context.WithoutCancel(ctx), key, e, e.inFlight)
	}
	return Forecast{}, e.inFlight, nil
}

// retrieveShared makes the request of a flight, caches a success and wakes the
// waiters.
func (c *Client) retrieveShared(ctx context.Context, key cell, e *entry, f *flight) {
	f.forecast, f.err = c.retrieve(ctx, key)
	c.mu.Lock()
	if f.err == nil {
		e.forecast, e.stored = f.forecast, true
	}
	e.inFlight = nil
	c.mu.Unlock()
	close(f.done)
}

// tenths rounds a coordinate to the nearest tenth of a degree.
func tenths(degrees float64) int { return int(math.Round(degrees * 10)) }

// degrees formats tenths of a degree with one decimal and no negative zero.
func degrees(tenths int) string { return strconv.FormatFloat(float64(tenths)/10, 'f', 1, 64) }

func cloneForecast(f Forecast) Forecast {
	f.RainPercent = maps.Clone(f.RainPercent)
	return f
}

// response is the part of the provider's body the adapter reads.
type response struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Hourly    *struct {
		Time                     []string   `json:"time"`
		PrecipitationProbability []*float64 `json:"precipitation_probability"`
	} `json:"hourly"`
}

func (c *Client) retrieve(ctx context.Context, key cell) (Forecast, error) {
	query := url.Values{
		"latitude":      {degrees(key.lat)},
		"longitude":     {degrees(key.lon)},
		"hourly":        {"precipitation_probability"},
		"timezone":      {"Asia/Ho_Chi_Minh"},
		"forecast_days": {strconv.Itoa(forecastDays)},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/forecast?"+query.Encode(), nil)
	if err != nil {
		return Forecast{}, fmt.Errorf("build forecast request: %w", err)
	}
	reply, err := c.http.Do(request)
	if err != nil {
		return Forecast{}, fmt.Errorf("request forecast: %w", err)
	}
	defer func() { _ = reply.Body.Close() }()
	if reply.StatusCode != http.StatusOK {
		return Forecast{}, fmt.Errorf("forecast provider answered status %d", reply.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(reply.Body, maxResponseBytes+1))
	if err != nil {
		return Forecast{}, fmt.Errorf("read forecast: %w", err)
	}
	if len(raw) > maxResponseBytes {
		return Forecast{}, fmt.Errorf("forecast body is over %d bytes", maxResponseBytes)
	}
	hours, gridLat, gridLon, err := decode(raw)
	if err != nil {
		return Forecast{}, err
	}
	return Forecast{
		Provider:          Provider,
		RequestedLatitude: float64(key.lat) / 10, RequestedLongitude: float64(key.lon) / 10,
		GridLatitude: gridLat, GridLongitude: gridLon,
		RetrievedAt: c.now(),
		RainPercent: hours,
	}, nil
}

// decode maps the provider's hourly values to local clock hours. A value
// stamped HH:00 is the probability of the preceding hour, so it belongs to
// the clock hour that starts one hour earlier. A null value is a missing
// hour.
func decode(raw []byte) (hours map[Hour]int, gridLat, gridLon float64, err error) {
	var body response
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, 0, 0, fmt.Errorf("decode forecast: %w", err)
	}
	if body.Hourly == nil || body.Latitude == nil || body.Longitude == nil {
		return nil, 0, 0, errors.New("forecast has no hourly values or grid coordinates")
	}
	if len(body.Hourly.Time) != len(body.Hourly.PrecipitationProbability) {
		return nil, 0, 0, errors.New("forecast times and values differ in length")
	}
	hours = make(map[Hour]int, len(body.Hourly.Time))
	for i, stamp := range body.Hourly.Time {
		at, err := time.Parse(stampLayout, stamp)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("forecast time %q: %w", stamp, err)
		}
		value := body.Hourly.PrecipitationProbability[i]
		if value == nil {
			continue
		}
		if math.IsNaN(*value) || *value < 0 || *value > 100 {
			return nil, 0, 0, fmt.Errorf("forecast probability %v is not a percentage", *value)
		}
		start := at.Add(-time.Hour)
		hours[Hour{Date: start.Format(time.DateOnly), Hour: start.Hour()}] = int(math.Round(*value))
	}
	return hours, *body.Latitude, *body.Longitude, nil
}
