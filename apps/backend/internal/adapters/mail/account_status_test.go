package mail

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

func TestResendSendAccountSuspendedAndReactivated(t *testing.T) {
	t.Parallel()

	var payloads []struct {
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		Text    string   `json:"text"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var p struct {
			To      []string `json:"to"`
			Subject string   `json:"subject"`
			Text    string   `json:"text"`
		}
		_ = json.Unmarshal(body, &p)
		payloads = append(payloads, p)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"email_123"}`))
	}))
	defer server.Close()

	sender := Resend{
		Client:   server.Client(),
		Endpoint: server.URL,
		APIKey:   "test-key",
		From:     "TripMind <no-reply@tripmind.example>",
	}

	if err := sender.SendAccountSuspended(context.Background(), "linh@example.com", "Linh Tran", "Repeated spam\nreports"); err != nil {
		t.Fatalf("SendAccountSuspended error = %v", err)
	}
	note := "Appeal approved"
	if err := sender.SendAccountReactivated(context.Background(), "linh@example.com", "Linh Tran", &note); err != nil {
		t.Fatalf("SendAccountReactivated error = %v", err)
	}
	if err := sender.SendAccountReactivated(context.Background(), "linh@example.com", "Linh Tran", nil); err != nil {
		t.Fatalf("SendAccountReactivated(nil) error = %v", err)
	}

	if len(payloads) != 3 {
		t.Fatalf("expected 3 payloads, got %d", len(payloads))
	}
	if !strings.Contains(payloads[0].Text, "Repeated spam reports") {
		t.Fatalf("expected sanitized reason in suspension email, got %q", payloads[0].Text)
	}
	if !strings.Contains(payloads[1].Text, "Appeal approved") {
		t.Fatalf("expected note in reactivation email, got %q", payloads[1].Text)
	}
	if strings.Contains(payloads[2].Text, "Note:") {
		t.Fatalf("did not expect Note: when reason is nil, got %q", payloads[2].Text)
	}
}

func TestNewAccountStatusDelivery(t *testing.T) {
	t.Parallel()

	values := map[string]string{
		"EMAIL_PROVIDER":    "mailpit",
		"EMAIL_FROM":        "no-reply@tripmind.example",
		"MAILPIT_SMTP_ADDR": "127.0.0.1:1025",
	}
	sender, err := NewAccountStatusDelivery(config.Settings(func(k string) string { return values[k] }), nil)
	if err != nil {
		t.Fatalf("NewAccountStatusDelivery error = %v", err)
	}
	if sender == nil {
		t.Fatal("expected non-nil sender")
	}
}
