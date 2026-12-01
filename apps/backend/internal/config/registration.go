package config

import (
	"bytes"
	"encoding/base64"
	"errors"
)

type RegistrationKeys struct {
	ReferenceSigning []byte
	CodeDigest       []byte
}

func (get Settings) RegistrationKeys() (RegistrationKeys, error) {
	reference, err := registrationKey(get("REGISTRATION_REF_SIGNING_KEY"))
	if err != nil {
		return RegistrationKeys{}, errors.New("REGISTRATION_REF_SIGNING_KEY must encode at least 32 bytes in base64")
	}
	digest, err := registrationKey(get("ACTIVATION_CODE_DIGEST_KEY"))
	if err != nil {
		return RegistrationKeys{}, errors.New("ACTIVATION_CODE_DIGEST_KEY must encode at least 32 bytes in base64")
	}
	if bytes.Equal(reference, digest) {
		return RegistrationKeys{}, errors.New("registration keys must be distinct")
	}
	if get("ACCESS_TOKEN_SIGNING_KEY") != "" {
		access, err := get.AccessTokenSigningKey()
		if err != nil {
			return RegistrationKeys{}, err
		}
		if bytes.Equal(reference, access) || bytes.Equal(digest, access) {
			return RegistrationKeys{}, errors.New("registration keys must differ from the access token signing key")
		}
	}
	return RegistrationKeys{ReferenceSigning: reference, CodeDigest: digest}, nil
}

func registrationKey(raw string) ([]byte, error) {
	key, err := base64.StdEncoding.Strict().DecodeString(raw)
	if err != nil || len(key) < minimumSigningKeyBytes {
		return nil, errors.New("invalid registration key")
	}
	return key, nil
}
