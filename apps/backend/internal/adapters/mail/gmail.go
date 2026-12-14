package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

const (
	googleTokenEndpoint = "https://oauth2.googleapis.com/token"
	gmailSendEndpoint   = "https://gmail.googleapis.com/gmail/v1/users/me/messages/send"
)

type gmail struct {
	client                               *http.Client
	from                                 string
	tokenEndpoint, sendEndpoint          string
	clientID, clientSecret, refreshToken string

	tokenMu   sync.Mutex
	token     string
	expiresAt time.Time
}

func newGmail(settings config.MailConfig, client *http.Client) *gmail {
	if client == nil {
		client = http.DefaultClient
	}
	httpClient := *client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &gmail{
		client: &httpClient, from: settings.From,
		tokenEndpoint: googleTokenEndpoint, sendEndpoint: gmailSendEndpoint,
		clientID: settings.GmailClientID, clientSecret: settings.GmailClientSecret,
		refreshToken: settings.GmailRefreshToken,
	}
}

func (g *gmail) send(ctx context.Context, recipient, subject, body string) error {
	if strings.ContainsAny(g.from+recipient+subject, "\r\n") {
		return ErrDeliveryUnavailable
	}
	from, err := mail.ParseAddress(g.from)
	if err != nil {
		return ErrDeliveryUnavailable
	}
	to, err := mail.ParseAddress(recipient)
	if err != nil || to.Address != recipient {
		return ErrDeliveryUnavailable
	}
	var message bytes.Buffer
	fmt.Fprintf(&message, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n", from, to, subject, time.Now().UTC().Format(time.RFC1123Z))
	message.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	encoder := quotedprintable.NewWriter(&message)
	_, _ = encoder.Write([]byte(body))
	_ = encoder.Close()
	payload, err := json.Marshal(struct {
		Raw string `json:"raw"`
	}{Raw: base64.RawURLEncoding.EncodeToString(message.Bytes())})
	if err != nil {
		return ErrDeliveryUnavailable
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	token, err := g.accessToken(ctx)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, g.sendEndpoint, bytes.NewReader(payload))
	if err != nil {
		return ErrDeliveryUnavailable
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	var result struct {
		ID string `json:"id"`
	}
	status, err := g.post(request, &result)
	if status == http.StatusUnauthorized {
		// A later attempt can refresh a rejected token. This send is performed once.
		g.tokenMu.Lock()
		if g.token == token {
			g.token = ""
		}
		g.tokenMu.Unlock()
	}
	if err != nil || result.ID == "" {
		return ErrDeliveryUnavailable
	}
	return nil
}

func (g *gmail) accessToken(ctx context.Context) (string, error) {
	g.tokenMu.Lock()
	defer g.tokenMu.Unlock()
	if ctx.Err() != nil {
		return "", ErrDeliveryUnavailable
	}
	if g.token != "" && time.Until(g.expiresAt) > 30*time.Second {
		return g.token, nil
	}
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {g.clientID},
		"client_secret": {g.clientSecret},
		"refresh_token": {g.refreshToken},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, g.tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", ErrDeliveryUnavailable
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var result struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	_, err = g.post(request, &result)
	if err != nil || strings.TrimSpace(result.AccessToken) == "" ||
		strings.ContainsAny(result.AccessToken, "\r\n") || result.ExpiresIn <= 0 {
		return "", ErrDeliveryUnavailable
	}
	g.token = result.AccessToken
	g.expiresAt = time.Now().Add(time.Duration(result.ExpiresIn) * time.Second)
	return g.token, nil
}

func (g *gmail) post(request *http.Request, result any) (int, error) {
	response, err := g.client.Do(request)
	if err != nil {
		return 0, ErrDeliveryUnavailable
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return response.StatusCode, ErrDeliveryUnavailable
	}
	const maxResponseBytes = 8192
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil || len(data) > maxResponseBytes || json.Unmarshal(data, result) != nil {
		return response.StatusCode, ErrDeliveryUnavailable
	}
	return response.StatusCode, nil
}
