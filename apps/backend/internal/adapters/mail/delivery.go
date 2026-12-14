package mail

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrDeliveryUnavailable = errors.New("email delivery unavailable")

// Delivery renders account messages independently of the configured transport.
type Delivery struct {
	webOrigin string
	send      func(context.Context, string, string, string) error
}

func (m *Delivery) SendBusinessInvitation(ctx context.Context, recipient, displayName, rawToken string, _ time.Time) error {
	link := strings.TrimRight(m.webOrigin, "/") + "/business-invitations/activate?token=" + rawToken
	return m.send(ctx, recipient, "Activate your TripMind business account", "Activate "+displayName+" on TripMind: "+link)
}

func (m *Delivery) SendActivation(ctx context.Context, recipient, code string) error {
	return m.send(ctx, recipient, "TripMind verification code", "Your TripMind verification code is: "+code)
}

func (m *Delivery) SendPasswordRecovery(ctx context.Context, recipient, link string) error {
	return m.send(ctx, recipient, "Reset your TripMind password", "To reset your TripMind password, open this link: "+link)
}

func (m *Delivery) SendAccountSuspended(ctx context.Context, recipient, displayName, reason string) error {
	body := "Hello " + sanitizeMailText(displayName) + ", your TripMind account has been suspended. Reason: " + sanitizeMailText(reason)
	return m.send(ctx, recipient, "Your TripMind account has been suspended", body)
}

func (m *Delivery) SendAccountReactivated(ctx context.Context, recipient, displayName string, reason *string) error {
	body := "Hello " + sanitizeMailText(displayName) + ", your TripMind account access has been restored."
	if reason != nil && strings.TrimSpace(*reason) != "" {
		body += " Note: " + sanitizeMailText(*reason)
	}
	return m.send(ctx, recipient, "Your TripMind account has been reactivated", body)
}

func sanitizeMailText(value string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(value))
}
