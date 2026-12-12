package config

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

const (
	defaultPort    = 8080
	defaultGinMode = "release"
)

type ServerConfig struct {
	Port      int
	GinMode   string
	WebOrigin string
}

// AgentModeEnabled controls the deployment opt-in for isolated Agent Mode.
func (get Settings) AgentModeEnabled() (bool, error) {
	switch get("AGENT_MODE_ENABLED") {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, errors.New("AGENT_MODE_ENABLED must be true or false")
	}
}

// AgentModelProfileVersion identifies the configured execution bundle.
func (get Settings) AgentModelProfileVersion() (string, error) {
	version := strings.TrimSpace(get("AGENT_MODEL_PROFILE_VERSION"))
	if version == "" {
		return "", errors.New("AGENT_MODEL_PROFILE_VERSION is required for Agent run admission")
	}
	return version, nil
}

func (get Settings) Server() (ServerConfig, error) {
	port := defaultPort
	if value := get("PORT"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 65535 {
			return ServerConfig{}, errors.New("PORT must be an integer between 1 and 65535")
		}
		port = parsed
	}

	mode := get("GIN_MODE")
	if mode == "" {
		mode = defaultGinMode
	}
	if mode != "debug" && mode != "release" && mode != "test" {
		return ServerConfig{}, errors.New("GIN_MODE must be debug, release, or test")
	}

	origin := get("WEB_ORIGIN")
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Hostname() == "" || u.User != nil ||
			(u.Scheme != "http" && u.Scheme != "https") ||
			strings.ToLower(u.Scheme+"://"+u.Host) != origin {
			return ServerConfig{}, errors.New("WEB_ORIGIN must be an HTTP or HTTPS origin without a path")
		}
	}

	return ServerConfig{Port: port, GinMode: mode, WebOrigin: origin}, nil
}
