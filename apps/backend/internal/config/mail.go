package config

import (
	"errors"
	"net"
	"net/mail"
	"strconv"
	"strings"
)

type MailConfig struct{ Provider, From, SMTPAddress, APIKey string }

func (get Settings) Mail() (MailConfig, error) {
	provider := get("EMAIL_PROVIDER")
	if provider == "" {
		return MailConfig{}, nil
	}
	from := get("EMAIL_FROM")
	if strings.ContainsAny(from, "\r\n") {
		return MailConfig{}, errors.New("EMAIL_FROM must be a valid sender address")
	}
	if _, err := mail.ParseAddress(from); err != nil {
		return MailConfig{}, errors.New("EMAIL_FROM must be a valid sender address")
	}
	switch provider {
	case "mailpit":
		address := get("MAILPIT_SMTP_ADDR")
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return MailConfig{}, errors.New("MAILPIT_SMTP_ADDR must be a loopback host and port")
		}
		n, err := strconv.Atoi(port)
		ip := net.ParseIP(host)
		if err != nil || n < 1 || n > 65535 || (host != "localhost" && (ip == nil || !ip.IsLoopback())) {
			return MailConfig{}, errors.New("MAILPIT_SMTP_ADDR must be a loopback host and port")
		}
		return MailConfig{Provider: provider, From: from, SMTPAddress: address}, nil
	case "resend":
		key := get("RESEND_API_KEY")
		if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") {
			return MailConfig{}, errors.New("RESEND_API_KEY is required")
		}
		return MailConfig{Provider: provider, From: from, APIKey: key}, nil
	default:
		return MailConfig{}, errors.New("EMAIL_PROVIDER must be mailpit or resend")
	}
}
