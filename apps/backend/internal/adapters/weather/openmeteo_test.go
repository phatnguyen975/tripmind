package weather_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/weather"
)

// p015's coordinates: its 0.1° cell is 10.8, 106.7.
const p015Lat, p015Lon = 10.779722, 106.699167

// fakeClock is a controlled clock.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)}
}

// forecastServer is a controlled forecast server. It records every request
// and answers with its current handler.
type forecastServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	respond  http.HandlerFunc
}

func newForecastServer(t *testing.T, respond http.HandlerFunc) *forecastServer {
	t.Helper()
	s := &forecastServer{respond: respond}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r)
		respond := s.respond
		s.mu.Unlock()
		respond(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *forecastServer) set(respond http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.respond = respond
}

func (s *forecastServer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

func (s *forecastServer) last() *http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[len(s.requests)-1]
}

// body writes a provider response with the given grid coordinates, hourly
// stamps and values. A value of "null" is a missing hour.
func body(gridLat, gridLon float64, stamps []string, values []string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		times := `"` + strings.Join(stamps, `","`) + `"`
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"latitude":%v,"longitude":%v,"timezone":"Asia/Ho_Chi_Minh","hourly":{"time":[%s],"precipitation_probability":[%s]}}`,
			gridLat, gridLon, times, strings.Join(values, ","))
	}
}

func okBody() http.HandlerFunc {
	return body(10.78, 106.7, []string{"2026-12-12T15:00", "2026-12-13T00:00", "2026-12-12T16:00"}, []string{"70", "20", "null"})
}

func newClient(t *testing.T, server *forecastServer, clock *fakeClock) *weather.Client {
	t.Helper()
	return weather.NewClient(weather.Config{BaseURL: server.URL, HTTP: server.Client(), Now: clock.Now})
}

// FEAT-004-T03.2-AC-01: the request follows the approved shape and the values
// map to the preceding clock hour.
func TestForecastRequestsTheApprovedCellAndMapsPrecedingHours(t *testing.T) {
	server := newForecastServer(t, okBody())
	clock := newClock()

	got, err := newClient(t, server, clock).Forecast(context.Background(), p015Lat, p015Lon)
	if err != nil {
		t.Fatal(err)
	}

	request := server.last()
	query := request.URL.Query()
	if request.Method != http.MethodGet || request.URL.Path != "/v1/forecast" {
		t.Errorf("request = %s %s, want GET /v1/forecast", request.Method, request.URL.Path)
	}
	for key, want := range map[string]string{
		"latitude": "10.8", "longitude": "106.7", "hourly": "precipitation_probability",
		"timezone": "Asia/Ho_Chi_Minh", "forecast_days": "8",
	} {
		if values := query[key]; len(values) != 1 || values[0] != want {
			t.Errorf("query %s = %v, want %q", key, values, want)
		}
	}
	if len(query) != 5 {
		t.Errorf("query = %v, want exactly the five approved parameters", query)
	}

	want := weather.Forecast{
		Provider:          "open-meteo",
		RequestedLatitude: 10.8, RequestedLongitude: 106.7,
		GridLatitude: 10.78, GridLongitude: 106.7,
		RetrievedAt: clock.Now(),
		RainPercent: map[weather.Hour]int{
			{Date: "2026-12-12", Hour: 14}: 70, // stamped 15:00 covers the preceding hour
			{Date: "2026-12-12", Hour: 23}: 20, // stamped 00:00 of the next date is hour 23
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("forecast = %+v, want %+v", got, want)
	}
	if _, present := got.RainPercent[weather.Hour{Date: "2026-12-12", Hour: 15}]; present {
		t.Error("a null value must leave its hour missing")
	}
}

// FEAT-004-T03.2-AC-01: a forecast cannot be changed through a value the
// caller received.
func TestForecastResultsDoNotShareTheCachedHours(t *testing.T) {
	server := newForecastServer(t, okBody())
	client := newClient(t, server, newClock())

	first, err := client.Forecast(context.Background(), p015Lat, p015Lon)
	if err != nil {
		t.Fatal(err)
	}
	first.RainPercent[weather.Hour{Date: "2026-12-12", Hour: 14}] = 0
	second, err := client.Forecast(context.Background(), p015Lat, p015Lon)
	if err != nil {
		t.Fatal(err)
	}
	if got := second.RainPercent[weather.Hour{Date: "2026-12-12", Hour: 14}]; got != 70 {
		t.Errorf("cached hour = %d after a caller changed its copy, want 70", got)
	}
}

// FEAT-004-T03.2-AC-02: the cache is per 0.1° cell and lasts 60 minutes.
func TestForecastIsCachedPerCellForSixtyMinutes(t *testing.T) {
	server := newForecastServer(t, okBody())
	clock := newClock()
	client := newClient(t, server, clock)
	ctx := context.Background()

	if _, err := client.Forecast(ctx, 10.779722, 106.699167); err != nil {
		t.Fatal(err)
	}
	clock.Advance(59*time.Minute + 59*time.Second)
	// 10.75 and 106.65 round to the same 10.8, 106.7 cell.
	again, err := client.Forecast(ctx, 10.7501, 106.6501)
	if err != nil {
		t.Fatal(err)
	}
	if n := server.count(); n != 1 {
		t.Fatalf("requests = %d after two coordinates of one cell within 60 minutes, want 1", n)
	}
	if want := time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC); !again.RetrievedAt.Equal(want) {
		t.Errorf("cached RetrievedAt = %v, want the first retrieval %v", again.RetrievedAt, want)
	}

	if _, err := client.Forecast(ctx, 10.7, 106.7); err != nil { // another cell
		t.Fatal(err)
	}
	if n := server.count(); n != 2 {
		t.Fatalf("requests = %d after a coordinate of another cell, want 2", n)
	}
	if got := server.last().URL.Query().Get("latitude"); got != "10.7" {
		t.Errorf("the other cell requested latitude %q, want 10.7", got)
	}

	clock.Advance(time.Second) // now exactly 60 minutes after the first retrieval
	renewed, err := client.Forecast(ctx, p015Lat, p015Lon)
	if err != nil {
		t.Fatal(err)
	}
	if n := server.count(); n != 3 {
		t.Fatalf("requests = %d at 60 minutes after retrieval, want a new request", n)
	}
	if !renewed.RetrievedAt.Equal(clock.Now()) {
		t.Errorf("renewed RetrievedAt = %v, want %v", renewed.RetrievedAt, clock.Now())
	}
}

// FEAT-004-T03.2-AC-02: concurrent callers of one cell share one request.
func TestForecastConcurrentCallersOfOneCellMakeOneRequest(t *testing.T) {
	var inFlight atomic.Int32
	release := make(chan struct{})
	server := newForecastServer(t, func(w http.ResponseWriter, r *http.Request) {
		inFlight.Add(1)
		<-release
		okBody()(w, r)
	})
	client := newClient(t, server, newClock())

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := client.Forecast(context.Background(), p015Lat, p015Lon)
			errs <- err
		}()
	}
	// Wait for the first request to arrive, then give the other callers time
	// to reach the client before the server answers. The wait is bounded so a
	// client that never sends a request fails instead of hanging.
	deadline := time.Now().Add(2 * time.Second)
	for inFlight.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := server.count(); n != 1 {
		t.Errorf("requests = %d for eight concurrent callers of one cell, want 1", n)
	}
}

// heldServer is a forecast server that keeps every request open until release
// is called, then answers with respond. arrived receives one signal per
// request.
func heldServer(t *testing.T, respond http.HandlerFunc) (server *forecastServer, arrived <-chan struct{}, release func()) {
	t.Helper()
	signals := make(chan struct{}, 16)
	held := make(chan struct{})
	release = sync.OnceFunc(func() { close(held) })
	server = newForecastServer(t, func(w http.ResponseWriter, r *http.Request) {
		signals <- struct{}{}
		select {
		case <-held:
			respond(w, r)
		case <-r.Context().Done():
		}
	})
	// Registered after the server, so it runs before Close waits for the
	// open requests.
	t.Cleanup(release)
	return server, signals, release
}

// result is what one caller of Forecast received.
type result struct {
	forecast weather.Forecast
	err      error
}

func call(ctx context.Context, client *weather.Client) <-chan result {
	done := make(chan result, 1)
	go func() {
		forecast, err := client.Forecast(ctx, p015Lat, p015Lon)
		done <- result{forecast, err}
	}()
	return done
}

// receive returns the next value, or fails the test after two seconds so that
// a stuck client does not hang the run.
func receive[T any](t *testing.T, values <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

// joinTime lets callers reach the client while the server still holds the
// shared request.
const joinTime = 100 * time.Millisecond

// FEAT-004-T04.1-AC-01: callers of one cell share one slow request.
func TestForecastCallersOfOneCellShareASlowRequest(t *testing.T) {
	server := newForecastServer(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(time.Second)
		okBody()(w, r)
	})
	client := newClient(t, server, newClock())

	// Five coordinates that all round to the 10.8, 106.7 cell.
	coordinates := [][2]float64{{p015Lat, p015Lon}, {10.7501, 106.6501}, {10.8, 106.7}, {10.8499, 106.7499}, {10.76, 106.74}}
	results := make(chan result, len(coordinates))
	for _, at := range coordinates {
		go func() {
			forecast, err := client.Forecast(context.Background(), at[0], at[1])
			results <- result{forecast, err}
		}()
	}

	first := receive(t, results, "the first caller")
	if first.err != nil {
		t.Fatal(first.err)
	}
	if first.forecast.RainPercent[weather.Hour{Date: "2026-12-12", Hour: 14}] != 70 {
		t.Errorf("forecast = %+v, want the server's hours", first.forecast)
	}
	for range len(coordinates) - 1 {
		next := receive(t, results, "another caller")
		if next.err != nil {
			t.Fatal(next.err)
		}
		if !reflect.DeepEqual(next.forecast, first.forecast) {
			t.Errorf("forecast = %+v, want the same as the first caller's %+v", next.forecast, first.forecast)
		}
	}
	if n := server.count(); n != 1 {
		t.Errorf("requests = %d for five concurrent callers of one cell, want 1", n)
	}
}

// FEAT-004-T04.1-AC-02: a caller waits for a shared request only until its own
// context ends.
func TestForecastWaiterReturnsAtItsOwnDeadline(t *testing.T) {
	server, arrived, release := heldServer(t, okBody())
	client := newClient(t, server, newClock())

	first := call(context.Background(), client)
	receive(t, arrived, "the shared request")

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	deadline, _ := ctx.Deadline()
	second := receive(t, call(ctx, client), "the second caller to return before the server answers")
	if late := time.Since(deadline); late > 200*time.Millisecond {
		t.Errorf("the second caller returned %v after its deadline, want within 200ms", late)
	}
	if !errors.Is(second.err, context.DeadlineExceeded) || !errors.Is(second.err, weather.ErrUnavailable) {
		t.Errorf("second error = %v, want context.DeadlineExceeded and weather.ErrUnavailable", second.err)
	}

	release()
	got := receive(t, first, "the first caller")
	if got.err != nil {
		t.Fatalf("the first caller failed: %v", got.err)
	}
	if got.forecast.RainPercent[weather.Hour{Date: "2026-12-12", Hour: 14}] != 70 {
		t.Errorf("first forecast = %+v, want the server's hours", got.forecast)
	}
}

// FEAT-004-T04.1-AC-03: the caller that started a shared request can leave
// without failing the others.
func TestForecastStarterCancellationDoesNotFailOtherWaiters(t *testing.T) {
	server, arrived, release := heldServer(t, okBody())
	client := newClient(t, server, newClock())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	starter := call(ctx, client)
	receive(t, arrived, "the shared request")
	other := call(context.Background(), client)
	time.Sleep(joinTime)

	cancel()
	left := receive(t, starter, "the cancelled caller")
	if !errors.Is(left.err, context.Canceled) {
		t.Errorf("starter error = %v, want context.Canceled", left.err)
	}

	release()
	got := receive(t, other, "the other caller")
	if got.err != nil {
		t.Fatalf("the other caller failed: %v", got.err)
	}
	if got.forecast.RainPercent[weather.Hour{Date: "2026-12-12", Hour: 14}] != 70 {
		t.Errorf("other forecast = %+v, want the server's hours", got.forecast)
	}
	if n := server.count(); n != 1 {
		t.Errorf("requests = %d, want the other caller to receive the shared request's result", n)
	}
}

// FEAT-004-T04.1-AC-03: a failed shared request fails every waiter and is not
// cached.
func TestForecastSharedFailureReachesEveryWaiterAndIsNotCached(t *testing.T) {
	server, arrived, release := heldServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	client := newClient(t, server, newClock())

	waiters := []<-chan result{call(context.Background(), client)}
	receive(t, arrived, "the shared request")
	for range 4 {
		waiters = append(waiters, call(context.Background(), client))
	}
	time.Sleep(joinTime)
	release()

	for _, waiter := range waiters {
		if got := receive(t, waiter, "a waiter"); !errors.Is(got.err, weather.ErrUnavailable) {
			t.Errorf("waiter error = %v, want weather.ErrUnavailable", got.err)
		}
	}
	if n := server.count(); n != 1 {
		t.Fatalf("requests = %d for five waiters of a failing request, want 1", n)
	}

	server.set(okBody())
	if _, err := client.Forecast(context.Background(), p015Lat, p015Lon); err != nil {
		t.Fatalf("the next call failed: %v", err)
	}
	if n := server.count(); n != 2 {
		t.Errorf("requests = %d after a failure, want the next call to make a new request", n)
	}
}

// FEAT-004-T03.2-AC-03: each failure is an error that is not cached.
func TestForecastFailuresReturnAnErrorAndAreNotCached(t *testing.T) {
	hang := make(chan struct{})
	t.Cleanup(func() { close(hang) })
	cases := map[string]http.HandlerFunc{
		"500 response": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
		"429 response": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		"slow response": func(_ http.ResponseWriter, r *http.Request) {
			select {
			case <-hang:
			case <-r.Context().Done():
			}
		},
		"malformed body": func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, `{"hourly":`) },
		"missing hourly": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, `{"latitude":10.8,"longitude":106.7}`)
		},
		"unequal lengths":   body(10.8, 106.7, []string{"2026-12-12T15:00", "2026-12-12T16:00"}, []string{"70"}),
		"bad timestamp":     body(10.8, 106.7, []string{"yesterday"}, []string{"70"}),
		"percent above 100": body(10.8, 106.7, []string{"2026-12-12T15:00"}, []string{"101"}),
		"body over the limit": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, `{"padding":"`, strings.Repeat("x", 2<<20), `"}`)
		},
	}
	for name, respond := range cases {
		t.Run(name, func(t *testing.T) {
			server := newForecastServer(t, respond)
			clock := newClock()
			httpClient := server.Client()
			httpClient.Timeout = 150 * time.Millisecond
			client := weather.NewClient(weather.Config{BaseURL: server.URL, HTTP: httpClient, Now: clock.Now})

			_, err := client.Forecast(context.Background(), p015Lat, p015Lon)
			if !errors.Is(err, weather.ErrUnavailable) {
				t.Fatalf("error = %v, want weather.ErrUnavailable", err)
			}
			if n := server.count(); n != 1 {
				t.Fatalf("requests = %d, want 1", n)
			}

			server.set(okBody())
			got, err := client.Forecast(context.Background(), p015Lat, p015Lon)
			if err != nil {
				t.Fatalf("the next request failed: %v", err)
			}
			if n := server.count(); n != 2 {
				t.Fatalf("requests = %d after a failure, want the next request to call the server again", n)
			}
			if got.RainPercent[weather.Hour{Date: "2026-12-12", Hour: 14}] != 70 {
				t.Errorf("forecast after recovery = %+v", got)
			}
		})
	}
}

// A cancelled caller gets an error without a request.
func TestForecastHonorsAnAlreadyCancelledContext(t *testing.T) {
	server := newForecastServer(t, okBody())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := newClient(t, server, newClock()).Forecast(ctx, p015Lat, p015Lon)
	if !errors.Is(err, weather.ErrUnavailable) {
		t.Fatalf("error = %v, want weather.ErrUnavailable", err)
	}
	if n := server.count(); n != 0 {
		t.Errorf("requests = %d, want none", n)
	}
}

// Rounding to 0.1° follows the nearest tenth and keeps negative zero out of
// the request.
func TestForecastRoundsCoordinatesToTheNearestTenth(t *testing.T) {
	for name, tc := range map[string]struct {
		lat, lon         float64
		wantLat, wantLon string
	}{
		"nearest tenth up":   {10.76, 106.74, "10.8", "106.7"},
		"nearest tenth down": {10.74, 106.76, "10.7", "106.8"},
		"near zero":          {-0.04, 0.04, "0.0", "0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			server := newForecastServer(t, okBody())
			if _, err := newClient(t, server, newClock()).Forecast(context.Background(), tc.lat, tc.lon); err != nil {
				t.Fatal(err)
			}
			query := server.last().URL.Query()
			if query.Get("latitude") != tc.wantLat || query.Get("longitude") != tc.wantLon {
				t.Errorf("requested %s,%s, want %s,%s", query.Get("latitude"), query.Get("longitude"), tc.wantLat, tc.wantLon)
			}
		})
	}
}
