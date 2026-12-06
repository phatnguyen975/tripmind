package main

import (
	"encoding/json"
	"net/http"
	"strconv"
)

func registerSystemControlRoutes(mux *http.ServeMux, logs *logBuffer) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	// GET /logs returns the captured log, or only what was written after the
	// byte offset in ?since. X-Log-Offset gives the end for the next cursor.
	mux.HandleFunc("GET /logs", func(w http.ResponseWriter, r *http.Request) {
		since := 0
		if raw := r.URL.Query().Get("since"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				http.Error(w, "since must be a non-negative byte offset", http.StatusBadRequest)
				return
			}
			since = n
		}
		text := logs.String()
		since = min(since, len(text))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Log-Offset", strconv.Itoa(len(text)))
		_, _ = w.Write([]byte(text[since:]))
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
