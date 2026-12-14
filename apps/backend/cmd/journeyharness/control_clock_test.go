package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestHarnessClockControl(t *testing.T) {
	clock := newHarnessClock()
	mux := http.NewServeMux()
	registerClockRoutes(mux, clock)

	// Set clock to 23:59:50 Asia/Ho_Chi_Minh (16:59:50Z).
	req := httptest.NewRequest(http.MethodPost, "/agent/clock", bytes.NewBufferString(`{"now":"2026-12-20T16:59:50Z"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /agent/clock status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	hcm := time.FixedZone("Asia/Ho_Chi_Minh", 7*60*60)
	beforeMidnight := clock.Now().In(hcm)
	if beforeMidnight.Format("2006-01-02") != "2026-12-20" {
		t.Fatalf("date before advance = %s, want 2026-12-20", beforeMidnight.Format("2006-01-02"))
	}

	// Advance 20 seconds across 17:00:00Z (00:00:00+07:00).
	req = httptest.NewRequest(http.MethodPost, "/agent/clock", bytes.NewBufferString(`{"advanceSeconds":20}`))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /agent/clock advance status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Now string `json:"now"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	afterMidnight := clock.Now().In(hcm)
	if afterMidnight.Format("2006-01-02") != "2026-12-21" {
		t.Fatalf("date after advance = %s, want 2026-12-21 (now=%s)", afterMidnight.Format("2006-01-02"), resp.Now)
	}

	// Reset clock.
	req = httptest.NewRequest(http.MethodPost, "/agent/clock/reset", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /agent/clock/reset status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if delta := time.Since(clock.Now()); delta < -2*time.Second || delta > 2*time.Second {
		t.Fatalf("reset clock delta = %v, want near 0", delta)
	}
}

func TestHarnessClockConcurrentAccess(t *testing.T) {
	clock := newHarnessClock()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if (i+j)%2 == 0 {
					clock.Advance(time.Second)
				} else {
					_ = clock.Now()
				}
			}
		}(i)
	}
	wg.Wait()
}
