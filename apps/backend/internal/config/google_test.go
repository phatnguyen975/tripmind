package config

import (
	"strings"
	"testing"
)

func TestGoogleSettings(t *testing.T) {
	for _, tc := range []struct {
		name, clientID, jwks, wantJWKS string
		valid                          bool
	}{
		{"default certificate endpoint", "client-id.apps.googleusercontent.com", "", defaultGoogleJWKSURL, true},
		{"explicit HTTPS certificate endpoint", "client-id.apps.googleusercontent.com", "https://example.test/certs", "https://example.test/certs", true},
		{"loopback HTTP certificate endpoint", "client-id.apps.googleusercontent.com", "http://127.0.0.1:8443/certs", "http://127.0.0.1:8443/certs", true},
		{"localhost certificate endpoint", "client-id.apps.googleusercontent.com", "http://localhost:8443/certs", "http://localhost:8443/certs", true},
		{"missing client ID", "", "", "", false},
		{"blank client ID", "   ", "", "", false},
		{"client ID control characters", "client\r\nid", "", "", false},
		{"remote HTTP certificate endpoint", "client-id.apps.googleusercontent.com", "http://example.test/certs", "", false},
		{"certificate endpoint with credentials", "client-id.apps.googleusercontent.com", "https://user:secret@example.test/certs", "", false},
		{"certificate endpoint without a host", "client-id.apps.googleusercontent.com", "https:///certs", "", false},
		{"unsupported certificate scheme", "client-id.apps.googleusercontent.com", "file:///certs", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{"GOOGLE_CLIENT_ID": tc.clientID, "GOOGLE_JWKS_URL": tc.jwks}
			get := Settings(func(name string) string { return values[name] })
			settings, err := get.Google()
			if tc.valid {
				if err != nil || settings.ClientID != strings.TrimSpace(tc.clientID) || settings.JWKSURL != tc.wantJWKS {
					t.Fatalf("valid Google settings rejected: %#v, %v", settings, err)
				}
				return
			}
			if err == nil || settings != (GoogleSettings{}) {
				t.Fatalf("invalid Google settings accepted: %#v, %v", settings, err)
			}
			if trimmed := strings.TrimSpace(tc.clientID); trimmed != "" && strings.Contains(err.Error(), trimmed) {
				t.Fatal("configuration error disclosed the client ID")
			}
			if tc.jwks != "" && strings.Contains(err.Error(), "secret") {
				t.Fatal("configuration error disclosed certificate credentials")
			}
		})
	}
}
