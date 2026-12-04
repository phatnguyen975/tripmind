package mail

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestResendSendsActivation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer synthetic-key" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected HTTP request")
		}
		var message struct {
			From    string   `json:"from"`
			To      []string `json:"to"`
			Text    string   `json:"text"`
			Subject string   `json:"subject"`
		}
		if json.NewDecoder(r.Body).Decode(&message) != nil || message.From != "sender@example.test" || len(message.To) != 1 || message.To[0] != "member@example.test" || !strings.Contains(message.Text, "012345") || message.Subject == "" {
			t.Error("incorrect delivery payload")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"synthetic-id"}`))
	}))
	defer server.Close()
	sender := Resend{Client: server.Client(), Endpoint: server.URL, APIKey: "synthetic-key", From: "sender@example.test"}
	if err := sender.SendActivation(t.Context(), "member@example.test", "012345"); err != nil {
		t.Fatal("provider acceptance was not acknowledged")
	}
}

func TestResendSendsPasswordRecoveryLink(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message struct {
			To      []string `json:"to"`
			Subject string   `json:"subject"`
			Text    string   `json:"text"`
		}
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&message) != nil ||
			len(message.To) != 1 || message.To[0] != "member@example.test" ||
			message.Subject != "Reset your TripMind password" ||
			!strings.Contains(message.Text, "https://tripmind.example/reset-password?token=synthetic-token") {
			t.Errorf("unexpected recovery message: %#v", message)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"synthetic-id"}`))
	}))
	defer server.Close()
	sender := Resend{Client: server.Client(), Endpoint: server.URL, APIKey: "synthetic-key", From: "sender@example.test"}
	if err := sender.SendPasswordRecovery(t.Context(), "member@example.test", "https://tripmind.example/reset-password?token=synthetic-token"); err != nil {
		t.Fatal("provider acceptance was not acknowledged")
	}
}

func TestResendHandlesFailuresWithoutDisclosingDetails(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"rejected", 429, `{"error":"synthetic-key member@example.test 012345"}`},
		{"malformed", 200, `not-json`},
		{"missing-id", 200, `{}`},
		{"oversized", 200, strings.Repeat("x", 4097)},
		{"redirect", 302, ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if tc.status == 302 {
					w.Header().Set("Location", "/again")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			sender := Resend{Client: server.Client(), Endpoint: server.URL, APIKey: "synthetic-key", From: "sender@example.test"}
			err := sender.SendActivation(t.Context(), "member@example.test", "012345")
			if err == nil || strings.Contains(err.Error(), "synthetic-key") || strings.Contains(err.Error(), "member@example.test") || strings.Contains(err.Error(), "012345") {
				t.Fatal("expected safe delivery failure")
			}
			if calls != 1 {
				t.Fatal("request retried or redirected")
			}
		})
	}
}

func TestResendHonorsCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	sender := Resend{Client: server.Client(), Endpoint: server.URL, APIKey: "synthetic-key", From: "sender@example.test"}
	if err := sender.SendActivation(ctx, "member@example.test", "012345"); err == nil {
		t.Fatal("canceled send succeeded")
	}
}
