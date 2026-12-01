package config

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestAccessTokenSigningKey(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)
	for _, tt := range []struct {
		name  string
		value string
		valid bool
	}{
		{"valid", base64.StdEncoding.EncodeToString(key), true},
		{"missing", "", false},
		{"malformed", "not-base64", false},
		{"short", base64.StdEncoding.EncodeToString(key[:31]), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			get := Settings(func(string) string { return tt.value })
			got, err := get.AccessTokenSigningKey()
			if tt.valid {
				if err != nil || !bytes.Equal(got, key) {
					t.Fatal("expected decoded signing key")
				}
			} else if err == nil || len(got) != 0 {
				t.Fatal("invalid signing key was accepted")
			}
		})
	}
}
