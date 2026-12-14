package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/quotedprintable"
	"net/http"
	"net/http/httptest"
	netmail "net/mail"
	"path"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

func testGmail(t *testing.T, handler http.HandlerFunc) *gmail {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	sender := newGmail(config.MailConfig{
		From: "TripMind <sender@example.test>", GmailClientID: "synthetic-client",
		GmailClientSecret: "synthetic-secret", GmailRefreshToken: "synthetic-refresh",
	}, server.Client())
	sender.tokenEndpoint = server.URL + "/token"
	sender.sendEndpoint = server.URL + "/gmail/v1/users/me/messages/send"
	return sender
}

const syntheticAccessToken = `{"access_token":"synthetic-access","expires_in":3600,"token_type":"Bearer"}`

func TestGmailSendsAccountMessages(t *testing.T) {
	type received struct{ from, to, subject, body string }
	messages := make(chan received, 6)
	var refreshes atomic.Int32
	sender := testGmail(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			refreshes.Add(1)
			if r.Method != http.MethodPost || r.ParseForm() != nil ||
				r.PostForm.Get("grant_type") != "refresh_token" ||
				r.PostForm.Get("client_id") != "synthetic-client" ||
				r.PostForm.Get("client_secret") != "synthetic-secret" ||
				r.PostForm.Get("refresh_token") != "synthetic-refresh" {
				t.Error("unexpected token request")
			}
			_, _ = io.WriteString(w, syntheticAccessToken)
		case "/gmail/v1/users/me/messages/send":
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer synthetic-access" ||
				r.Header.Get("Content-Type") != "application/json" {
				t.Error("unexpected send request")
			}
			var payload struct{ Raw string }
			if json.NewDecoder(r.Body).Decode(&payload) != nil {
				t.Error("invalid send payload")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			raw, err := base64.RawURLEncoding.DecodeString(payload.Raw)
			if err != nil {
				t.Error("invalid base64url MIME message")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			message, err := netmail.ReadMessage(bytes.NewReader(raw))
			if err != nil {
				t.Error("invalid MIME message")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
			if err != nil || message.Header.Get("Content-Transfer-Encoding") != "quoted-printable" {
				t.Error("invalid MIME transfer encoding")
			}
			messages <- received{message.Header.Get("From"), message.Header.Get("To"), message.Header.Get("Subject"), string(body)}
			_, _ = io.WriteString(w, `{"id":"synthetic-message"}`)
		default:
			t.Error("unexpected endpoint")
			w.WriteHeader(http.StatusNotFound)
		}
	})
	delivery := Delivery{webOrigin: "https://tripmind.example/", send: sender.send}
	ctx := t.Context()
	const recipient = "member@example.test"
	note := "Khiếu nại đã được duyệt"
	for _, tc := range []struct {
		subject, text string
		send          func() error
	}{
		{"TripMind verification code", "012345", func() error { return delivery.SendActivation(ctx, recipient, "012345") }},
		{"Reset your TripMind password", "https://tripmind.example/reset-password?token=synthetic", func() error {
			return delivery.SendPasswordRecovery(ctx, recipient, "https://tripmind.example/reset-password?token=synthetic")
		}},
		{"Activate your TripMind business account", "https://tripmind.example/business-invitations/activate?token=synthetic", func() error {
			return delivery.SendBusinessInvitation(ctx, recipient, "Cửa hàng", "synthetic", time.Time{})
		}},
		{"Your TripMind account has been suspended", "Repeated reports", func() error {
			return delivery.SendAccountSuspended(ctx, recipient, "Linh", "Repeated\nreports")
		}},
		{"Your TripMind account has been reactivated", "Note: " + note, func() error {
			return delivery.SendAccountReactivated(ctx, recipient, "Linh", &note)
		}},
		{"Your TripMind account has been reactivated", "access has been restored.", func() error {
			return delivery.SendAccountReactivated(ctx, recipient, "Linh", nil)
		}},
	} {
		if err := tc.send(); err != nil {
			t.Fatalf("%s: %v", tc.subject, err)
		}
		message := <-messages
		if message.from != `"TripMind" <sender@example.test>` || message.to != "<"+recipient+">" ||
			message.subject != tc.subject || !strings.Contains(message.body, tc.text) {
			t.Errorf("unexpected MIME message: %+v", message)
		}
		if tc.text == "access has been restored." && strings.Contains(message.body, "Note:") {
			t.Error("reactivation without a reason included a note")
		}
	}
	if refreshes.Load() != 1 {
		t.Fatal("expected one token exchange for all messages")
	}
}

func TestGmailDeliveryFailuresAreSafeAndNotRetried(t *testing.T) {
	for _, tc := range []struct {
		name       string
		tokenError bool
		status     int
		body       string
	}{
		{"invalid grant", true, 400, `{"error":"invalid_grant synthetic-refresh"}`},
		{"missing access token", true, 200, `{}`},
		{"token redirect", true, 307, ""},
		{"send denied", false, 403, `{"error":"member@example.test 012345"}`},
		{"send throttled", false, 429, `{}`},
		{"send redirect", false, 307, ""},
		{"malformed response", false, 200, "invalid JSON"},
		{"oversized response", false, 200, strings.Repeat("x", 8193)},
		{"missing message ID", false, 200, `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			sender := testGmail(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if path.Base(r.URL.Path) == "token" && !tc.tokenError {
					_, _ = io.WriteString(w, syntheticAccessToken)
					return
				}
				if tc.status == http.StatusTemporaryRedirect {
					w.Header().Set("Location", "/unexpected")
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			if err := sender.send(t.Context(), "member@example.test", "Code", "012345"); !errors.Is(err, ErrDeliveryUnavailable) {
				t.Fatal("expected a safe delivery failure")
			}
			want := int32(2)
			if tc.tokenError {
				want = 1
			}
			if calls.Load() != want {
				t.Fatal("request followed a redirect or retried")
			}
		})
	}
}

func TestGmailRefreshesRejectedAccessTokenOnNextSend(t *testing.T) {
	var refreshes, sends atomic.Int32
	sender := testGmail(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			refreshes.Add(1)
			_, _ = io.WriteString(w, syntheticAccessToken)
			return
		}
		if sends.Add(1) == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"id":"synthetic-message"}`)
	})
	if err := sender.send(t.Context(), "member@example.test", "Code", "012345"); !errors.Is(err, ErrDeliveryUnavailable) {
		t.Fatal("expected the rejected send to fail")
	}
	if err := sender.send(t.Context(), "member@example.test", "Code", "012345"); err != nil {
		t.Fatal(err)
	}
	if refreshes.Load() != 2 || sends.Load() != 2 {
		t.Fatal("the next send did not refresh the rejected token")
	}
}

func TestGmailRejectsInvalidRecipientAndCanceledContext(t *testing.T) {
	sender := testGmail(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid or canceled delivery reached the network")
		w.WriteHeader(http.StatusBadRequest)
	})
	if err := sender.send(t.Context(), "member@example.test\r\nBcc: other@example.test", "Code", "012345"); !errors.Is(err, ErrDeliveryUnavailable) {
		t.Fatal("invalid recipient accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := sender.send(ctx, "member@example.test", "Code", "012345"); !errors.Is(err, ErrDeliveryUnavailable) {
		t.Fatal("canceled delivery accepted")
	}
}
