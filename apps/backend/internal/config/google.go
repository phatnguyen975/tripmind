package config

import (
	"errors"
	"net"
	"net/url"
	"strings"
	"unicode/utf8"
)

// GoogleSettings is the configured Google Identity Services boundary.
type GoogleSettings struct {
	ClientID string
	JWKSURL  string
}

const (
	defaultGoogleJWKSURL = "https://www.googleapis.com/oauth2/v3/certs"
	googleClientIDMax    = 256
)

// Google validates the Google client boundary. The client ID is required when
// account sessions are enabled; the certificate endpoint defaults to Google's
// published certificates and may only use plain HTTP on a loopback host for
// controlled tests.
func (get Settings) Google() (GoogleSettings, error) {
	clientID := strings.TrimSpace(get("GOOGLE_CLIENT_ID"))
	if clientID == "" || utf8.RuneCountInString(clientID) > googleClientIDMax ||
		strings.ContainsAny(clientID, "\r\n\t ") {
		return GoogleSettings{}, errors.New("GOOGLE_CLIENT_ID is required when account sessions are enabled")
	}

	raw := strings.TrimSpace(get("GOOGLE_JWKS_URL"))
	if raw == "" {
		raw = defaultGoogleJWKSURL
	}
	endpoint, err := url.Parse(raw)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil {
		return GoogleSettings{}, errors.New("GOOGLE_JWKS_URL must be an HTTP or HTTPS endpoint")
	}
	switch endpoint.Scheme {
	case "https":
	case "http":
		if !loopbackHost(endpoint.Hostname()) {
			return GoogleSettings{}, errors.New("GOOGLE_JWKS_URL must use HTTPS unless it targets a loopback host")
		}
	default:
		return GoogleSettings{}, errors.New("GOOGLE_JWKS_URL must be an HTTP or HTTPS endpoint")
	}
	return GoogleSettings{ClientID: clientID, JWKSURL: raw}, nil
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
