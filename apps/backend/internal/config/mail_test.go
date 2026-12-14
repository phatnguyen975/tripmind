package config

import (
	"strings"
	"testing"
)

func TestMailConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, provider, from, smtp string
		valid                      bool
	}{
		{"disabled", "", "", "", true},
		{"mailpit", "mailpit", "TripMind <sender@example.test>", "127.0.0.1:1025", true},
		{"missing sender", "mailpit", "", "127.0.0.1:1025", false},
		{"missing smtp", "mailpit", "sender@example.test", "", false},
		{"remote smtp", "mailpit", "sender@example.test", "example.test:1025", false},
		{"invalid provider", "other", "sender@example.test", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{"EMAIL_PROVIDER": tc.provider, "EMAIL_FROM": tc.from, "MAILPIT_SMTP_ADDR": tc.smtp}
			got, err := Settings(func(key string) string { return values[key] }).Mail()
			if tc.valid && (err != nil || got.Provider != tc.provider) {
				t.Fatalf("valid mail configuration rejected: %v", err)
			}
			if !tc.valid && (err == nil || got.Provider != "") {
				t.Fatal("invalid mail configuration accepted")
			}
		})
	}
}

func TestGmailConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, key, value, wantFrom, wantError string
	}{
		{name: "default sender", wantFrom: "sender@example.test"},
		{name: "named sender", key: "EMAIL_FROM", value: "TripMind <sender@example.test>", wantFrom: "TripMind <sender@example.test>"},
		{name: "other sender", key: "EMAIL_FROM", value: "other@example.test", wantError: "EMAIL_FROM"},
		{name: "header injection", key: "EMAIL_FROM", value: "sender@example.test\r\nBcc: other@example.test", wantError: "EMAIL_FROM"},
		{name: "missing user", key: "GMAIL_USER", wantError: "GMAIL_USER"},
		{name: "invalid user", key: "GMAIL_USER", value: "TripMind <sender@example.test>", wantError: "GMAIL_USER"},
		{name: "missing client ID", key: "GOOGLE_CLIENT_ID", wantError: "GOOGLE_CLIENT_ID"},
		{name: "missing secret", key: "GOOGLE_CLIENT_SECRET", wantError: "GOOGLE_CLIENT_SECRET"},
		{name: "invalid token", key: "GMAIL_REFRESH_TOKEN", value: "synthetic-refresh\r\n", wantError: "GMAIL_REFRESH_TOKEN"},
		{name: "missing token", key: "GMAIL_REFRESH_TOKEN", wantError: "GMAIL_REFRESH_TOKEN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{
				"EMAIL_PROVIDER":       "gmail",
				"GMAIL_USER":           "sender@example.test",
				"GOOGLE_CLIENT_ID":     "synthetic-client",
				"GOOGLE_CLIENT_SECRET": "synthetic-secret",
				"GMAIL_REFRESH_TOKEN":  "synthetic-refresh",
			}
			if tc.key != "" {
				values[tc.key] = tc.value
			}
			got, err := Settings(func(key string) string { return values[key] }).Mail()
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) || strings.Contains(err.Error(), "synthetic-") {
					t.Fatalf("expected a safe configuration error for %s", tc.wantError)
				}
				return
			}
			if err != nil || got.Provider != "gmail" || got.From != tc.wantFrom ||
				got.GmailClientID != "synthetic-client" || got.GmailClientSecret != "synthetic-secret" ||
				got.GmailRefreshToken != "synthetic-refresh" {
				t.Fatal("unexpected Gmail configuration")
			}
		})
	}
}
