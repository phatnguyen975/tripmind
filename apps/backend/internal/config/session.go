package config

import (
	"encoding/base64"
	"errors"
)

const minimumSigningKeyBytes = 32

// AccessTokenSigningKey decodes the configured HS256 signing key.
func (get Settings) AccessTokenSigningKey() ([]byte, error) {
	key, err := base64.StdEncoding.Strict().DecodeString(get("ACCESS_TOKEN_SIGNING_KEY"))
	if err != nil || len(key) < minimumSigningKeyBytes {
		return nil, errors.New("ACCESS_TOKEN_SIGNING_KEY must encode at least 32 bytes in base64")
	}
	return key, nil
}
