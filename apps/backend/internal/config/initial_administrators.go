package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// InitialAdministrator contains the credentials for one operator-provisioned
// administrator. Passwords are only read for the setup command and are never
// included in configuration errors.
type InitialAdministrator struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

// InitialAdministrators parses the one-time setup input from the environment.
func (get Settings) InitialAdministrators() ([]InitialAdministrator, error) {
	raw := strings.TrimSpace(get("INITIAL_ADMINISTRATORS"))
	if raw == "" {
		return nil, errors.New("INITIAL_ADMINISTRATORS is required for administrator setup")
	}

	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	decoder.DisallowUnknownFields()
	var administrators []InitialAdministrator
	if err := decoder.Decode(&administrators); err != nil || len(administrators) == 0 {
		return nil, errors.New("INITIAL_ADMINISTRATORS must be a non-empty JSON array of administrator objects")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("INITIAL_ADMINISTRATORS must contain exactly one JSON value")
	}
	for _, administrator := range administrators {
		if strings.TrimSpace(administrator.Email) == "" ||
			strings.TrimSpace(administrator.DisplayName) == "" || administrator.Password == "" {
			return nil, errors.New("each INITIAL_ADMINISTRATORS entry requires email, displayName, and password")
		}
	}
	return administrators, nil
}
