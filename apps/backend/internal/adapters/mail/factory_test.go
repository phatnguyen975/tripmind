package mail

import (
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

func TestActivationDeliveryFactory(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values map[string]string
		want   string
		fail   bool
	}{
		{"disabled", nil, "", false},
		{"mailpit", map[string]string{"EMAIL_PROVIDER": "mailpit", "EMAIL_FROM": "sender@example.test", "MAILPIT_SMTP_ADDR": "127.0.0.1:1025"}, "mailpit", false},
		{"resend", map[string]string{"EMAIL_PROVIDER": "resend", "EMAIL_FROM": "sender@example.test", "RESEND_API_KEY": "synthetic-key"}, "resend", false},
		{"bad", map[string]string{"EMAIL_PROVIDER": "resend"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			delivery, err := NewActivationDelivery(config.Settings(func(k string) string { return tc.values[k] }), nil)
			if tc.fail {
				if err == nil || delivery != nil {
					t.Fatal("invalid configuration accepted")
				}
				return
			}
			if err != nil {
				t.Fatal("valid configuration rejected")
			}
			switch tc.want {
			case "":
				if delivery != nil {
					t.Fatal("disabled sender was enabled")
				}
			case "mailpit":
				if _, ok := delivery.(Mailpit); !ok {
					t.Fatal("incorrect sender")
				}
			case "resend":
				if _, ok := delivery.(Resend); !ok {
					t.Fatal("incorrect sender")
				}
			}
		})
	}
}
