package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleCheckedOptionPriceValidation(t *testing.T) {
	mux := http.NewServeMux()
	registerPlanningControlRoutes(mux, nil, &openMeteoGate{})

	cases := []struct {
		name string
		body string
	}{
		{name: "invalid json", body: "{"},
		{name: "missing placeId", body: `{"optionId":"opt1","priceVnd":50000}`},
		{name: "missing optionId", body: `{"placeId":"p013","priceVnd":50000}`},
		{name: "negative price", body: `{"placeId":"p013","optionId":"opt1","priceVnd":-1}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/planning/checked-option-price", bytes.NewBufferString(tc.body))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for %s, got %d", tc.name, rec.Code)
			}
		})
	}
}
