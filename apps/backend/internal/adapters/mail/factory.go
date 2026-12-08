package mail

import (
	"net/http"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

const resendEndpoint = "https://api.resend.com/emails"

// NewActivationDelivery validates configuration before constructing a sender.
// An unset provider keeps registration delivery disabled.
func NewActivationDelivery(get config.Settings, client *http.Client) (accounts.ActivationDelivery, error) {
	settings, err := get.Mail()
	if err != nil {
		return nil, err
	}
	switch settings.Provider {
	case "":
		return nil, nil
	case "mailpit":
		return Mailpit{Address: settings.SMTPAddress, From: settings.From}, nil
	case "resend":
		if client == nil {
			client = http.DefaultClient
		}
		return Resend{Client: client, Endpoint: resendEndpoint, APIKey: settings.APIKey, From: settings.From}, nil
	default:
		return nil, ErrDeliveryUnavailable
	}
}

// NewPasswordRecoveryDelivery validates configuration before constructing a sender.
func NewPasswordRecoveryDelivery(get config.Settings, client *http.Client) (accounts.PasswordRecoveryDelivery, error) {
	settings, err := get.Mail()
	if err != nil {
		return nil, err
	}
	switch settings.Provider {
	case "":
		return nil, nil
	case "mailpit":
		return Mailpit{Address: settings.SMTPAddress, From: settings.From}, nil
	case "resend":
		if client == nil {
			client = http.DefaultClient
		}
		return Resend{Client: client, Endpoint: resendEndpoint, APIKey: settings.APIKey, From: settings.From}, nil
	default:
		return nil, ErrDeliveryUnavailable
	}
}

// NewBusinessInvitationDelivery validates configuration before constructing a business invitation sender.
func NewBusinessInvitationDelivery(get config.Settings, webOrigin string, client *http.Client) (accounts.BusinessInvitationDelivery, error) {
	settings, err := get.Mail()
	if err != nil {
		return nil, err
	}
	switch settings.Provider {
	case "":
		return nil, nil
	case "mailpit":
		return Mailpit{Address: settings.SMTPAddress, From: settings.From, WebOrigin: webOrigin}, nil
	case "resend":
		if client == nil {
			client = http.DefaultClient
		}
		return Resend{Client: client, Endpoint: resendEndpoint, APIKey: settings.APIKey, From: settings.From, WebOrigin: webOrigin}, nil
	default:
		return nil, ErrDeliveryUnavailable
	}
}

// NewAccountStatusDelivery validates configuration before constructing an account status notification sender.
func NewAccountStatusDelivery(get config.Settings, client *http.Client) (accounts.AccountStatusDelivery, error) {
	settings, err := get.Mail()
	if err != nil {
		return nil, err
	}
	switch settings.Provider {
	case "":
		return nil, nil
	case "mailpit":
		return Mailpit{Address: settings.SMTPAddress, From: settings.From}, nil
	case "resend":
		if client == nil {
			client = http.DefaultClient
		}
		return Resend{Client: client, Endpoint: resendEndpoint, APIKey: settings.APIKey, From: settings.From}, nil
	default:
		return nil, ErrDeliveryUnavailable
	}
}
