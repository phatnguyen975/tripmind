package mail

import (
	"context"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type Mailpit struct{ Address, From, WebOrigin string }

func (m Mailpit) SendBusinessInvitation(ctx context.Context, recipient, displayName, rawToken string, _ time.Time) error {
	link := strings.TrimRight(m.WebOrigin, "/") + "/business-invitations/activate?token=" + rawToken
	return m.send(ctx, recipient, "Activate your TripMind business account", "Activate "+displayName+" on TripMind: "+link)
}

func (m Mailpit) SendActivation(ctx context.Context, recipient, code string) error {
	return m.send(ctx, recipient, "TripMind verification code", "Your TripMind verification code is: "+code)
}

func (m Mailpit) SendPasswordRecovery(ctx context.Context, recipient, link string) error {
	return m.send(ctx, recipient, "Reset your TripMind password", "To reset your TripMind password, open this link: "+link)
}

func (m Mailpit) send(ctx context.Context, recipient, subject, body string) error {
	if strings.ContainsAny(m.From+recipient+subject+body, "\r\n") {
		return ErrDeliveryUnavailable
	}
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return ErrDeliveryUnavailable
	}
	to, err := mail.ParseAddress(recipient)
	if err != nil || to.Address != recipient {
		return ErrDeliveryUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", m.Address)
	if err != nil {
		return ErrDeliveryUnavailable
	}
	defer func() { _ = conn.Close() }()
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return ErrDeliveryUnavailable
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	host, _, err := net.SplitHostPort(m.Address)
	if err != nil {
		return ErrDeliveryUnavailable
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return ErrDeliveryUnavailable
	}
	defer func() { _ = client.Close() }()
	if client.Mail(from.Address) != nil || client.Rcpt(to.Address) != nil {
		return ErrDeliveryUnavailable
	}
	w, err := client.Data()
	if err != nil {
		return ErrDeliveryUnavailable
	}
	_, err = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", from.String(), to.String(), subject, body)
	if err != nil {
		_ = w.Close()
		return ErrDeliveryUnavailable
	}
	if w.Close() != nil {
		return ErrDeliveryUnavailable
	}
	// DATA acknowledgement is authoritative; QUIT is best effort after acceptance.
	_ = client.Quit()
	return nil
}
