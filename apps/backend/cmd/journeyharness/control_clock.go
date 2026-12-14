package main

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// harnessClock provides a thread-safe, offset-based clock for journey tests so
// the isolated backend can cross Asia/Ho_Chi_Minh day boundaries on demand.
type harnessClock struct {
	mu     sync.RWMutex
	offset time.Duration
}

func newHarnessClock() *harnessClock {
	return &harnessClock{}
}

func (c *harnessClock) Now() time.Time {
	c.mu.RLock()
	offset := c.offset
	c.mu.RUnlock()
	return time.Now().UTC().Add(offset)
}

func (c *harnessClock) Set(target time.Time) {
	c.mu.Lock()
	c.offset = target.UTC().Sub(time.Now().UTC())
	c.mu.Unlock()
}

func (c *harnessClock) Advance(delta time.Duration) {
	c.mu.Lock()
	c.offset += delta
	c.mu.Unlock()
}

func (c *harnessClock) Reset() {
	c.mu.Lock()
	c.offset = 0
	c.mu.Unlock()
}

func registerClockRoutes(mux *http.ServeMux, clock *harnessClock) {
	mux.HandleFunc("POST /agent/clock", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Now            string `json:"now"`
			AdvanceSeconds int64  `json:"advanceSeconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid clock request body", http.StatusBadRequest)
			return
		}
		switch {
		case req.Now != "":
			target, err := time.Parse(time.RFC3339Nano, req.Now)
			if err != nil {
				http.Error(w, "invalid RFC3339 timestamp", http.StatusBadRequest)
				return
			}
			clock.Set(target)
		case req.AdvanceSeconds != 0:
			clock.Advance(time.Duration(req.AdvanceSeconds) * time.Second)
		default:
			http.Error(w, "specify now or advanceSeconds", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"now": clock.Now().UTC().Format(time.RFC3339Nano),
		})
	})
	mux.HandleFunc("POST /agent/clock/reset", func(w http.ResponseWriter, _ *http.Request) {
		clock.Reset()
		writeJSON(w, http.StatusOK, map[string]string{
			"now": clock.Now().UTC().Format(time.RFC3339Nano),
		})
	})
}
