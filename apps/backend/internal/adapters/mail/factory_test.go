package mail

import (
	"net/http"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

func TestDeliveryFactory(t *testing.T) {
	for _, provider := range []string{"", "mailpit", "gmail", "other"} {
		t.Run(provider, func(t *testing.T) {
			values := map[string]string{
				"EMAIL_PROVIDER":       provider,
				"MAILPIT_SMTP_ADDR":    "127.0.0.1:1025",
				"GOOGLE_CLIENT_ID":     "synthetic-client",
				"GOOGLE_CLIENT_SECRET": "synthetic-secret",
				"GMAIL_REFRESH_TOKEN":  "synthetic-refresh",
				"GMAIL_USER":           "sender@example.test",
				"EMAIL_FROM":           "TripMind <sender@example.test>",
			}
			delivery, err := NewDelivery(config.Settings(func(k string) string { return values[k] }), "https://tripmind.example", &http.Client{})
			switch provider {
			case "":
				if delivery != nil || err != nil {
					t.Fatal("disabled delivery was enabled")
				}
			case "other":
				if delivery != nil || err == nil {
					t.Fatal("invalid provider accepted")
				}
			default:
				if delivery == nil || delivery.send == nil || err != nil {
					t.Fatal("valid configuration did not produce a sender")
				}
			}
		})
	}
}
