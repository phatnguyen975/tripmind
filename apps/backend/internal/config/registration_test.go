package config

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestRegistrationKeys(t *testing.T) {
	encode := func(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }
	for _, tc := range []struct {
		name, reference, digest, access string
		valid                           bool
	}{
		{"distinct", encode(1), encode(2), encode(3), true},
		{"no access token configuration", encode(1), encode(2), "", true},
		{"missing reference", "", encode(2), encode(3), false},
		{"missing digest", encode(1), "", encode(3), false},
		{"invalid base64", "secret-invalid", encode(2), encode(3), false},
		{"short", base64.StdEncoding.EncodeToString([]byte("short")), encode(2), encode(3), false},
		{"shared registration keys", encode(1), encode(1), encode(3), false},
		{"shared access signing key", encode(1), encode(2), encode(1), false},
		{"shared access digest key", encode(1), encode(2), encode(2), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{"REGISTRATION_REF_SIGNING_KEY": tc.reference, "ACTIVATION_CODE_DIGEST_KEY": tc.digest, "ACCESS_TOKEN_SIGNING_KEY": tc.access}
			get := Settings(func(name string) string { return values[name] })
			keys, err := get.RegistrationKeys()
			if tc.valid {
				if err != nil || !bytes.Equal(keys.ReferenceSigning, bytes.Repeat([]byte{1}, 32)) || !bytes.Equal(keys.CodeDigest, bytes.Repeat([]byte{2}, 32)) {
					t.Fatal("valid registration keys rejected")
				}
			} else {
				if err == nil || len(keys.ReferenceSigning) != 0 || len(keys.CodeDigest) != 0 {
					t.Fatal("invalid keys accepted or partial configuration returned")
				}
				for _, value := range values {
					if value != "" && strings.Contains(err.Error(), value) {
						t.Fatal("configuration error disclosed a key")
					}
				}
			}
		})
	}
}
