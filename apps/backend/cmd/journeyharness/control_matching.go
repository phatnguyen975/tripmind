package main

import (
	"encoding/json"
	"net/http"
)

func registerMatchingControlRoutes(mux *http.ServeMux, model *matchingModel) {
	mux.HandleFunc("GET /__control/matching/model", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, model.State())
	})

	mux.HandleFunc("POST /__control/matching/model", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Turns []scriptedTurn `json:"turns"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := model.Queue(body.Turns...); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, model.State())
	})

	mux.HandleFunc("POST /__control/matching/model/release", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Hold string `json:"hold"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Hold == "" {
			http.Error(w, "hold is required", http.StatusBadRequest)
			return
		}
		if !model.Release(body.Hold) {
			http.Error(w, "no held turn with that name", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, model.State())
	})

	mux.HandleFunc("POST /__control/matching/model/reset", func(w http.ResponseWriter, r *http.Request) {
		model.Reset()
		writeJSON(w, http.StatusOK, model.State())
	})
}
