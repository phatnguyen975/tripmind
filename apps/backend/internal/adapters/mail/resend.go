package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

var ErrDeliveryUnavailable = errors.New("activation email delivery unavailable")

type Resend struct {
	Client                            *http.Client
	Endpoint, APIKey, From, WebOrigin string
}

func (r Resend) SendBusinessInvitation(ctx context.Context, recipient, displayName, rawToken string, _ time.Time) error {
	link := r.WebOrigin + "/business-invitations/activate?token=" + rawToken
	return r.send(ctx, recipient, "Activate your TripMind business account", "Activate "+displayName+" on TripMind: "+link)
}

func (r Resend) SendActivation(ctx context.Context, recipient, code string) error {
	return r.send(ctx, recipient, "TripMind verification code", "Your TripMind verification code is: "+code)
}

func (r Resend) SendPasswordRecovery(ctx context.Context, recipient, link string) error {
	return r.send(ctx, recipient, "Reset your TripMind password", "To reset your TripMind password, open this link: "+link)
}

func (r Resend) SendAccountSuspended(ctx context.Context, recipient, displayName, reason string) error {
	body := "Hello " + sanitizeMailText(displayName) + ", your TripMind account has been suspended. Reason: " + sanitizeMailText(reason)
	return r.send(ctx, recipient, "Your TripMind account has been suspended", body)
}

func (r Resend) SendAccountReactivated(ctx context.Context, recipient, displayName string, reason *string) error {
	body := "Hello " + sanitizeMailText(displayName) + ", your TripMind account access has been restored."
	if reason != nil && sanitizeMailText(*reason) != "" {
		body += " Note: " + sanitizeMailText(*reason)
	}
	return r.send(ctx, recipient, "Your TripMind account has been reactivated", body)
}

func (r Resend) send(ctx context.Context, recipient, subject, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	body, err := json.Marshal(struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		Text    string   `json:"text"`
	}{r.From, []string{recipient}, subject, text})
	if err != nil {
		return ErrDeliveryUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.Endpoint, bytes.NewReader(body))
	if err != nil {
		return ErrDeliveryUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")
	if r.Client == nil {
		return ErrDeliveryUnavailable
	}
	client := *r.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return ErrDeliveryUnavailable
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ErrDeliveryUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	if err != nil || len(data) > 4096 {
		return ErrDeliveryUnavailable
	}
	var result struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(data, &result) != nil || result.ID == "" {
		return ErrDeliveryUnavailable
	}
	return nil
}
