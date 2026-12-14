package config

import (
	"errors"
	"net"
	"net/mail"
	"strconv"
	"strings"
)

type MailConfig struct {
	Provider, From, SMTPAddress                         string
	GmailClientID, GmailClientSecret, GmailRefreshToken string
}

func (get Settings) Mail() (MailConfig, error) {
	provider := get("EMAIL_PROVIDER")
	if provider == "" {
		return MailConfig{}, nil
	}
	from := get("EMAIL_FROM")
	var gmailUser string
	if provider == "gmail" {
		gmailUser = strings.TrimSpace(get("GMAIL_USER"))
		sender, err := mail.ParseAddress(gmailUser)
		if err != nil || sender.Address != gmailUser {
			return MailConfig{}, errors.New("GMAIL_USER must be a valid sender address")
		}
		if strings.TrimSpace(from) == "" {
			from = gmailUser
		}
	}
	if strings.ContainsAny(from, "\r\n") {
		return MailConfig{}, errors.New("EMAIL_FROM must be a valid sender address")
	}
	sender, err := mail.ParseAddress(from)
	if err != nil {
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
	case "gmail":
		if !strings.EqualFold(sender.Address, gmailUser) {
			return MailConfig{}, errors.New("EMAIL_FROM must use the GMAIL_USER address")
		}
		settings := MailConfig{Provider: provider, From: from}
		for _, credential := range []struct {
			name string
			dest *string
		}{
			{"GOOGLE_CLIENT_ID", &settings.GmailClientID},
			{"GOOGLE_CLIENT_SECRET", &settings.GmailClientSecret},
			{"GMAIL_REFRESH_TOKEN", &settings.GmailRefreshToken},
		} {
			value := get(credential.name)
			if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "\r\n") {
				return MailConfig{}, errors.New(credential.name + " is required for Gmail delivery")
			}
			*credential.dest = strings.TrimSpace(value)
		}
		return settings, nil
	default:
		return MailConfig{}, errors.New("EMAIL_PROVIDER must be mailpit or gmail")
	}
}
