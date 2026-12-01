package config

import (
	"strings"
	"testing"
)

func TestMailConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, provider, from, smtp, key string
		valid                           bool
	}{
		{"disabled", "", "", "", "", true},
		{"mailpit", "mailpit", "TripMind <sender@example.test>", "127.0.0.1:1025", "", true},
		{"resend", "resend", "sender@example.test", "", "synthetic-key", true},
		{"missing sender", "mailpit", "", "127.0.0.1:1025", "", false},
		{"invalid sender", "resend", "invalid", "", "synthetic-key", false},
		{"missing smtp", "mailpit", "sender@example.test", "", "", false},
		{"remote smtp", "mailpit", "sender@example.test", "example.test:1025", "", false},
		{"missing key", "resend", "sender@example.test", "", "", false},
		{"invalid provider", "other", "sender@example.test", "", "synthetic-key", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{"EMAIL_PROVIDER": tc.provider, "EMAIL_FROM": tc.from, "MAILPIT_SMTP_ADDR": tc.smtp, "RESEND_API_KEY": tc.key}
			got, err := Settings(func(key string) string { return values[key] }).Mail()
			if tc.valid && (err != nil || got.Provider != tc.provider) {
				t.Fatal("valid mail configuration rejected")
			}
			if !tc.valid && (err == nil || got.Provider != "") {
				t.Fatal("invalid mail configuration accepted")
			}
			if err != nil && tc.key != "" && strings.Contains(err.Error(), tc.key) {
				t.Fatal("configuration error exposed provider key")
			}
		})
	}
}
