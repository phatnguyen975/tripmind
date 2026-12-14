package mail

import (
	"net/http"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
)

// NewDelivery validates configuration and selects the transport for account mail.
// An unset provider disables delivery.
func NewDelivery(get config.Settings, webOrigin string, client *http.Client) (*Delivery, error) {
	settings, err := get.Mail()
	if err != nil {
		return nil, err
	}
	switch settings.Provider {
	case "":
		return nil, nil
	case "mailpit":
		sender := Mailpit{Address: settings.SMTPAddress, From: settings.From}
		return &Delivery{webOrigin: webOrigin, send: sender.send}, nil
	case "gmail":
		sender := newGmail(settings, client)
		return &Delivery{webOrigin: webOrigin, send: sender.send}, nil
	default:
		return nil, ErrDeliveryUnavailable
	}
}
